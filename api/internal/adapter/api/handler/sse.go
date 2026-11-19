package handler

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/valyala/fasthttp"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/middleware"
	"github.com/hokanosekai/becounted/api/internal/adapter/sse"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/service"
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
// @Summary      Stream tous les événements
// @Description  Établit une connexion SSE pour recevoir tous les événements des triggers accessibles. Optionnellement scoper le stream à un owner workspace.
// @Tags         SSE
// @Produce      text/event-stream
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        token  query     string  false  "JWT token (fallback pour EventSource)"
// @Param        owner  query     string  false  "Scope the stream to an owner workspace: 'personal' or 'tenant:<id>'"
// @Success      200    {string}  string  "SSE stream"
// @Failure      400    {object}  dto.ErrorResponse  "Invalid owner filter"
// @Failure      401    {object}  dto.ErrorResponse  "Non autorisé"
// @Failure      403    {object}  dto.ErrorResponse  "Not a member of this tenant"
// @Failure      503    {object}  dto.ErrorResponse  "Trop de connexions"
// @Router       /events/stream [get]
func (h *SSEHandler) StreamAll(c *fiber.Ctx) error {
	// Get auth context (set by middleware)
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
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

	return h.streamEvents(c, &auth.AccountID, triggerIDs, ownerFilter, refresh, false)
}

// StreamTrigger handles GET /api/v1/events/stream/:id
// @Summary      Stream événements d'un trigger
// @Description  Établit une connexion SSE pour recevoir les événements d'un trigger spécifique
// @Tags         SSE
// @Produce      text/event-stream
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id     path      string  true   "ID du trigger (UUID)"
// @Param        token  query     string  false  "JWT token (fallback pour EventSource)"
// @Success      200    {string}  string  "SSE stream"
// @Failure      400    {object}  dto.ErrorResponse  "ID invalide"
// @Failure      401    {object}  dto.ErrorResponse  "Non autorisé"
// @Failure      403    {object}  dto.ErrorResponse  "Accès refusé"
// @Failure      404    {object}  dto.ErrorResponse  "Trigger non trouvé"
// @Failure      503    {object}  dto.ErrorResponse  "Trop de connexions"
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

	return h.streamEvents(c, &auth.AccountID, []uuid.UUID{triggerID}, nil, nil, publicOnly)
}

// StreamPublic handles GET /api/v1/public/events/stream/:id
// @Summary      Stream événements publics
// @Description  Établit une connexion SSE pour recevoir les événements d'un trigger public
// @Tags         Public
// @Produce      text/event-stream
// @Param        id  path      string  true  "ID du trigger (UUID)"
// @Success      200 {string}  string  "SSE stream"
// @Failure      400 {object}  dto.ErrorResponse  "ID invalide"
// @Failure      404 {object}  dto.ErrorResponse  "Trigger non trouvé ou non public"
// @Failure      503 {object}  dto.ErrorResponse  "Trop de connexions"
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
	return h.streamEvents(c, nil, []uuid.UUID{triggerID}, nil, nil, false)
}

// StreamPublicBySlug handles GET /api/v1/public/events/stream/trigger/:slug
// @Summary      Stream événements publics par slug
// @Description  Établit une connexion SSE pour recevoir les événements d'un trigger public via son slug
// @Tags         Public
// @Produce      text/event-stream
// @Param        slug  path      string  true  "Slug du trigger"
// @Success      200   {string}  string  "SSE stream"
// @Failure      400   {object}  dto.ErrorResponse  "Slug invalide"
// @Failure      404   {object}  dto.ErrorResponse  "Trigger non trouvé ou non public"
// @Failure      503   {object}  dto.ErrorResponse  "Trop de connexions"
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
	return h.streamEvents(c, nil, []uuid.UUID{trigger.ID}, nil, nil, false)
}

// streamEvents establishes an SSE connection and streams events. publicOnly marks
// every given trigger as read through its public visibility alone, so the client
// gets the anonymous payload.
func (h *SSEHandler) streamEvents(c *fiber.Ctx, accountID *uuid.UUID, triggers []uuid.UUID, ownerFilter *service.OwnerFilter, refresh func() ([]uuid.UUID, error), publicOnly bool) error {
	// Create SSE client
	client := sse.NewClient(accountID, triggers, h.manager.Config().ClientBufferSize)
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
				// Write SSE event
				fmt.Fprintf(w, "event: event\ndata: %s\n\n", msg)
				if err := w.Flush(); err != nil {
					// Client disconnected
					return
				}

			case <-heartbeat.C:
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
