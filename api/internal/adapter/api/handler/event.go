package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

// EventHandler handles event endpoints
type EventHandler struct {
	eventService *service.EventService
}

// MaxMetadataSize is the maximum allowed size for event metadata (4KB)
const MaxMetadataSize = 4 * 1024

// NewEventHandler creates a new event handler
func NewEventHandler(eventService *service.EventService) *EventHandler {
	return &EventHandler{eventService: eventService}
}

// clientIDHeader carries the per-tab ID a web client sends on authenticated ingestion.
const clientIDHeader = "X-Ostrakon-Client-Id"

// clientIDPattern bounds the accepted tab ID: 8 to 64 URL-safe characters.
var clientIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

// ingestOptions extracts client info (source IP, user agent, geo) from the
// request. Geo fields are only present when the GeoIP middleware resolved the
// client IP.
func ingestOptions(c *fiber.Ctx) service.IngestOptions {
	opts := service.IngestOptions{
		SourceIP:  middleware.GetClientIP(c),
		UserAgent: c.Get("User-Agent"),
		ClientID:  validClientID(c.Get(clientIDHeader)),
	}
	if info, ok := middleware.GetGeoIPInfo(c); ok {
		opts.GeoCountry = info.CountryCode
		opts.GeoCity = info.City
		opts.GeoLat = info.Latitude
		opts.GeoLon = info.Longitude
	}
	return opts
}

// validClientID returns the tab ID, or "" when absent or malformed: the header is
// optional, so a bad value never rejects an ingestion.
func validClientID(v string) string {
	if !clientIDPattern.MatchString(v) {
		return ""
	}
	return v
}

// Create handles POST /api/v1/triggers/:id/events
// @Summary      Create an event
// @Description  Ingests a new event for the specified trigger. Requires trigger:hit:{id} or trigger:hit:*
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id       path      string                  true  "Trigger ID (UUID)"
// @Param        X-Ostrakon-Client-Id  header  string  false  "Web tab ID (8-64 chars [A-Za-z0-9_-]), JWT only, relayed in the SSE source.client_id"
// @Param        request  body      dto.CreateEventRequest  false "Event metadata"
// @Success      202      {object}  dto.SuccessResponse     "Event accepted for processing"
// @Failure      400      {object}  dto.ErrorResponse       "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse       "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse       "Permissions insuffisantes"
// @Failure      404      {object}  dto.ErrorResponse       "Trigger not found"
// @Failure      429      {object}  dto.ErrorResponse       "Public quota exceeded (third-party public trigger)"
// @Failure      503      {object}  dto.ErrorResponse       "Buffer full (buffer_full) or shutdown in progress (shutting_down)"
// @Failure      500      {object}  dto.ErrorResponse       "Erreur interne"
// @Router       /triggers/{id}/events [post]
func (h *EventHandler) Create(c *fiber.Ctx) error {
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

	// Parse request body
	var req dto.CreateEventRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	// Default empty metadata if not provided
	if req.Metadata == nil {
		req.Metadata = json.RawMessage("{}")
	} else if len(req.Metadata) > MaxMetadataSize {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "metadata exceeds maximum size of 4KB",
		})
	}

	// Extract client info for default metadata
	opts := ingestOptions(c)

	// Ingest event with auth type for SSE broadcast
	err = h.eventService.Ingest(service.WithAuthSubject(c.Context(), auth), auth.AccountID, triggerID, req.Metadata, auth.AuthType, opts)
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
				Message: "trigger does not belong to your account",
			})
		}
		if errors.Is(err, service.ErrQuotaExceeded) {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "quota_exceeded",
				Message: "public event quota exceeded for this trigger",
			})
		}
		if errors.Is(err, service.ErrBufferFull) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "buffer_full",
				Message: "event buffer is full, try again later",
			})
		}
		if errors.Is(err, service.ErrShuttingDown) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "shutting_down",
				Message: "server is shutting down, try again later",
			})
		}
		slog.Error("event ingest failed", "error", err, "trigger_id", triggerID, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "ingest_failed",
			Message: "failed to ingest event",
		})
	}

	// Return 202 Accepted (event queued, not yet persisted)
	return c.Status(fiber.StatusAccepted).JSON(dto.SuccessResponse{
		Success: true,
		Message: "event accepted",
	})
}

// MaxBatchSize is the maximum number of events allowed in a single batch request
const MaxBatchSize = 100

