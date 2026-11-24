package handler

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/valyala/fasthttp"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/sse"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

// SSEHandler handles Server-Sent Events endpoints
type SSEHandler struct {
	manager        *sse.Manager
	triggerService *service.TriggerService
	authzService   *service.AuthorizationService
}

// NewSSEHandler creates a new SSE handler
func NewSSEHandler(
	manager *sse.Manager,
	triggerService *service.TriggerService,
	authzService *service.AuthorizationService,
) *SSEHandler {
	return &SSEHandler{
		manager:        manager,
		triggerService: triggerService,
		authzService:   authzService,
	}
}

// StreamAll handles GET /api/v1/events/stream
// @Summary      Stream all events
// @Description  Opens an SSE connection to receive all events of the accessible triggers. Optionally scope the stream to an owner workspace.
// @Tags         SSE
// @Produce      text/event-stream
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        token  query     string  false  "JWT token (fallback for EventSource)"
// @Param        owner  query     string  false  "Scope the stream to an owner workspace: 'personal' or 'tenant:<id>'"
// @Param        mode   query     string  false  "'events' streams every event individually (id, trigger, time, metadata) instead of aggregated batch_event frames; capped per connection by sse.event_stream_max_rate. Default: aggregated"
// @Success      200    {string}  string  "SSE stream"
// @Failure      400    {object}  dto.ErrorResponse  "Invalid owner filter or mode"
// @Failure      401    {object}  dto.ErrorResponse  "Unauthorized"
// @Failure      403    {object}  dto.ErrorResponse  "Not a member of this tenant"
// @Failure      503    {object}  dto.ErrorResponse  "Too many connections"
// @Router       /events/stream [get]
func (h *SSEHandler) StreamAll(c *fiber.Ctx) error {
	// Get auth context (set by middleware)
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	eventMode, err := parseStreamMode(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: err.Error(),
		})
	}

	// The authenticated stream is optionally scoped to a single owner workspace
	// ("personal" or "tenant:<id>"), mirroring the BEC-150 owner filter on the
	// trigger/group lists. Without `owner` the stream keeps its current behavior:
	// every trigger the account can read stats on.
	ownerFilter, err := service.ParseOwnerFilter(c.Query("owner"), auth.AccountID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid owner filter (expected 'personal' or 'tenant:<id>')",
		})
	}

	// Tenant-scoped streams require the credential's tenant:read:<id> scope in
	// addition to the service-level membership check. JWTs have full access, so
	// the dashboard path is unchanged.
	if ownerFilter != nil && ownerFilter.OwnerType == domain.OwnerTypeTenant {
		requiredScope := domain.ScopeTenantRead(ownerFilter.OwnerID.String())
		if !auth.HasScope(requiredScope) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("insufficient permissions (required scope: %s)", requiredScope),
			})
		}
	}

	// resolve returns the trigger IDs this stream must subscribe to. Scoped
	// streams resolve only the owner workspace's triggers; the unscoped path
	// keeps the historical behavior of every trigger the account may read.
	resolve := func() ([]uuid.UUID, error) {
		if ownerFilter == nil {
			subject := service.NewAuthSubjectFromContext(auth)
			return h.authzService.GetAccessibleTriggerIDs(c.Context(), subject, domain.ActionStats)
		}

		triggers, err := h.triggerService.ListByOwner(c.Context(), auth.AccountID, ownerFilter)
		if err != nil {
			return nil, err
		}
		ids := make([]uuid.UUID, len(triggers))
		for i, trigger := range triggers {
			ids[i] = trigger.ID
		}
		return ids, nil
	}

	triggerIDs, err := resolve()
	if err != nil {
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "not a member of this tenant",
			})
		}
		slog.Error("failed to resolve SSE subscriptions", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "internal_error",
			Message: "failed to get accessible triggers",
		})
	}

	// Resolved again once the client is registered: a trigger created in
	// between would otherwise be missing from the stream.
	refresh := func() ([]uuid.UUID, error) {
		return resolve()
	}

	return h.streamEvents(c, &auth.AccountID, triggerIDs, ownerFilter, refresh, false, eventMode)
}

