package handler

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/middleware"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
)

// ScopedMetadataHandler handles the multi-trigger metadata schema and facets endpoints.
type ScopedMetadataHandler struct {
	metadataService *service.ScopedMetadataService
}

// NewScopedMetadataHandler creates a new scoped metadata handler
func NewScopedMetadataHandler(metadataService *service.ScopedMetadataService) *ScopedMetadataHandler {
	return &ScopedMetadataHandler{metadataService: metadataService}
}

// GetScopedSchema handles GET /api/v1/events/schema
// @Summary      Metadata schema of a set of triggers
// @Description  Returns the merged metadata schema of several triggers in one call. Exactly one scope parameter: owner (personal or tenant:{id}, without triggers shared through access), scope=all (personal, organizations and shared triggers), group_id, or trigger_ids (50 max); none or several: 400. Same scope rules as GET /events: unreadable triggers are ignored (trigger_ids returns skipped_trigger_ids), inaccessible owner or group: 404, API key with trigger:stats per trigger and tenant:read:{id} for an organization, truncated=true beyond 10000 triggers (scope=all) or 500 (others), never 400. For each trigger, the same 1000 recent events as GET /triggers/{id}/metadata, limited to the last 30 days; fields is the union of the fields, and a key seen with several types keeps the smallest in alphabetical order (array, boolean, null, number, object, string), as on a single trigger. total_events_analyzed is the number of sampled events. field_stats gives, for each key of fields and over those same sampled events, present (events holding the key) and distinct (distinct values, capped at 1000 with distinct_capped=true), computed in the same single query. If a trigger of the scope is only readable through its public visibility (other owner), all _* server fields are removed from the schema. field_stats is then absent.
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        owner        query     string  false  "Scope: personal or tenant:{id}"
// @Param        scope        query     string  false  "Scope: all"
// @Param        group_id     query     string  false  "Scope: group ID (UUID)"
// @Param        trigger_ids  query     string  false  "Scope: comma-separated trigger IDs (50 max)"
// @Success      200          {object}  dto.ScopedSchemaResponse  "Merged schema"
// @Failure      400          {object}  dto.ErrorResponse         "Invalid request"
// @Failure      401          {object}  dto.ErrorResponse         "Unauthorized"
// @Failure      404          {object}  dto.ErrorResponse         "Owner or group not found"
// @Failure      429          {object}  dto.ErrorResponse         "Too many concurrent calls"
// @Failure      500          {object}  dto.ErrorResponse         "Erreur interne"
// @Failure      503          {object}  dto.ErrorResponse         "Timeout"
// @Router       /events/schema [get]
func (h *ScopedMetadataHandler) GetScopedSchema(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req dto.ScopedSchemaRequest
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

	result, err := h.metadataService.GetScopedSchema(c.Context(), service.NewAuthSubjectFromContext(auth), *spec)
	if err != nil {
		if resp, handled := scopedMetadataError(c, err); handled {
			return resp
		}
		slog.Error("get scoped metadata schema failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "metadata_schema_failed",
			Message: "failed to get metadata schema",
		})
	}
	response := dto.NewScopedSchemaResponse(result.Fields, result.SampledEvents, result.SkippedTriggerIDs, result.Truncated)
	if result.PublicOnly {
		return c.JSON(dto.NewPublicScopedSchemaResponse(response))
	}
	return c.JSON(response)
}

