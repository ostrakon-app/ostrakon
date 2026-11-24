package handler

import (
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

// ScopedStatsHandler handles the multi-trigger stats endpoints.
type ScopedStatsHandler struct {
	statsService *service.ScopedStatsService
}

// NewScopedStatsHandler creates a new scoped stats handler
func NewScopedStatsHandler(statsService *service.ScopedStatsService) *ScopedStatsHandler {
	return &ScopedStatsHandler{statsService: statsService}
}

// GetScopedStats handles GET /api/v1/stats
// @Summary      Statistics of a set of triggers, per trigger
// @Description  Returns the stats buckets of several triggers in one call (list sparklines). by=trigger is required (without it: 400). Exactly one scope parameter: owner (personal or tenant:{id}, same triggers as GET /triggers?owner=, without triggers shared through access), scope=all (personal, organizations and shared triggers), group_id, or trigger_ids (50 max). No scope parameter, or several: 400. Triggers the caller cannot read are ignored; trigger_ids returns skipped_trigger_ids (nonexistent and forbidden cannot be told apart). An inaccessible owner or group: 404. An API key must carry trigger:stats on every trigger, and tenant:read:{id} for an organization's triggers. Buckets are those of GET /triggers/{id}/stats (same intervals, same alignment, only non-empty buckets, 10000 max per trigger); a readable trigger without events has buckets=[]. Window bounded to 30 days (an older from is brought back to to - 30 days). More than 200000 buckets in total: 400. Beyond 10000 triggers (scope=all) or 500 (other scopes) the response carries truncated=true and covers the oldest triggers. Public triggers of another owner, read only through their public visibility, reject a filter on a _ key (400) for the whole call.
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        owner        query     string  false  "Scope: personal or tenant:{id}"
// @Param        scope        query     string  false  "Scope: all"
// @Param        group_id     query     string  false  "Scope: group ID (UUID)"
// @Param        trigger_ids  query     string  false  "Scope: comma-separated trigger IDs (50 max)"
// @Param        by           query     string  true   "Regroupement: trigger"
// @Param        from         query     string  false  "Start (default: now-1h). Supports relative time: now-1h, now-24h"
// @Param        to           query     string  false  "End (default: now). Supports relative time"
// @Param        interval     query     string  false  "Bucket interval (default: 1m). E.g. 1m, 5m, 1h, 1d"
// @Param        filter       query     string  false  "JSON filter on metadata"
// @Success      200          {object}  dto.ScopedStatsResponse  "Buckets per trigger"
// @Failure      400          {object}  dto.ErrorResponse        "Invalid request"
// @Failure      401          {object}  dto.ErrorResponse        "Unauthorized"
// @Failure      404          {object}  dto.ErrorResponse        "Owner or group not found"
// @Failure      429          {object}  dto.ErrorResponse        "Too many concurrent calls"
// @Failure      500          {object}  dto.ErrorResponse        "Erreur interne"
// @Failure      503          {object}  dto.ErrorResponse        "Timeout"
// @Router       /stats [get]
func (h *ScopedStatsHandler) GetScopedStats(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req dto.ScopedStatsRequest
	if err := c.QueryParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid query parameters",
		})
	}

	spec, msg := parseScopeSpec(c, &dto.ScopedEventsRequest{
		Owner: req.Owner, Scope: req.Scope, GroupID: req.GroupID, TriggerIDs: req.TriggerIDs,
	}, auth.AccountID)
	if msg != "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: msg,
		})
	}
	if req.By != "trigger" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "by=trigger is required",
		})
	}

	from, to, interval := statsDefaults(req.From, req.To, req.Interval)
	filter, ok := parseStatsFilter(req.Filter)
	if !ok {
		return invalidFilter(c)
	}

	result, err := h.statsService.GetScopedStats(c.Context(), service.NewAuthSubjectFromContext(auth), *spec, from, to, interval, filter)
	if err != nil {
		if resp, handled := scopedStatsError(c, err); handled {
			return resp
		}
		slog.Error("get scoped stats failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "stats_failed",
			Message: "failed to get stats",
		})
	}
	return c.JSON(newScopedStatsResponse(result))
}