// StreamTrigger handles GET /api/v1/events/stream/:id
// @Summary      Stream a trigger's events
// @Description  Opens an SSE connection to receive the events of a specific trigger
// @Tags         SSE
// @Produce      text/event-stream
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id     path      string  true   "Trigger ID (UUID)"
// @Param        token  query     string  false  "JWT token (fallback for EventSource)"
// @Param        mode   query     string  false  "'events' streams every event individually (id, trigger, time, metadata) instead of aggregated batch_event frames; capped per connection by sse.event_stream_max_rate. Default: aggregated"
// @Success      200    {string}  string  "SSE stream"
// @Failure      400    {object}  dto.ErrorResponse  "Invalid ID or mode"
// @Failure      401    {object}  dto.ErrorResponse  "Unauthorized"
// @Failure      403    {object}  dto.ErrorResponse  "Access denied"
// @Failure      404    {object}  dto.ErrorResponse  "Trigger not found"
// @Failure      503    {object}  dto.ErrorResponse  "Too many connections"
// @Router       /events/stream/{id} [get]
func (h *SSEHandler) StreamTrigger(c *fiber.Ctx) error {
	// Get auth context (set by middleware)
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	eventMode, err := parseStreamMode(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: err.Error(),
		})
	}

	// Verify access to trigger
	trigger, err := h.triggerService.GetByIDForAccount(c.Context(), triggerID, auth.AccountID)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "access denied to this trigger",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "internal_error",
			Message: "failed to verify access",
		})
	}

	// A reader whose access comes from the trigger's public visibility alone gets
	// the anonymous payload, like the public stream (BEC-222). Fails closed: the
	// raw payload needs a positive privileged access, so a missing authorization
	// service or a failed lookup sanitizes instead of leaking.
	publicOnly := h.authzService == nil ||
		!h.authzService.HasPrivilegedAccess(c.Context(), service.NewAuthSubjectFromContext(auth), trigger, domain.ActionStats)

	return h.streamEvents(c, &auth.AccountID, []uuid.UUID{triggerID}, nil, nil, publicOnly, eventMode)
}

// StreamPublic handles GET /api/v1/public/events/stream/:id
// @Summary      Stream public events
// @Description  Opens an SSE connection to receive the events of a public trigger
// @Tags         Public
// @Produce      text/event-stream
// @Param        id  path      string  true  "Trigger ID (UUID)"
// @Success      200 {string}  string  "SSE stream"
// @Failure      400 {object}  dto.ErrorResponse  "ID invalide"
// @Failure      404 {object}  dto.ErrorResponse  "Trigger not found or not public"
// @Failure      503 {object}  dto.ErrorResponse  "Too many connections"
// @Router       /public/events/stream/{id} [get]
func (h *SSEHandler) StreamPublic(c *fiber.Ctx) error {
	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	// Verify trigger exists and is public
	_, err = h.triggerService.GetPublicByID(c.Context(), triggerID)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found or not public",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "internal_error",
			Message: "failed to verify trigger",
		})
	}

	// Public stream - no account ID
	return h.streamEvents(c, nil, []uuid.UUID{triggerID}, nil, nil, false, false)
}

// StreamPublicBySlug handles GET /api/v1/public/events/stream/trigger/:slug
// @Summary      Stream public events by slug
// @Description  Opens an SSE connection to receive the events of a public trigger by its slug
// @Tags         Public
// @Produce      text/event-stream
// @Param        slug  path      string  true  "Trigger slug"
// @Success      200   {string}  string  "SSE stream"
// @Failure      400   {object}  dto.ErrorResponse  "Slug invalide"
// @Failure      404   {object}  dto.ErrorResponse  "Trigger not found or not public"
// @Failure      503   {object}  dto.ErrorResponse  "Too many connections"
// @Router       /public/events/stream/trigger/{slug} [get]
func (h *SSEHandler) StreamPublicBySlug(c *fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "slug is required",
		})
	}

	// Get trigger by slug
	trigger, err := h.triggerService.GetPublicBySlug(c.Context(), slug)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found or not public",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "internal_error",
			Message: "failed to get trigger",
		})
	}

	slog.Debug("SSE StreamPublicBySlug resolved slug to trigger",
		"slug", slug,
		"trigger_id", trigger.ID,
		"trigger_name", trigger.Name,
	)

	// Public stream - no account ID
	return h.streamEvents(c, nil, []uuid.UUID{trigger.ID}, nil, nil, false, false)
}

// parseStreamMode reads the `mode` query parameter: empty or "batch" keeps the
// aggregated batch_event stream, "events" opts into one message per event.
func parseStreamMode(c *fiber.Ctx) (eventMode bool, err error) {
	switch c.Query("mode") {
	case "", "batch":
		return false, nil
	case "events":
		return true, nil
	default:
		return false, errors.New("invalid mode (expected 'events' or 'batch')")
	}
}