// GetScopedFacets handles GET /api/v1/events/facets
// @Summary      Facets of a metadata field over a set of triggers
// @Description  Returns the most frequent values, the coverage (present out of total_events) and the numeric min/max of a field over ALL events of the window and filter, for the whole scope. Counts are exact: values are grouped over the whole scope before keeping the top N (this is not a merge of per-trigger tops). Same parameters and rules as GET /triggers/{id}/metadata/facets (field required, limit default 5, max 50, 0 without values, window bounded to the last 30 days, from defaults to now-1h), with the scope rules of GET /events: exactly one of owner, scope=all, group_id or trigger_ids (50 max); unreadable triggers are ignored (trigger_ids returns skipped_trigger_ids); inaccessible owner or group: 404; API key with trigger:stats per trigger and tenant:read:{id} for an organization; truncated=true beyond 10000 triggers (scope=all) or 500 (others). If a trigger of the scope is only readable through its public visibility (other owner), a field or a filter on a _ key is rejected (400). A _ key is only accepted if the merged schema exposes it. The triggers read only because they are public only count their events of the last 30 days before now; the other triggers of the call keep the whole window.
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        owner        query     string  false  "Scope: personal or tenant:{id}"
// @Param        scope        query     string  false  "Scope: all"
// @Param        group_id     query     string  false  "Scope: group ID (UUID)"
// @Param        trigger_ids  query     string  false  "Scope: comma-separated trigger IDs (50 max)"
// @Param        field        query     string  true   "Metadata key (128 characters max)"
// @Param        from         query     string  false  "Start (default: now-1h). Supports relative time: now-1h, now-24h"
// @Param        to           query     string  false  "End (default: now). Supports relative time"
// @Param        filter       query     string  false  "JSON filter on metadata"
// @Param        limit        query     int     false  "Max number of values (default: 5, max: 50, 0 skips them)"
// @Success      200          {object}  dto.ScopedFacetsResponse  "Field facets"
// @Failure      400          {object}  dto.ErrorResponse         "Invalid request"
// @Failure      401          {object}  dto.ErrorResponse         "Unauthorized"
// @Failure      404          {object}  dto.ErrorResponse         "Owner or group not found"
// @Failure      429          {object}  dto.ErrorResponse         "Too many concurrent calls"
// @Failure      500          {object}  dto.ErrorResponse         "Erreur interne"
// @Failure      503          {object}  dto.ErrorResponse         "Timeout"
// @Router       /events/facets [get]
func (h *ScopedMetadataHandler) GetScopedFacets(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req dto.ScopedFacetsRequest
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

	// Defaults of GET /triggers/:id/metadata/facets.
	if req.From == "" {
		req.From = "now-1h"
	}
	if req.To == "" {
		req.To = "now"
	}
	filter, ok := parseStatsFilter(req.Filter)
	if !ok {
		return invalidFilter(c)
	}

	result, err := h.metadataService.GetScopedFacets(c.Context(), service.NewAuthSubjectFromContext(auth), *spec, req.Field, req.From, req.To, filter, req.Limit)
	if err != nil {
		if resp, handled := scopedMetadataError(c, err); handled {
			return resp
		}
		slog.Error("get scoped metadata facets failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "metadata_facets_failed",
			Message: "failed to get metadata facets",
		})
	}
	return c.JSON(dto.NewScopedFacetsResponse(req.Field, result.Result, result.SkippedTriggerIDs, result.Truncated))
}

// scopedMetadataError maps the sentinel errors of the schema and facets endpoints
// on top of the scope ones scopedStatsError already covers; handled is false for
// anything else (a 500 for the caller to log).
func scopedMetadataError(c *fiber.Ctx, err error) (resp error, handled bool) {
	switch {
	case errors.Is(err, service.ErrInvalidFacetField):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid field",
		}), true
	case errors.Is(err, service.ErrInvalidMeasure):
		return invalidMeasure(c), true
	case errors.Is(err, service.ErrInvalidTimezone):
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid timezone",
		}), true
	case errors.Is(err, service.ErrTooManyScopedMetadata):
		return c.Status(fiber.StatusTooManyRequests).JSON(dto.ErrorResponse{
			Error:   "too_many_requests",
			Message: "too many concurrent metadata requests",
		}), true
	case errors.Is(err, service.ErrScopedMetadataTimeout):
		return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
			Error:   "metadata_timeout",
			Message: "metadata request timed out, narrow the window or the scope",
		}), true
	}
	return scopedStatsError(c, err)
}

// invalidMeasure answers a measure that is not count or sum:<metadata key>.
func invalidMeasure(c *fiber.Ctx) error {
	return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
		Error:   "invalid_request",
		Message: "invalid measure, expected count or sum:<metadata key>",
	})
}