// CreateBatch handles POST /api/v1/triggers/:id/events/batch
// @Summary      Create batch events
// @Description  Ingest multiple events for the specified trigger in a single request. Requires trigger:hit:{id} or trigger:hit:*
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id       path      string                       true  "Trigger ID (UUID)"
// @Param        X-Ostrakon-Client-Id  header  string  false  "Web tab ID (8-64 chars [A-Za-z0-9_-]), JWT only, relayed in the SSE source.client_id"
// @Param        request  body      dto.CreateBatchEventRequest  true  "Batch of events"
// @Success      202      {object}  dto.BatchEventResponse       "Events accepted for processing"
// @Failure      400      {object}  dto.ErrorResponse            "Invalid request"
// @Failure      401      {object}  dto.ErrorResponse            "Unauthorized"
// @Failure      403      {object}  dto.ErrorResponse            "Insufficient permissions"
// @Failure      404      {object}  dto.ErrorResponse            "Trigger not found"
// @Failure      429      {object}  dto.ErrorResponse            "Public quota exceeded (third-party public trigger)"
// @Failure      503      {object}  dto.ErrorResponse            "Buffer full (buffer_full) or server shutting down (shutting_down)"
// @Failure      500      {object}  dto.ErrorResponse            "Internal error"
// @Router       /triggers/{id}/events/batch [post]
func (h *EventHandler) CreateBatch(c *fiber.Ctx) error {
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

	// Parse request body
	var req dto.CreateBatchEventRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	// Validate batch size
	if len(req.Events) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "events array is empty",
		})
	}
	if len(req.Events) > MaxBatchSize {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "batch size exceeds maximum of 100 events",
		})
	}

	// Convert events to raw messages
	events := make([]json.RawMessage, len(req.Events))
	for i, e := range req.Events {
		if e.Metadata == nil {
			events[i] = json.RawMessage("{}")
		} else if len(e.Metadata) > MaxMetadataSize {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: fmt.Sprintf("event %d: metadata exceeds maximum size of 4KB", i+1),
			})
		} else {
			events[i] = e.Metadata
		}
	}

	// Extract client info for default metadata
	opts := ingestOptions(c)

	// Ingest batch with auth type for SSE broadcast
	accepted, err := h.eventService.IngestBatch(service.WithAuthSubject(c.Context(), auth), auth.AccountID, triggerID, events, auth.AuthType, opts)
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
				Message: "trigger does not belong to your account",
			})
		}
		if errors.Is(err, service.ErrBatchNotAllowed) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "batch_not_allowed",
				Message: "batch events are not allowed for this trigger (event_mode: click)",
			})
		}
		if errors.Is(err, service.ErrQuotaExceeded) {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "quota_exceeded",
				Message: "public event quota exceeded for this trigger",
			})
		}
		if errors.Is(err, service.ErrBufferFull) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "buffer_full",
				Message: "event buffer is full, try again later",
			})
		}
		if errors.Is(err, service.ErrShuttingDown) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "shutting_down",
				Message: "server is shutting down, try again later",
			})
		}
		slog.Error("batch event ingest failed", "error", err, "trigger_id", triggerID, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "ingest_failed",
			Message: "failed to ingest events",
		})
	}

	return c.Status(fiber.StatusAccepted).JSON(dto.BatchEventResponse{
		Accepted: accepted,
		Total:    len(req.Events),
	})
}

// GetStats handles GET /api/v1/triggers/:id/stats
// @Summary      Get statistics
// @Description  Returns the aggregated event statistics. Requires trigger:read:{id} or trigger:read:*
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id        path      string             true   "Trigger ID (UUID)"
// @Param        from      query     string             false  "Start (default: now-1h). Supports relative time: now-1h, now-24h"
// @Param        to        query     string             false  "End (default: now). Supports relative time"
// @Param        interval  query     string             false  "Bucket interval (default: 1m). E.g. 1m, 5m, 1h, 1d"
// @Param        filter    query     string             false  "JSON filter on metadata"
// @Param        measure   query     string             false  "count (default) or sum:{metadata key}: sums that numeric key per bucket, read on raw events; events whose key is missing or not a JSON number are ignored"
// @Success      200       {object}  dto.StatsResponse  "Event statistics"
// @Failure      400       {object}  dto.ErrorResponse  "Invalid request, filter format or measure"
// @Failure      401       {object}  dto.ErrorResponse  "Unauthorized"
// @Failure      403       {object}  dto.ErrorResponse  "Permissions insuffisantes"
// @Failure      404       {object}  dto.ErrorResponse  "Trigger not found"
// @Failure      500       {object}  dto.ErrorResponse  "Erreur interne"
// @Failure      503       {object}  dto.ErrorResponse  "Stats query timed out"
// @Router       /triggers/{id}/stats [get]
func (h *EventHandler) GetStats(c *fiber.Ctx) error {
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

	// Parse query parameters
	var req dto.StatsRequest
	if err := c.QueryParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid query parameters",
		})
	}

	// Set defaults
	if req.From == "" {
		req.From = "now-1h"
	}
	if req.To == "" {
		req.To = "now"
	}
	if req.Interval == "" {
		req.Interval = "1m"
	}

	// Parse filter if provided
	var filter map[string]interface{}
	if req.Filter != "" {
		if err := json.Unmarshal([]byte(req.Filter), &filter); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid filter format",
			})
		}
	}

	// Get stats
	result, err := h.eventService.GetStats(c.Context(), auth.AccountID, triggerID, req.From, req.To, req.Interval, req.Measure, filter)
	if err != nil {
		if errors.Is(err, service.ErrInvalidMeasure) {
			return invalidMeasure(c)
		}
		if errors.Is(err, service.ErrReservedMetadataFilter) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "filter on reserved metadata fields is not allowed on a public trigger of someone else",
			})
		}
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "trigger does not belong to your account",
			})
		}
		if errors.Is(err, service.ErrScopedStatsTimeout) {
			return statsTimeout(c)
		}
		slog.Error("get stats failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "stats_failed",
			Message: "failed to get stats",
		})
	}

	// Map to response
	buckets := make([]dto.BucketResponse, len(result.Buckets))
	for i, b := range result.Buckets {
		buckets[i] = dto.BucketResponse{
			Time:  b.Time,
			Count: b.Count,
			Value: b.Value,
		}
	}

	measure := ""
	if result.TotalValue != nil {
		measure = req.Measure
	}
	return c.JSON(dto.StatsResponse{
		TriggerID:  result.TriggerID,
		From:       result.From,
		To:         result.To,
		Total:      result.Total,
		Measure:    measure,
		TotalValue: result.TotalValue,
		Buckets:    buckets,
	})
}

