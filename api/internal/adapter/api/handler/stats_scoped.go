package handler

import (
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/middleware"
	"github.com/hokanosekai/becounted/api/internal/core/service"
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
// @Summary      Statistiques d'un ensemble de triggers, par trigger
// @Description  Retourne les buckets de stats de plusieurs triggers en un appel (sparklines de listes). by=trigger est obligatoire (sans lui: 400). Exactement un paramètre de périmètre: owner (personal ou tenant:{id}, mêmes triggers que GET /triggers?owner=, sans les triggers partagés par accès), scope=all (personnel, organisations et triggers partagés), group_id, ou trigger_ids (50 max). Aucun paramètre de périmètre, ou plusieurs: 400. Les triggers que l'appelant ne peut pas lire sont ignorés; trigger_ids renvoie skipped_trigger_ids (inexistant et interdit ne se distinguent pas). Un owner ou un groupe inaccessible: 404. Une clé API doit porter trigger:stats sur chaque trigger, et tenant:read:{id} pour les triggers d'une organisation. Les buckets sont ceux de GET /triggers/{id}/stats (mêmes intervalles, même alignement, seuls les buckets non vides, 10000 max par trigger); un trigger lisible sans événement a buckets=[]. Fenêtre bornée à 30 jours (un from plus ancien est ramené à to - 30 jours). Plus de 200000 buckets au total: 400. Au-delà de 10000 triggers (scope=all) ou 500 (autres périmètres) la réponse porte truncated=true et couvre les triggers les plus anciens. Les triggers publics d'un autre propriétaire, lus uniquement grâce à leur visibilité publique, refusent un filter sur une clé _ (400) pour tout l'appel.
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        owner        query     string  false  "Périmètre: personal ou tenant:{id}"
// @Param        scope        query     string  false  "Périmètre: all"
// @Param        group_id     query     string  false  "Périmètre: ID du groupe (UUID)"
// @Param        trigger_ids  query     string  false  "Périmètre: IDs de triggers séparés par des virgules (50 max)"
// @Param        by           query     string  true   "Regroupement: trigger"
// @Param        from         query     string  false  "Début (défaut: now-1h). Supporte temps relatif: now-1h, now-24h"
// @Param        to           query     string  false  "Fin (défaut: now). Supporte temps relatif"
// @Param        interval     query     string  false  "Intervalle des buckets (défaut: 1m). Ex: 1m, 5m, 1h, 1d"
// @Param        filter       query     string  false  "Filtre JSON sur les métadonnées"
// @Success      200          {object}  dto.ScopedStatsResponse  "Buckets par trigger"
// @Failure      400          {object}  dto.ErrorResponse        "Requête invalide"
// @Failure      401          {object}  dto.ErrorResponse        "Non autorisé"
// @Failure      404          {object}  dto.ErrorResponse        "Owner ou groupe introuvable"
// @Failure      429          {object}  dto.ErrorResponse        "Trop d'appels simultanés"
// @Failure      500          {object}  dto.ErrorResponse        "Erreur interne"
// @Failure      503          {object}  dto.ErrorResponse        "Délai dépassé"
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
// @Summary      Statistiques publiques d'un ensemble de triggers
// @Description  Retourne les buckets de stats des triggers publics parmi trigger_ids (50 max), sans authentification. Tout autre id (trigger privé ou inexistant) est renvoyé dans skipped_trigger_ids sans qu'on puisse les distinguer. Mêmes buckets que GET /public/triggers/{id}/stats; fenêtre bornée à 30 jours; un filter sur une clé réservée _ est refusé (400).
// @Tags         Public
// @Accept       json
// @Produce      json
// @Param        trigger_ids  query     string  true   "IDs de triggers séparés par des virgules (50 max)"
// @Param        from         query     string  false  "Début (défaut: now-1h)"
// @Param        to           query     string  false  "Fin (défaut: now)"
// @Param        interval     query     string  false  "Intervalle (défaut: 1m)"
// @Param        filter       query     string  false  "Filtre JSON sur les métadonnées (clés réservées _* refusées)"
// @Success      200          {object}  dto.ScopedStatsResponse  "Buckets par trigger public"
// @Failure      400          {object}  dto.ErrorResponse        "Requête invalide"
// @Failure      500          {object}  dto.ErrorResponse        "Erreur interne"
// @Failure      429          {object}  dto.ErrorResponse        "Trop de requêtes simultanées"
// @Failure      503          {object}  dto.ErrorResponse        "Délai dépassé"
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
		return c.Status(fiber.StatusServiceUnavailable).JSON(dto.ErrorResponse{
			Error:   "stats_timeout",
			Message: "stats request timed out, narrow the window or the scope",
		}), true
	}
	return nil, false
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