// writeEventStreamFrames writes the frames of one per-event message: a dropped
// notice first when events were refused since the last frame, then the event with
// its id as the SSE id: line. The id is ephemeral (see BroadcastMessage): it is
// not stored, and Last-Event-ID is not honoured on reconnect. Returns false when
// the client is gone.
func writeEventStreamFrames(w *bufio.Writer, client *sse.Client, msg []byte) bool {
	if !writeDroppedFrame(w, client) {
		return false
	}

	msg = bytes.TrimSpace(msg)
	var envelope struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(msg, &envelope); err != nil {
		return true // not one of ours: skip it
	}
	if envelope.ID != "" && !strings.ContainsAny(envelope.ID, "\r\n") {
		fmt.Fprintf(w, "id: %s\n", envelope.ID)
	}
	fmt.Fprintf(w, "event: event\ndata: %s\n\n", msg)
	return w.Flush() == nil
}

// writeDroppedFrame reports the events the server did not deliver, if any.
func writeDroppedFrame(w *bufio.Writer, client *sse.Client) bool {
	dropped := client.TakeEventDropped()
	if dropped == 0 {
		return true
	}
	data, err := json.Marshal(dto.NewSSEDroppedEvent(dropped))
	if err != nil {
		return true
	}
	fmt.Fprintf(w, "event: dropped\ndata: %s\n\n", data)
	return w.Flush() == nil
}

// streamEvents establishes an SSE connection and streams events. publicOnly marks
// every given trigger as read through its public visibility alone, so the client
// gets the anonymous payload. eventMode switches the stream from aggregated
// batch_event messages to one message per event.
func (h *SSEHandler) streamEvents(c *fiber.Ctx, accountID *uuid.UUID, triggers []uuid.UUID, ownerFilter *service.OwnerFilter, refresh func() ([]uuid.UUID, error), publicOnly, eventMode bool) error {
	// Create SSE client
	client := sse.NewClient(accountID, triggers, h.manager.Config().ClientBufferSize)
	if eventMode {
		client.SetEventMode(h.manager.Config().EventStreamMaxRate)
	}
	if publicOnly {
		// Set before registration: no event may reach the client unsanitized.
		for _, triggerID := range triggers {
			client.SetPublicOnly(triggerID, true)
		}
	}
	if ownerFilter != nil {
		client.SetOwnerScope(ownerFilter.OwnerType, ownerFilter.OwnerID)
	}

	// Register client
	if err := h.manager.RegisterClient(client); err != nil {
		if errors.Is(err, sse.ErrTooManyClients) || errors.Is(err, sse.ErrTooManyClientsSameUser) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "too_many_connections",
				Message: err.Error(),
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "connection_failed",
			Message: "failed to establish SSE connection",
		})
	}

	// A trigger created between the resolution and the registration would be
	// missing from the stream: re-resolve now that the client is registered and
	// apply the difference.
	if refresh != nil {
		if refreshed, err := refresh(); err != nil {
			slog.Warn("failed to refresh SSE subscriptions after registration",
				"error", err, "client_id", client.ID())
		} else {
			h.manager.RefreshClientSubscriptions(client.ID(), refreshed)
			triggers = refreshed
		}
	}

	// Set SSE headers
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")

	// Stream context
	ctx := c.Context()

	c.Context().SetBodyStreamWriter(fasthttp.StreamWriter(func(w *bufio.Writer) {
		defer h.manager.UnregisterClient(client.ID())

		// Send connected event
		connectedEvent := dto.NewSSEConnectedEvent(client.ID(), triggers)
		if data, err := json.Marshal(connectedEvent); err == nil {
			fmt.Fprintf(w, "event: connected\ndata: %s\n\n", data)
			w.Flush()
		}

		heartbeat := time.NewTicker(h.manager.Config().HeartbeatInterval)
		defer heartbeat.Stop()

		for {
			select {
			case msg := <-client.Messages():
				if eventMode {
					if !writeEventStreamFrames(w, client, msg) {
						return
					}
					continue
				}
				// Write SSE event
				fmt.Fprintf(w, "event: event\ndata: %s\n\n", msg)
				if err := w.Flush(); err != nil {
					// Client disconnected
					return
				}

			case <-heartbeat.C:
				if eventMode && !writeDroppedFrame(w, client) {
					return
				}
				// Send heartbeat
				heartbeatEvent := dto.NewSSEHeartbeatEvent()
				if data, err := json.Marshal(heartbeatEvent); err == nil {
					fmt.Fprintf(w, "event: heartbeat\ndata: %s\n\n", data)
					if err := w.Flush(); err != nil {
						// Client disconnected
						return
					}
				}

			case <-client.Done():
				// Client closed
				return

			case <-ctx.Done():
				// Request context cancelled
				return
			}
		}
	}))

	return nil
}