// CreatePublic handles POST /api/v1/public/triggers/:id/events
// @Summary      Create a public event
// @Description  Ingests an event on a public trigger (no authentication)
// @Tags         Public
// @Accept       json
// @Produce      json
// @Param        id       path      string                  true  "Trigger ID (UUID)"
// @Param        request  body      dto.CreateEventRequest  false "Event metadata"
// @Success      202      {object}  dto.SuccessResponse     "Event accepted"
// @Failure      400      {object}  dto.ErrorResponse       "Invalid request"
// @Failure      403      {object}  dto.ErrorResponse       "Public events disabled"
// @Failure      404      {object}  dto.ErrorResponse       "Trigger not found"
// @Failure      429      {object}  dto.ErrorResponse       "Quota exceeded"
// @Failure      503      {object}  dto.ErrorResponse       "Buffer full (buffer_full) or shutdown in progress (shutting_down)"
// @Router       /public/triggers/{id}/events [post]
func (h *EventHandler) CreatePublic(c *fiber.Ctx) error {
	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	// Parse request body
	var req dto.CreateEventRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	// Default empty metadata if not provided
	if req.Metadata == nil {
		req.Metadata = json.RawMessage("{}")
	} else if len(req.Metadata) > MaxMetadataSize {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "metadata exceeds maximum size of 4KB",
		})
	}

	// Extract client info for default metadata
	opts := ingestOptions(c)

	// Ingest event using public method
	err = h.eventService.IngestPublic(c.Context(), triggerID, req.Metadata, opts)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrPublicEventsNotAllowed) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "public events are not enabled for this trigger",
			})
		}
		if errors.Is(err, service.ErrQuotaExceeded) {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "quota_exceeded",
				Message: "public event quota exceeded for this trigger",
			})
		}
		if errors.Is(err, service.ErrBufferFull) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "buffer_full",
				Message: "event buffer is full, try again later",
			})
		}
		if errors.Is(err, service.ErrShuttingDown) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "shutting_down",
				Message: "server is shutting down, try again later",
			})
		}
		slog.Error("public event ingest failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "ingest_failed",
			Message: "failed to ingest event",
		})
	}

	return c.Status(fiber.StatusAccepted).JSON(dto.SuccessResponse{
		Success: true,
		Message: "event accepted",
	})
}

// CreatePublicBatch handles POST /api/v1/public/triggers/:id/events/batch
// @Summary      Create batch public events
// @Description  Ingest multiple events on a public trigger (without authentication)
// @Tags         Public
// @Accept       json
// @Produce      json
// @Param        id       path      string                       true  "Trigger ID (UUID)"
// @Param        request  body      dto.CreateBatchEventRequest  true  "Batch of events"
// @Success      202      {object}  dto.BatchEventResponse       "Events accepted"
// @Failure      400      {object}  dto.ErrorResponse            "Invalid request"
// @Failure      403      {object}  dto.ErrorResponse            "Public events disabled"
// @Failure      404      {object}  dto.ErrorResponse            "Trigger not found"
// @Failure      429      {object}  dto.ErrorResponse            "Quota exceeded"
// @Failure      503      {object}  dto.ErrorResponse            "Buffer full (buffer_full) or server shutting down (shutting_down)"
// @Router       /public/triggers/{id}/events/batch [post]
func (h *EventHandler) CreatePublicBatch(c *fiber.Ctx) error {
	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	// Parse request body
	var req dto.CreateBatchEventRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	// Validate batch size
	if len(req.Events) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "events array is empty",
		})
	}
	if len(req.Events) > MaxBatchSize {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "batch size exceeds maximum of 100 events",
		})
	}

	// Convert events to raw messages
	events := make([]json.RawMessage, len(req.Events))
	for i, e := range req.Events {
		if e.Metadata == nil {
			events[i] = json.RawMessage("{}")
		} else if len(e.Metadata) > MaxMetadataSize {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: fmt.Sprintf("event %d: metadata exceeds maximum size of 4KB", i+1),
			})
		} else {
			events[i] = e.Metadata
		}
	}

	// Extract client info for default metadata
	opts := ingestOptions(c)

	// Ingest batch using public method
	accepted, err := h.eventService.IngestPublicBatch(c.Context(), triggerID, events, opts)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrBatchNotAllowed) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "batch_not_allowed",
				Message: "batch events are not allowed for this trigger (event_mode: click)",
			})
		}
		if errors.Is(err, service.ErrPublicEventsNotAllowed) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "public events are not enabled for this trigger",
			})
		}
		if errors.Is(err, service.ErrQuotaExceeded) {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "quota_exceeded",
				Message: "public event quota exceeded for this trigger",
			})
		}
		if errors.Is(err, service.ErrBufferFull) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "buffer_full",
				Message: "event buffer is full, try again later",
			})
		}
		if errors.Is(err, service.ErrShuttingDown) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "shutting_down",
				Message: "server is shutting down, try again later",
			})
		}
		slog.Error("public batch event ingest failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "ingest_failed",
			Message: "failed to ingest events",
		})
	}

	return c.Status(fiber.StatusAccepted).JSON(dto.BatchEventResponse{
		Accepted: accepted,
		Total:    len(req.Events),
	})
}

// GetStatsPublic handles GET /api/v1/public/triggers/:id/stats
// @Summary      Get public statistics
// @Description  Returns the statistics of a public trigger (no authentication)
// @Tags         Public
// @Accept       json
// @Produce      json
// @Param        id        path      string             true   "Trigger ID (UUID)"
// @Param        from      query     string             false  "Start (default: now-1h)"
// @Param        to        query     string             false  "End (default: now)"
// @Param        interval  query     string             false  "Interval (default: 1m)"
// @Param        filter    query     string             false  "JSON filter on metadata (reserved _* keys rejected)"
// @Success      200       {object}  dto.StatsResponse  "Event statistics"
// @Failure      400       {object}  dto.ErrorResponse  "Invalid request"
// @Failure      404       {object}  dto.ErrorResponse  "Trigger not found or not public"
// @Failure      503       {object}  dto.ErrorResponse  "Stats query timed out"
// @Router       /public/triggers/{id}/stats [get]
func (h *EventHandler) GetStatsPublic(c *fiber.Ctx) error {
	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	// Parse query parameters
	var req dto.StatsRequest
	if err := c.QueryParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid query parameters",
		})
	}

	// Set defaults
	if req.From == "" {
		req.From = "now-1h"
	}
	if req.To == "" {
		req.To = "now"
	}
	if req.Interval == "" {
		req.Interval = "1m"
	}

	// Parse filter if provided
	var filter map[string]interface{}
	if req.Filter != "" {
		if err := json.Unmarshal([]byte(req.Filter), &filter); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid filter format",
			})
		}
	}

	// Get stats using public method
	result, err := h.eventService.GetStatsPublic(c.Context(), triggerID, req.From, req.To, req.Interval, filter)
	if err != nil {
		if errors.Is(err, service.ErrReservedMetadataFilter) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "filter on reserved metadata fields is not allowed",
			})
		}
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found or not public",
			})
		}
		if errors.Is(err, service.ErrScopedStatsTimeout) {
			return statsTimeout(c)
		}
		slog.Error("get public stats failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "stats_failed",
			Message: "failed to get stats",
		})
	}

	// Map to response
	buckets := make([]dto.BucketResponse, len(result.Buckets))
	for i, b := range result.Buckets {
		buckets[i] = dto.BucketResponse{
			Time:  b.Time,
			Count: b.Count,
		}
	}

	return c.JSON(dto.StatsResponse{
		TriggerID: result.TriggerID,
		From:      result.From,
		To:        result.To,
		Total:     result.Total,
		Buckets:   buckets,
	})
}