// GetScopedBreakdown handles GET /api/v1/events/breakdown
// @Summary      Exact breakdown of the events of a set of triggers
// @Description  Counts the events of the WHOLE scope and the whole window by the value of one axis (dimension), or by pair of values of two axes (cross): this is what the panels show (donut, bars, table, heatmap, punchcard, stacked). dimension and cross are hour (0-23), weekday (1 Monday to 7 Sunday), @country (sender country, server key _geo_country) or a metadata key; hour and weekday are read in the tz time zone (IANA name, default UTC, otherwise 400). Without cross, buckets lists the first limit values (default 20, max 50; natural order for hour and weekday, otherwise by descending count then value) and total counts every event carrying the dimension: total minus the sum of the buckets is what limit cut off. With cross, pairs lists the pairs of the first limit dimension values; a null cross_key groups the cross values beyond limit; events missing either value are not counted. Only scalar values (non-empty string, number, boolean) form a bucket. measure=sum:<key> (default count) gives the sum of a numeric metadata key per value instead of the number of events: each bucket and pair then carries value (the sum) next to count (the events summed), total_value is the sum behind total, and values are ranked by descending sum; it reads raw events only, ignores the events whose key is missing or not a JSON number, and an invalid measure or key (empty, over 128 characters, control characters, or a _ key for a public trigger of someone else) is rejected (400). Counts are exact: values are grouped over the whole scope before cutting, in a single SQL query. Window bounded to the last 30 days (from defaults to now-1h), same scope rules as GET /events: exactly one of owner, scope=all, group_id or trigger_ids (50 max); unreadable triggers are ignored (trigger_ids returns skipped_trigger_ids); inaccessible owner or group: 404; API key with trigger:stats per trigger and tenant:read:{id} for an organization; truncated=true beyond 10000 triggers (scope=all) or 500 (others). If a trigger of the scope is only readable through its public visibility (other owner), a dimension, a cross or a filter on a _ key (including @country) is rejected (400). The triggers read only because they are public only count their events of the last 30 days before now; the other triggers of the call keep the whole window.
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        owner        query     string  false  "Scope: personal or tenant:{id}"
// @Param        scope        query     string  false  "Scope: all"
// @Param        group_id     query     string  false  "Scope: group ID (UUID)"
// @Param        trigger_ids  query     string  false  "Scope: comma-separated trigger IDs (50 max)"
// @Param        dimension    query     string  true   "Axis: hour, weekday, @country or metadata key (128 characters max)"
// @Param        cross        query     string  false  "Second axis (same values as dimension)"
// @Param        tz           query     string  false  "IANA time zone for hour and weekday (default: UTC)"
// @Param        from         query     string  false  "Start (default: now-1h). Supports relative time: now-1h, now-24h"
// @Param        to           query     string  false  "End (default: now). Supports relative time"
// @Param        filter       query     string  false  "JSON filter on metadata"
// @Param        measure      query     string  false  "count (default) or sum:{metadata key}: sums that numeric key per value, read on raw events; events whose key is missing or not a JSON number are ignored"
// @Param        limit        query     int     false  "Max number of values per metadata axis (default: 20, max: 50)"
// @Success      200          {object}  dto.ScopedBreakdownResponse  "Breakdown"
// @Failure      400          {object}  dto.ErrorResponse            "Invalid request"
// @Failure      401          {object}  dto.ErrorResponse            "Unauthorized"
// @Failure      404          {object}  dto.ErrorResponse            "Owner or group not found"
// @Failure      429          {object}  dto.ErrorResponse            "Too many concurrent calls"
// @Failure      500          {object}  dto.ErrorResponse            "Erreur interne"
// @Failure      503          {object}  dto.ErrorResponse            "Timeout"
// @Router       /events/breakdown [get]
func (h *ScopedMetadataHandler) GetScopedBreakdown(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req dto.ScopedBreakdownRequest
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

	if req.From == "" {
		req.From = "now-1h"
	}
	if req.To == "" {
		req.To = "now"
	}
	filter, ok := parseStatsFilter(req.Filter)
	if !ok {
		return invalidFilter(c)
	}

	result, err := h.metadataService.GetScopedBreakdown(c.Context(), service.NewAuthSubjectFromContext(auth), *spec, req.Dimension, req.Cross, req.TZ, req.Measure, req.From, req.To, filter, req.Limit)
	if err != nil {
		if resp, handled := scopedMetadataError(c, err); handled {
			return resp
		}
		slog.Error("get scoped breakdown failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "breakdown_failed",
			Message: "failed to get breakdown",
		})
	}
	return c.JSON(dto.NewScopedBreakdownResponse(result))
}
