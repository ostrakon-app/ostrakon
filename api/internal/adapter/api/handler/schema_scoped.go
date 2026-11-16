package handler

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v2"

	"github.com/hoka/becounted/internal/adapter/api/dto"
	"github.com/hoka/becounted/internal/adapter/api/middleware"
	"github.com/hoka/becounted/internal/core/service"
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
// @Summary      Schéma des métadonnées d'un ensemble de triggers
// @Description  Retourne le schéma de métadonnées fusionné de plusieurs triggers en un appel. Exactement un paramètre de périmètre: owner (personal ou tenant:{id}, sans les triggers partagés par accès), scope=all (personnel, organisations et triggers partagés), group_id, ou trigger_ids (50 max); aucun ou plusieurs: 400. Mêmes règles de périmètre que GET /events: triggers illisibles ignorés (trigger_ids renvoie skipped_trigger_ids), owner ou groupe inaccessible: 404, clé API avec trigger:stats par trigger et tenant:read:{id} pour une organisation, truncated=true au-delà de 10000 triggers (scope=all) ou 500 (autres), jamais 400. Pour chaque trigger, mêmes 1000 événements récents que GET /triggers/{id}/metadata, limités aux 30 derniers jours; fields est l'union des champs, et une clé vue avec plusieurs types garde le plus petit par ordre alphabétique (array, boolean, null, number, object, string), comme sur un trigger seul. total_events_analyzed est le nombre d'événements échantillonnés. Si un trigger du périmètre n'est lu que grâce à sa visibilité publique (autre propriétaire), tous les champs serveur _* sont retirés du schéma.
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        owner        query     string  false  "Périmètre: personal ou tenant:{id}"
// @Param        scope        query     string  false  "Périmètre: all"
// @Param        group_id     query     string  false  "Périmètre: ID du groupe (UUID)"
// @Param        trigger_ids  query     string  false  "Périmètre: IDs de triggers séparés par des virgules (50 max)"
// @Success      200          {object}  dto.ScopedSchemaResponse  "Schéma fusionné"
// @Failure      400          {object}  dto.ErrorResponse         "Requête invalide"
// @Failure      401          {object}  dto.ErrorResponse         "Non autorisé"
// @Failure      404          {object}  dto.ErrorResponse         "Owner ou groupe introuvable"
// @Failure      429          {object}  dto.ErrorResponse         "Trop d'appels simultanés"
// @Failure      500          {object}  dto.ErrorResponse         "Erreur interne"
// @Failure      503          {object}  dto.ErrorResponse         "Délai dépassé"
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
	return c.JSON(dto.NewScopedSchemaResponse(result.Fields, result.SampledEvents, result.SkippedTriggerIDs, result.Truncated))
}

// GetScopedFacets handles GET /api/v1/events/facets
// @Summary      Facettes d'un champ de métadonnées sur un ensemble de triggers
// @Description  Retourne les valeurs les plus fréquentes, la couverture (present sur total_events) et le min/max numérique d'un champ sur TOUS les événements de la fenêtre et du filtre, pour l'ensemble du périmètre. Les comptes sont exacts: les valeurs sont regroupées sur tout le périmètre avant de garder les N premières (ce n'est pas une fusion des tops par trigger). Mêmes paramètres et mêmes règles que GET /triggers/{id}/metadata/facets (field obligatoire, limit défaut 5, max 50, 0 sans valeurs, fenêtre bornée aux 30 derniers jours, from défaut now-1h), avec les règles de périmètre de GET /events: exactement un paramètre owner, scope=all, group_id ou trigger_ids (50 max); triggers illisibles ignorés (trigger_ids renvoie skipped_trigger_ids); owner ou groupe inaccessible: 404; clé API avec trigger:stats par trigger et tenant:read:{id} pour une organisation; truncated=true au-delà de 10000 triggers (scope=all) ou 500 (autres). Si un trigger du périmètre n'est lu que grâce à sa visibilité publique (autre propriétaire), un field ou un filter sur une clé _ est refusé (400). Une clé _ n'est acceptée que si le schéma fusionné l'expose.
// @Tags         Events
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        owner        query     string  false  "Périmètre: personal ou tenant:{id}"
// @Param        scope        query     string  false  "Périmètre: all"
// @Param        group_id     query     string  false  "Périmètre: ID du groupe (UUID)"
// @Param        trigger_ids  query     string  false  "Périmètre: IDs de triggers séparés par des virgules (50 max)"
// @Param        field        query     string  true   "Clé de métadonnée (128 caractères max)"
// @Param        from         query     string  false  "Début (défaut: now-1h). Supporte temps relatif: now-1h, now-24h"
// @Param        to           query     string  false  "Fin (défaut: now). Supporte temps relatif"
// @Param        filter       query     string  false  "Filtre JSON sur les métadonnées"
// @Param        limit        query     int     false  "Nombre max de valeurs (défaut: 5, max: 50, 0 les ignore)"
// @Success      200          {object}  dto.ScopedFacetsResponse  "Facettes du champ"
// @Failure      400          {object}  dto.ErrorResponse         "Requête invalide"
// @Failure      401          {object}  dto.ErrorResponse         "Non autorisé"
// @Failure      404          {object}  dto.ErrorResponse         "Owner ou groupe introuvable"
// @Failure      429          {object}  dto.ErrorResponse         "Trop d'appels simultanés"
// @Failure      500          {object}  dto.ErrorResponse         "Erreur interne"
// @Failure      503          {object}  dto.ErrorResponse         "Délai dépassé"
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