// GetGeo handles GET /api/v1/triggers/:id/geo
// @Summary      Get the geographic breakdown
// @Description  Returns the number of events per country and city. Requires trigger:stats:{id} or trigger:stats:*
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id      path      string             true   "Trigger ID (UUID)"
// @Param        from    query     string             false  "Start (default: now-24h). Supports relative time: now-1h, now-24h"
// @Param        to      query     string             false  "End (default: now). Supports relative time"
// @Param        filter  query     string             false  "JSON filter on metadata"
// @Success      200     {object}  dto.GeoStatsResponse  "Geographic breakdown of events"
// @Failure      400     {object}  dto.ErrorResponse     "Invalid request or filter format"
// @Failure      401     {object}  dto.ErrorResponse     "Unauthorized"
// @Failure      403     {object}  dto.ErrorResponse     "Permissions insuffisantes"
// @Failure      404     {object}  dto.ErrorResponse     "Trigger not found"
// @Failure      500     {object}  dto.ErrorResponse     "Erreur interne"
// @Router       /triggers/{id}/geo [get]
func (h *EventHandler) GetGeo(c *fiber.Ctx) error {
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

	// Parse query parameters
	var req dto.GeoRequest
	if err := c.QueryParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid query parameters",
		})
	}

	if req.From == "" {
		req.From = "now-24h"
	}
	if req.To == "" {
		req.To = "now"
	}

	// Parse filter if provided
	var filter map[string]interface{}
	if req.Filter != "" {
		if err := json.Unmarshal([]byte(req.Filter), &filter); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid filter format",
			})
		}
	}

	result, err := h.eventService.GetGeo(c.Context(), auth.AccountID, triggerID, req.From, req.To, filter)
	if err != nil {
		if errors.Is(err, service.ErrReservedMetadataFilter) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "filter on reserved metadata fields is not allowed on a public trigger of someone else",
			})
		}
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "trigger does not belong to your account",
			})
		}
		if errors.Is(err, service.ErrInvalidTimeRange) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid from/to time range",
			})
		}
		slog.Error("get geo stats failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "geo_failed",
			Message: "failed to get geo stats",
		})
	}

	return c.JSON(dto.NewGeoStatsResponse(triggerID, result))
}

// GetGeoPublic handles GET /api/v1/public/triggers/:id/geo
// @Summary      Get the public geographic breakdown
// @Description  Returns the number of events per country and city of a public trigger (no authentication)
// @Tags         Public
// @Accept       json
// @Produce      json
// @Param        id      path      string                true   "Trigger ID (UUID)"
// @Param        from    query     string                false  "Start (default: now-24h)"
// @Param        to      query     string                false  "End (default: now)"
// @Param        filter  query     string                false  "JSON filter on metadata (reserved _* keys rejected)"
// @Success      200     {object}  dto.GeoStatsResponse  "Geographic breakdown of events"
// @Failure      400     {object}  dto.ErrorResponse     "Invalid request"
// @Failure      404     {object}  dto.ErrorResponse     "Trigger not found or not public"
// @Failure      500     {object}  dto.ErrorResponse     "Erreur interne"
// @Router       /public/triggers/{id}/geo [get]
func (h *EventHandler) GetGeoPublic(c *fiber.Ctx) error {
	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	// Parse query parameters
	var req dto.GeoRequest
	if err := c.QueryParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid query parameters",
		})
	}

	if req.From == "" {
		req.From = "now-24h"
	}
	if req.To == "" {
		req.To = "now"
	}

	// Parse filter if provided
	var filter map[string]interface{}
	if req.Filter != "" {
		if err := json.Unmarshal([]byte(req.Filter), &filter); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid filter format",
			})
		}
	}

	result, err := h.eventService.GetGeoPublic(c.Context(), triggerID, req.From, req.To, filter)
	if err != nil {
		if errors.Is(err, service.ErrReservedMetadataFilter) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "filter on reserved metadata fields is not allowed",
			})
		}
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found or not public",
			})
		}
		if errors.Is(err, service.ErrInvalidTimeRange) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid from/to time range",
			})
		}
		slog.Error("get public geo stats failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "geo_failed",
			Message: "failed to get geo stats",
		})
	}

	return c.JSON(dto.NewGeoStatsResponse(triggerID, result))
}