// GetPublicScopedStats handles GET /api/v1/public/stats
// @Summary      Public statistics of a set of triggers
// @Description  Returns the stats buckets of the public triggers among trigger_ids (50 max), without authentication. Any other id (private or nonexistent trigger) is returned in skipped_trigger_ids without being distinguishable. Same buckets as GET /public/triggers/{id}/stats; window bounded to 30 days; a filter on a reserved _ key is rejected (400).
// @Tags         Public
// @Accept       json
// @Produce      json
// @Param        trigger_ids  query     string  true   "Comma-separated trigger IDs (50 max)"
// @Param        from         query     string  false  "Start (default: now-1h)"
// @Param        to           query     string  false  "End (default: now)"
// @Param        interval     query     string  false  "Interval (default: 1m)"
// @Param        filter       query     string  false  "JSON filter on metadata (reserved _* keys rejected)"
// @Success      200          {object}  dto.ScopedStatsResponse  "Buckets per public trigger"
// @Failure      400          {object}  dto.ErrorResponse        "Invalid request"
// @Failure      500          {object}  dto.ErrorResponse        "Erreur interne"
// @Failure      429          {object}  dto.ErrorResponse        "Too many concurrent requests"
// @Failure      503          {object}  dto.ErrorResponse        "Timeout"
// @Router       /public/stats [get]
func (h *ScopedStatsHandler) GetPublicScopedStats(c *fiber.Ctx) error {
	var req dto.PublicScopedStatsRequest
	if err := c.QueryParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid query parameters",
		})
	}

	// Only trigger_ids is a public scope: any other scope parameter fails the
	// "exactly one" rule of parseScopeSpec.
	spec, msg := parseScopeSpec(c, &dto.ScopedEventsRequest{TriggerIDs: req.TriggerIDs}, uuid.Nil)
	if msg == "" && spec.TriggerIDs == nil {
		msg = "trigger_ids is required"
	}
	if msg != "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: msg,
		})
	}

	from, to, interval := statsDefaults(req.From, req.To, req.Interval)
	filter, ok := parseStatsFilter(req.Filter)
	if !ok {
		return invalidFilter(c)
	}

	result, err := h.statsService.GetPublicScopedStats(c.Context(), middleware.GetClientIP(c), spec.TriggerIDs, from, to, interval, filter)
	if err != nil {
		if resp, handled := scopedStatsError(c, err); handled {
			return resp
		}
		slog.Error("get public scoped stats failed", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "stats_failed",
			Message: "failed to get stats",
		})
	}
	return c.JSON(newScopedStatsResponse(result))
}

// statsDefaults applies the defaults of GET /triggers/:id/stats.
func statsDefaults(from, to, interval string) (string, string, string) {
	if from == "" {
		from = "now-1h"
	}
	if to == "" {
		to = "now"
	}
	if interval == "" {
		interval = "1m"
	}
	return from, to, interval
}

// parseStatsFilter reads the JSON filter parameter; false when it is malformed.
func parseStatsFilter(raw string) (map[string]interface{}, bool) {
	if raw == "" {
		return nil, true
	}
	var filter map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &filter); err != nil {
		return nil, false
	}
	return filter, true
}

func invalidFilter(c *fiber.Ctx) error {
	return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
		Error:   "invalid_request",
		Message: "invalid filter format",
	})
}

// scopedStatsError maps the sentinel errors both endpoints share; handled is
// false for anything else (a 500 for the caller to log).
func scopedStatsError(c *fiber.Ctx, err error) (resp error, handled bool) {
	switch {
	case errors.Is(err, service.ErrScopeNotFound):
		return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
			Error:   "not_found",
			Message: "scope not found",
		}), true
	case errors.Is(err, service.ErrInvalidScope):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid scope",
		}), true
	case errors.Is(err, service.ErrReservedMetadataFilter):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "filter on reserved metadata fields is not allowed when the scope holds a public trigger of someone else",
		}), true
	case errors.Is(err, service.ErrInvalidTimeRange):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid from/to time range",
		}), true
	case errors.Is(err, service.ErrInvalidStatsInterval):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid interval",
		}), true
	case errors.Is(err, service.ErrScopedStatsTooLarge):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "too many buckets, use a wider interval or a narrower window",
		}), true
	case errors.Is(err, service.ErrTooManyScopedStats):
		return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
			Error:   "too_many_requests",
			Message: "too many concurrent stats requests",
		}), true
	case errors.Is(err, service.ErrScopedStatsTimeout):
		return statsTimeout(c), true
	}
	return nil, false
}

// statsTimeout answers 503 when a stats query exceeded its bound.
func statsTimeout(c *fiber.Ctx) error {
	slog.Warn("stats query timed out", "path", c.Path())
	return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
		Error:   "stats_timeout",
		Message: "stats request timed out, narrow the window or the scope",
	})
}

// newScopedStatsResponse maps a service result to the by-trigger response.
func newScopedStatsResponse(result *service.ScopedStats) *dto.ScopedStatsResponse {
	triggers := make(map[string]dto.TriggerBucketsResponse, len(result.Triggers))
	for _, t := range result.Triggers {
		buckets := make([]dto.BucketResponse, len(t.Buckets))
		for i, b := range t.Buckets {
			buckets[i] = dto.BucketResponse{Time: b.Time, Count: b.Count}
		}
		triggers[t.TriggerID.String()] = dto.TriggerBucketsResponse{Buckets: buckets}
	}
	skipped := result.SkippedTriggerIDs
	if skipped == nil {
		skipped = []uuid.UUID{}
	}
	return &dto.ScopedStatsResponse{Triggers: triggers, SkippedTriggerIDs: skipped, Truncated: result.Truncated}
}