// CreatePublicBySlug handles POST /api/v1/public/trigger/:slug
// @Summary Create event by public trigger slug
// @Description Create a single event on a public trigger using its slug
// @Tags Public
// @Accept json
// @Produce json
// @Param slug path string true "Trigger slug"
// @Param event body dto.CreateEventRequest true "Event data"
// @Success 202 {object} dto.SuccessResponse "Event accepted"
// @Failure 400 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 429 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse "Internal server error"
// @Router /public/trigger/{slug} [post]
func (h *EventHandler) CreatePublicBySlug(c *fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "slug is required",
		})
	}

	var req dto.CreateEventRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	// Default empty metadata if not provided
	if req.Metadata == nil {
		req.Metadata = json.RawMessage("{}")
	} else if len(req.Metadata) > MaxMetadataSize {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "metadata exceeds maximum size of 4KB",
		})
	}

	// Extract client info for default metadata
	opts := ingestOptions(c)

	if err := h.eventService.IngestPublicBySlug(c.Context(), slug, req.Metadata, opts); err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found or not public",
			})
		}
		if errors.Is(err, service.ErrPublicEventsNotAllowed) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "public events not allowed on this trigger",
			})
		}
		if errors.Is(err, service.ErrQuotaExceeded) {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "quota_exceeded",
				Message: "public event quota exceeded for this trigger",
			})
		}
		if errors.Is(err, service.ErrBufferFull) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "buffer_full",
				Message: "event buffer is full, try again later",
			})
		}
		if errors.Is(err, service.ErrShuttingDown) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "shutting_down",
				Message: "server is shutting down, try again later",
			})
		}
		slog.Error("create public event by slug failed", "error", err, "slug", slug)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "ingest_failed",
			Message: "failed to ingest event",
		})
	}

	return c.Status(fiber.StatusAccepted).JSON(dto.SuccessResponse{
		Success: true,
		Message: "event accepted",
	})
}

// CreatePublicBatchBySlug handles POST /api/v1/public/trigger/:slug/batch
// @Summary Create batch events by public trigger slug
// @Description Create multiple events on a public trigger using its slug
// @Tags Public
// @Accept json
// @Produce json
// @Param slug path string true "Trigger slug"
// @Param events body dto.CreateBatchEventRequest true "Batch events data"
// @Success 202 {object} dto.BatchEventResponse "Events accepted"
// @Failure 400 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 429 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse "Internal server error"
// @Router /public/trigger/{slug}/batch [post]
func (h *EventHandler) CreatePublicBatchBySlug(c *fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "slug is required",
		})
	}

	var req dto.CreateBatchEventRequest
	if err := bindJSON(c, &req); err != nil {
		return bindError(c, err)
	}

	// Validate batch size
	if len(req.Events) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "events array is empty",
		})
	}
	if len(req.Events) > MaxBatchSize {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "batch size exceeds maximum of 100 events",
		})
	}

	// Convert events to raw messages
	events := make([]json.RawMessage, len(req.Events))
	for i, e := range req.Events {
		if e.Metadata == nil {
			events[i] = json.RawMessage("{}")
		} else if len(e.Metadata) > MaxMetadataSize {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: fmt.Sprintf("event %d: metadata exceeds maximum size of 4KB", i+1),
			})
		} else {
			events[i] = e.Metadata
		}
	}

	// Extract client info for default metadata
	opts := ingestOptions(c)

	accepted, err := h.eventService.IngestPublicBatchBySlug(c.Context(), slug, events, opts)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found or not public",
			})
		}
		if errors.Is(err, service.ErrPublicEventsNotAllowed) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "public events not allowed on this trigger",
			})
		}
		if errors.Is(err, service.ErrBatchNotAllowed) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "batch_not_allowed",
				Message: "batch events not allowed on this trigger",
			})
		}
		if errors.Is(err, service.ErrQuotaExceeded) {
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "quota_exceeded",
				Message: "public event quota exceeded for this trigger",
			})
		}
		if errors.Is(err, service.ErrBufferFull) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "buffer_full",
				Message: "event buffer is full, try again later",
			})
		}
		if errors.Is(err, service.ErrShuttingDown) {
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "shutting_down",
				Message: "server is shutting down, try again later",
			})
		}
		slog.Error("create public batch events by slug failed", "error", err, "slug", slug)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "ingest_failed",
			Message: "failed to ingest events",
		})
	}

	return c.Status(fiber.StatusAccepted).JSON(dto.BatchEventResponse{
		Accepted: accepted,
		Total:    len(req.Events),
	})
}

// GetEvents handles GET /api/v1/triggers/:id/events
// @Summary      List events
// @Description  Returns a paginated list of events for a trigger. Requires trigger:read:{id} or trigger:read:*. A caller who reads the trigger only because it is public (not its owner, a tenant member or a grantee) gets the events of the last 30 days only, like an anonymous visitor: an older from (and an older cursor when ascending) is moved to that bound, a window that ends before it is an empty list and an unreadable from or to is 400
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id      path      string                    true   "Trigger ID (UUID)"
// @Param        from    query     string                    false  "Start (default: now-1h). Supports relative time: now-1h, now-24h"
// @Param        to      query     string                    false  "End (default: now). Supports relative time"
// @Param        filter  query     string                    false  "JSON filter on metadata"
// @Param        sort    query     string                    false  "Sort order: asc or desc (default: desc)"
// @Param        limit   query     int                       false  "Max number of events (default: 100, max: 1000)"
// @Param        cursor  query     string                    false  "Opaque pagination cursor: next_cursor value of the previous page (a bare RFC3339 timestamp is deprecated)"
// @Success      200     {object}  dto.EventsListResponse    "List of events"
// @Failure      400     {object}  dto.ErrorResponse         "Invalid request"
// @Failure      401     {object}  dto.ErrorResponse         "Unauthorized"
// @Failure      403     {object}  dto.ErrorResponse         "Permissions insuffisantes"
// @Failure      404     {object}  dto.ErrorResponse         "Trigger not found"
// @Failure      500     {object}  dto.ErrorResponse         "Erreur interne"
// @Router       /triggers/{id}/events [get]
func (h *EventHandler) GetEvents(c *fiber.Ctx) error {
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

	// Parse query parameters
	var req dto.EventsRequest
	if err := c.QueryParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid query parameters",
		})
	}

	// Set defaults
	if req.From == "" {
		req.From = "now-1h"
	}
	if req.To == "" {
		req.To = "now"
	}
	if req.Sort == "" {
		req.Sort = "desc"
	}
	if req.Limit <= 0 {
		req.Limit = 100
	}
	if req.Limit > 1000 {
		req.Limit = 1000
	}

	// Validate sort order
	if req.Sort != "asc" && req.Sort != "desc" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "sort must be 'asc' or 'desc'",
		})
	}

	// Parse filter if provided
	var filter map[string]interface{}
	if req.Filter != "" {
		if err := json.Unmarshal([]byte(req.Filter), &filter); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid filter format",
			})
		}
	}

	// Parse cursor if provided
	var cursor *domain.EventCursor
	if req.Cursor != "" {
		parsed, err := domain.ParseEventCursor(req.Cursor)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid cursor format (pass back next_cursor as received)",
			})
		}
		cursor = parsed
	}

	// Get events
	result, err := h.eventService.GetEvents(c.Context(), auth.AccountID, triggerID, req.From, req.To, filter, req.Sort, req.Limit, cursor)
	if err != nil {
		if errors.Is(err, service.ErrInvalidTimeRange) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid from/to time range",
			})
		}
		if errors.Is(err, service.ErrReservedMetadataFilter) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "filter on reserved metadata fields is not allowed on a public trigger of someone else",
			})
		}
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "trigger does not belong to your account",
			})
		}
		slog.Error("get events failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "events_failed",
			Message: "failed to get events",
		})
	}

	return c.JSON(dto.NewEventsListResponse(result))
}

// ListEvents handles GET /api/v1/events
// @Summary      List the events of a set of triggers
// @Description  Returns a page of events from several triggers, in a global order (time, id). Exactly one scope parameter: owner (personal or tenant:{id}, same triggers as GET /triggers?owner=, without triggers shared through access), scope=all (personal, organizations and shared triggers), group_id, or trigger_ids (50 max). No scope parameter, or several: 400. Triggers the caller cannot read are ignored; trigger_ids returns skipped_trigger_ids (nonexistent and forbidden cannot be told apart). An inaccessible owner or group: 404. An API key must carry trigger:stats on every trigger, and tenant:read:{id} for an organization's triggers. Window bounded to 30 days (an older from is brought back to to - 30 days). Beyond 10000 triggers (scope=all) or 500 (other scopes) the response carries truncated=true and covers the oldest triggers, stably from one call to the next. Public triggers of another owner, read only through their public visibility, are returned without the server-generated metadata keys (_ prefix), as for an anonymous reader; a filter on a _ key is then rejected (400) for the whole call as soon as the scope contains one. With a cursor, the start of the window (asc) or its end (desc) is the cursor: a relative from/to recomputed on each page does not lose any event. Those triggers only return the events of the last 30 days before now; the other triggers of the call keep the whole window.
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        owner       query     string  false  "Scope: personal or tenant:{id}"
// @Param        scope        query     string  false  "Scope: all"
// @Param        group_id     query     string  false  "Scope: group ID (UUID)"
// @Param        trigger_ids  query     string  false  "Scope: comma-separated trigger IDs (50 max)"
// @Param        from         query     string  false  "Start (default: now-1h). Supports relative time: now-1h, now-24h"
// @Param        to           query     string  false  "End (default: now). Supports relative time"
// @Param        filter       query     string  false  "JSON filter on metadata"
// @Param        sort         query     string  false  "Sort order: asc or desc (default: desc)"
// @Param        limit        query     int     false  "Max number of events (default: 100, max: 200)"
// @Param        cursor       query     string  false  "Opaque pagination cursor: next_cursor value of the previous page"
// @Success      200          {object}  dto.ScopedEventsListResponse  "Page of events"
// @Failure      400          {object}  dto.ErrorResponse             "Invalid request"
// @Failure      401          {object}  dto.ErrorResponse             "Unauthorized"
// @Failure      404          {object}  dto.ErrorResponse             "Owner or group not found"
// @Failure      429          {object}  dto.ErrorResponse             "Too many concurrent listings"
// @Failure      500          {object}  dto.ErrorResponse             "Erreur interne"
// @Failure      503          {object}  dto.ErrorResponse             "Timeout"
// @Router       /events [get]
func (h *EventHandler) ListEvents(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req dto.ScopedEventsRequest
	if err := c.QueryParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid query parameters",
		})
	}

	spec, msg := parseScopeSpec(c, &req, auth.AccountID)
	if msg != "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: msg,
		})
	}

	if req.From == "" {
		req.From = "now-1h"
	}
	if req.To == "" {
		req.To = "now"
	}
	if req.Sort == "" {
		req.Sort = "desc"
	}
	if req.Sort != "asc" && req.Sort != "desc" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "sort must be 'asc' or 'desc'",
		})
	}

	var filter map[string]interface{}
	if req.Filter != "" {
		if err := json.Unmarshal([]byte(req.Filter), &filter); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid filter format",
			})
		}
	}

	var cursor *domain.EventCursor
	if req.Cursor != "" {
		parsed, err := domain.ParseEventCursor(req.Cursor)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid cursor format (pass back next_cursor as received)",
			})
		}
		cursor = parsed
	}

	result, err := h.eventService.GetScopedEvents(c.Context(), service.NewAuthSubjectFromContext(auth), *spec, req.From, req.To, filter, req.Sort, req.Limit, cursor)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrScopeNotFound):
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "scope not found",
			})
		case errors.Is(err, service.ErrInvalidScope):
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid scope",
			})
		case errors.Is(err, service.ErrReservedMetadataFilter):
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "filter on reserved metadata fields is not allowed when the scope holds a public trigger of someone else",
			})
		case errors.Is(err, service.ErrInvalidTimeRange):
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid from/to time range",
			})
		case errors.Is(err, service.ErrTooManyScopedEvents):
			return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
				Error:   "too_many_requests",
				Message: "too many concurrent event listings",
			})
		case errors.Is(err, service.ErrScopedEventsTimeout):
			return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
				Error:   "events_timeout",
				Message: "event listing timed out, narrow the window or the scope",
			})
		}
		slog.Error("list scoped events failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "events_failed",
			Message: "failed to get events",
		})
	}

	page := &port.EventsResult{Events: result.Events, NextCursor: result.NextCursor, HasMore: result.HasMore}
	return c.JSON(dto.NewScopedEventsListResponse(page, result.SkippedTriggerIDs, result.Truncated))
}

// parseScopeSpec reads the scope of GET /events: exactly one of owner, scope,
// group_id and trigger_ids. It returns a client-facing message when invalid. A
// parameter counts as given even when empty, so `owner=` is refused instead of
// silently widening to nothing, and no parameter at all is never scope=all.
func parseScopeSpec(c *fiber.Ctx, req *dto.ScopedEventsRequest, callerID uuid.UUID) (*service.ScopeSpec, string) {
	args := c.Context().QueryArgs()
	given := 0
	for _, name := range []string{"owner", "scope", "group_id", "trigger_ids"} {
		if args.Has(name) {
			given++
		}
	}
	if given != 1 {
		return nil, "exactly one of owner, scope, group_id and trigger_ids is required"
	}

	switch {
	case args.Has("owner"):
		owner, err := service.ParseOwnerFilter(req.Owner, callerID)
		if err != nil || owner == nil {
			return nil, "invalid owner (personal or tenant:<id>)"
		}
		return &service.ScopeSpec{Owner: owner}, ""
	case args.Has("scope"):
		if req.Scope != "all" {
			return nil, "invalid scope (all)"
		}
		return &service.ScopeSpec{All: true}, ""
	case args.Has("group_id"):
		id, err := uuid.Parse(req.GroupID)
		if err != nil {
			return nil, "invalid group_id"
		}
		return &service.ScopeSpec{GroupID: &id}, ""
	default:
		parts := strings.Split(req.TriggerIDs, ",")
		if len(parts) > service.MaxScopeTriggerIDs {
			return nil, fmt.Sprintf("trigger_ids holds at most %d ids", service.MaxScopeTriggerIDs)
		}
		ids := make([]uuid.UUID, 0, len(parts))
		for _, p := range parts {
			id, err := uuid.Parse(strings.TrimSpace(p))
			if err != nil {
				return nil, "invalid trigger_ids (comma separated UUIDs)"
			}
			ids = append(ids, id)
		}
		return &service.ScopeSpec{TriggerIDs: ids}, ""
	}
}

// GetEventsPublic handles GET /api/v1/public/triggers/:id/events
// @Summary      List public events
// @Description  Returns a paginated list of events for a public trigger (no authentication). Only the last 30 days before now are readable: an older from is moved to that bound, so is an older cursor when ascending, and a window that ends before it is an empty list.
// @Tags         Public
// @Accept       json
// @Produce      json
// @Param        id      path      string                    true   "Trigger ID (UUID)"
// @Param        from    query     string                    false  "Start (default: now-1h, oldest: now-30d)"
// @Param        to      query     string                    false  "End (default: now)"
// @Param        filter  query     string                    false  "JSON filter on metadata (reserved _* keys rejected)"
// @Param        sort    query     string                    false  "Sort order: asc or desc (default: desc)"
// @Param        limit   query     int                       false  "Max number of events (default: 100, max: 1000)"
// @Param        cursor  query     string                    false  "Opaque pagination cursor: next_cursor value of the previous page (a bare RFC3339 timestamp is deprecated)"
// @Success      200     {object}  dto.EventsListResponse    "List of events"
// @Failure      400     {object}  dto.ErrorResponse         "Invalid request"
// @Failure      404     {object}  dto.ErrorResponse         "Trigger not found or not public"
// @Router       /public/triggers/{id}/events [get]
func (h *EventHandler) GetEventsPublic(c *fiber.Ctx) error {
	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	// Parse query parameters
	var req dto.EventsRequest
	if err := c.QueryParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid query parameters",
		})
	}

	// Set defaults
	if req.From == "" {
		req.From = "now-1h"
	}
	if req.To == "" {
		req.To = "now"
	}
	if req.Sort == "" {
		req.Sort = "desc"
	}
	if req.Limit <= 0 {
		req.Limit = 100
	}
	if req.Limit > 1000 {
		req.Limit = 1000
	}

	// Validate sort order
	if req.Sort != "asc" && req.Sort != "desc" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "sort must be 'asc' or 'desc'",
		})
	}

	// Parse filter if provided
	var filter map[string]interface{}
	if req.Filter != "" {
		if err := json.Unmarshal([]byte(req.Filter), &filter); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid filter format",
			})
		}
	}

	// Parse cursor if provided
	var cursor *domain.EventCursor
	if req.Cursor != "" {
		parsed, err := domain.ParseEventCursor(req.Cursor)
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid cursor format (pass back next_cursor as received)",
			})
		}
		cursor = parsed
	}

	// Get events using public method
	result, err := h.eventService.GetEventsPublic(c.Context(), triggerID, req.From, req.To, filter, req.Sort, req.Limit, cursor)
	if err != nil {
		if errors.Is(err, service.ErrInvalidTimeRange) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid time range",
			})
		}
		if errors.Is(err, service.ErrReservedMetadataFilter) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "filter on reserved metadata fields is not allowed",
			})
		}
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found or not public",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "trigger does not belong to your account",
			})
		}
		slog.Error("get public events failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "events_failed",
			Message: "failed to get events",
		})
	}

	return c.JSON(dto.NewEventsListResponse(result))
}

// GetMetadataSchema handles GET /api/v1/triggers/:id/metadata
// @Summary      Get event metadata schema
// @Description  Returns discovered metadata fields and their inferred types from events of a trigger. field_stats gives, for each key of fields and over the same 1000 most recent events sampled for the types, present (events holding the key) and distinct (distinct values, capped at 1000 with distinct_capped=true), same computation as GET /events/schema. If the trigger is only readable through its public visibility (other owner), all _* server fields are removed from fields and field_stats. Such a caller also gets no field_stats.
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id   path      string                      true  "Trigger ID (UUID)"
// @Success      200  {object}  dto.MetadataSchemaResponse  "Metadata schema with field types"
// @Failure      400  {object}  dto.ErrorResponse           "Invalid request"
// @Failure      401  {object}  dto.ErrorResponse           "Unauthorized"
// @Failure      403  {object}  dto.ErrorResponse           "Insufficient permissions"
// @Failure      404  {object}  dto.ErrorResponse           "Trigger not found"
// @Failure      500  {object}  dto.ErrorResponse           "Internal error"
// @Router       /triggers/{id}/metadata [get]
func (h *EventHandler) GetMetadataSchema(c *fiber.Ctx) error {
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

	// Get metadata schema
	fields, total, publicOnly, err := h.eventService.GetMetadataSchema(c.Context(), auth.AccountID, triggerID)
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
				Message: "trigger does not belong to your account",
			})
		}
		slog.Error("get metadata schema failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "metadata_schema_failed",
			Message: "failed to get metadata schema",
		})
	}

	if publicOnly {
		return c.JSON(dto.NewPublicMetadataSchemaResponse(triggerID, fields, total))
	}
	return c.JSON(dto.NewMetadataSchemaResponse(triggerID, fields, total))
}

// GetMetadataFacets handles GET /api/v1/triggers/:id/metadata/facets
// @Summary      Get metadata field facets
// @Description  Returns the top values, coverage (present vs total events) and numeric min/max of one metadata field over ALL events of the range and filter. The range is clamped to the last 30 days. Server-injected "_" keys are accepted only when exposed by the metadata schema. Requires trigger:stats:{id} or trigger:stats:*. A caller who reads the trigger only because it is public (not its owner, a tenant member or a grantee) only gets the events of the last 30 days before now: an older from is moved to that bound and a range that ends before it gives an empty result
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id      path      string                       true   "Trigger ID (UUID)"
// @Param        field   query     string                       true   "Metadata key (max 128 characters)"
// @Param        from    query     string                       false  "Start (default: now-1h). Supports relative time: now-1h, now-24h"
// @Param        to      query     string                       false  "End (default: now). Supports relative time"
// @Param        filter  query     string                       false  "JSON filter on metadata"
// @Param        limit   query     int                          false  "Max top values (default: 5, max: 50, 0 skips them)"
// @Success      200     {object}  dto.MetadataFacetsResponse   "Facets of the field"
// @Failure      400     {object}  dto.ErrorResponse            "Invalid request"
// @Failure      401     {object}  dto.ErrorResponse            "Unauthorized"
// @Failure      403     {object}  dto.ErrorResponse            "Insufficient permissions"
// @Failure      404     {object}  dto.ErrorResponse            "Trigger not found"
// @Failure      429     {object}  dto.ErrorResponse            "Rate limit exceeded"
// @Failure      500     {object}  dto.ErrorResponse            "Internal error"
// @Router       /triggers/{id}/metadata/facets [get]
func (h *EventHandler) GetMetadataFacets(c *fiber.Ctx) error {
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

	// Parse query parameters
	var req dto.MetadataFacetsRequest
	if err := c.QueryParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid query parameters",
		})
	}

	if req.From == "" {
		req.From = "now-1h"
	}
	if req.To == "" {
		req.To = "now"
	}

	// Parse filter if provided
	var filter map[string]interface{}
	if req.Filter != "" {
		if err := json.Unmarshal([]byte(req.Filter), &filter); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid filter format",
			})
		}
	}

	result, err := h.eventService.GetMetadataFacets(c.Context(), auth.AccountID, triggerID, req.Field, req.From, req.To, filter, req.Limit)
	if err != nil {
		if errors.Is(err, service.ErrReservedMetadataFilter) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "filter on reserved metadata fields is not allowed on a public trigger of someone else",
			})
		}
		if errors.Is(err, service.ErrInvalidFacetField) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid field",
			})
		}
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "trigger does not belong to your account",
			})
		}
		if errors.Is(err, service.ErrInvalidTimeRange) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid from/to time range",
			})
		}
		slog.Error("get metadata facets failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "metadata_facets_failed",
			Message: "failed to get metadata facets",
		})
	}

	return c.JSON(dto.NewMetadataFacetsResponse(triggerID, req.Field, result))
}

// GetMetadataSchemaPublic handles GET /api/v1/public/triggers/:id/metadata
// @Summary      Get public event metadata schema
// @Description  Returns discovered metadata fields and their inferred types from events of a public trigger. _* server fields are removed from fields.
// @Tags         Public
// @Accept       json
// @Produce      json
// @Param        id   path      string                            true  "Trigger ID (UUID)"
// @Success      200  {object}  dto.PublicMetadataSchemaResponse  "Metadata schema with field types"
// @Failure      400  {object}  dto.ErrorResponse                 "Invalid request"
// @Failure      404  {object}  dto.ErrorResponse                 "Trigger not found or not public"
// @Failure      500  {object}  dto.ErrorResponse                 "Internal error"
// @Router       /public/triggers/{id}/metadata [get]
func (h *EventHandler) GetMetadataSchemaPublic(c *fiber.Ctx) error {
	// Parse trigger ID
	triggerIDStr := c.Params("id")
	triggerID, err := uuid.Parse(triggerIDStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	// Get metadata schema using public method
	fields, total, err := h.eventService.GetMetadataSchemaPublic(c.Context(), triggerID)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found or not public",
			})
		}
		if errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "trigger does not belong to your account",
			})
		}
		slog.Error("get public metadata schema failed", "error", err, "trigger_id", triggerID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "metadata_schema_failed",
			Message: "failed to get metadata schema",
		})
	}

	return c.JSON(dto.NewPublicMetadataSchemaResponse(triggerID, fields, total))
}
