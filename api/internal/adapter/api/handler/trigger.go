package handler

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/adapter/api/dto"
	"github.com/hokanosekai/becounted/api/internal/adapter/api/middleware"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/core/service"
)

// TriggerHandler handles trigger endpoints
type TriggerHandler struct {
	triggerService *service.TriggerService
	eventRepo      port.EventRepository
	subscriptions  port.StreamSubscriptions
}

// NewTriggerHandler creates a new trigger handler
func NewTriggerHandler(triggerService *service.TriggerService, eventRepo port.EventRepository) *TriggerHandler {
	return &TriggerHandler{
		triggerService: triggerService,
		eventRepo:      eventRepo,
	}
}

// WithStreamSubscriptions wires the SSE registry so live streams follow the
// account's trigger set.
func (h *TriggerHandler) WithStreamSubscriptions(subscriptions port.StreamSubscriptions) *TriggerHandler {
	h.subscriptions = subscriptions
	return h
}

// subscribeStreams adds a newly created trigger to the account's open streams.
// A stream resolves its subscriptions once, at connect: without this, a trigger
// created while the account is connected stays silent until the client
// reconnects. The trigger's owner is carried so a workspace-scoped stream only
// picks up triggers that belong to its workspace.
//
// Only the acting account's streams are updated. Other members of a tenant that
// gains a tenant-owned trigger are not notified; they pick it up on their next
// reconnect.
func (h *TriggerHandler) subscribeStreams(accountID, triggerID uuid.UUID, ownerType domain.OwnerType, ownerID uuid.UUID) {
	if h.subscriptions == nil {
		return
	}

	if updated := h.subscriptions.SubscribeAccountToTrigger(accountID, triggerID, ownerType, ownerID); updated > 0 {
		slog.Debug("subscribed SSE streams to new trigger",
			"account_id", accountID, "trigger_id", triggerID, "streams_updated", updated)
	}
}

// unsubscribeStreams drops a deleted trigger from the account's open streams.
// Like subscribeStreams, it only covers the acting account's streams: another
// tenant member keeps a subscription to the deleted trigger, which is harmless
// because nothing is distributed for it anymore.
func (h *TriggerHandler) unsubscribeStreams(accountID, triggerID uuid.UUID) {
	if h.subscriptions == nil {
		return
	}

	if updated := h.subscriptions.UnsubscribeAccountFromTrigger(accountID, triggerID); updated > 0 {
		slog.Debug("unsubscribed SSE streams from deleted trigger",
			"account_id", accountID, "trigger_id", triggerID, "streams_updated", updated)
	}
}

// List handles GET /api/v1/triggers
// @Summary      Lister les triggers
// @Description  Retourne tous les triggers du compte authentifié. Optionnellement filtrer par tags ou par owner. owner=all retourne tout ce que le compte voit (personnel, organisations dont il est membre, triggers partagés par accès), sans les triggers publics de tiers, trié par (created_at, id) et plafonné à 10000 : la réponse porte alors l'en-tête X-Truncated: true si le plafond est atteint, et owner_name nomme l'organisation. Les tags s'appliquent aussi à owner=all.
// @Tags         Triggers
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        tags   query     string               false  "Filtrer par tags (comma-separated)"
// @Param        owner  query     string               false  "Scope the list to an owner workspace: 'personal', 'tenant:<id>' or 'all'. personal and tenant take precedence over tags when both are set; all applies tags."
// @Success      200    {array}   dto.TriggerResponse  "Liste des triggers"
// @Failure      400    {object}  dto.ErrorResponse    "Filtre owner invalide"
// @Failure      401    {object}  dto.ErrorResponse    "Non autorisé"
// @Failure      403    {object}  dto.ErrorResponse    "Non membre du tenant"
// @Failure      500    {object}  dto.ErrorResponse    "Erreur interne"
// @Router       /triggers [get]
func (h *TriggerHandler) List(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	ownerFilter, err := service.ParseOwnerListFilter(c.Query("owner"), auth.AccountID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid owner filter (expected 'personal', 'tenant:<id>' or 'all')",
		})
	}

	if ownerFilter != nil && ownerFilter.All {
		return h.listAll(c, auth)
	}

	// Tenant-scoped lists require the credential's tenant:read:<id> scope in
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

	var triggers []*domain.Trigger
	var quotas map[uuid.UUID]*domain.PublicEventQuota

	switch {
	case ownerFilter != nil:
		triggers, err = h.triggerService.ListByOwner(c.Context(), auth.AccountID, ownerFilter)
		if err == nil {
			triggerIDs := make([]uuid.UUID, len(triggers))
			for i, trigger := range triggers {
				triggerIDs[i] = trigger.ID
			}
			quotas, _ = h.triggerService.GetQuotasBatch(c.Context(), triggerIDs)
		}
	case c.Query("tags") != "":
		tags := strings.Split(c.Query("tags"), ",")
		// Trim whitespace from each tag
		for i := range tags {
			tags[i] = strings.TrimSpace(tags[i])
		}
		triggers, err = h.triggerService.ListWithTags(c.Context(), auth.AccountID, tags)
		if err == nil {
			// Batch fetch quotas for filtered triggers
			triggerIDs := make([]uuid.UUID, len(triggers))
			for i, trigger := range triggers {
				triggerIDs[i] = trigger.ID
			}
			quotas, _ = h.triggerService.GetQuotasBatch(c.Context(), triggerIDs)
		}
	default:
		// Use optimized single-query method for unfiltered list
		triggers, quotas, err = h.triggerService.ListWithQuotas(c.Context(), auth.AccountID)
	}

	if err != nil {
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "not a member of this tenant",
			})
		}
		slog.Error("list triggers failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to list triggers",
		})
	}

	// Fetch event counts for all triggers in a single query
	triggerIDs := make([]uuid.UUID, len(triggers))
	for i, trigger := range triggers {
		triggerIDs[i] = trigger.ID
	}
	eventCounts, _ := h.eventRepo.CountByTriggerIDs(c.Context(), triggerIDs)

	response := make([]*dto.TriggerResponse, len(triggers))
	for i, trigger := range triggers {
		var totalEvents *int64
		if count, ok := eventCounts[trigger.ID]; ok {
			totalEvents = &count
		}
		response[i] = dto.NewTriggerResponse(trigger, quotas[trigger.ID], totalEvents)
	}

	return c.JSON(response)
}

// listAll answers GET /api/v1/triggers?owner=all. The body stays an array like
// the other owner values; truncation is the X-Truncated response header.
func (h *TriggerHandler) listAll(c *fiber.Ctx, auth *domain.AuthContext) error {
	var tags []string
	if q := c.Query("tags"); q != "" {
		tags = strings.Split(q, ",")
		for i := range tags {
			tags[i] = strings.TrimSpace(tags[i])
		}
	}

	result, err := h.triggerService.ListAll(c.Context(), service.NewAuthSubjectFromContext(auth), tags)
	if err != nil {
		slog.Error("list all triggers failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to list triggers",
		})
	}

	triggerIDs := make([]uuid.UUID, len(result.Triggers))
	for i, trigger := range result.Triggers {
		triggerIDs[i] = trigger.ID
	}
	eventCounts, _ := h.eventRepo.CountByTriggerIDs(c.Context(), triggerIDs)

	response := make([]*dto.TriggerResponse, len(result.Triggers))
	for i, trigger := range result.Triggers {
		var totalEvents *int64
		if count, ok := eventCounts[trigger.ID]; ok {
			totalEvents = &count
		}
		response[i] = dto.NewTriggerResponse(trigger, result.Quotas[trigger.ID], totalEvents)
		if trigger.OwnerType == domain.OwnerTypeTenant {
			response[i].OwnerName = result.TenantNames[trigger.OwnerID]
		}
	}

	if result.Truncated {
		c.Set("X-Truncated", "true")
	}
	return c.JSON(response)
}

// Create handles POST /api/v1/triggers
// @Summary      Créer un trigger
// @Description  Crée un nouveau trigger. L'owner optionnel ("personal" ou "tenant:<id>") rattache le trigger à un tenant, ce qui exige la scope tenant:write:<id>. La visibilité (private par défaut, ou public) est un champ explicite, le tag public n'a aucun sens particulier ; allow_public_events exige un trigger public. Nécessite trigger:manage:* pour les clés API.
// @Tags         Triggers
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        request  body      dto.CreateTriggerRequest  true  "Détails du trigger"
// @Success      201      {object}  dto.TriggerResponse       "Trigger créé"
// @Failure      400      {object}  dto.ErrorResponse         "Requête invalide"
// @Failure      401      {object}  dto.ErrorResponse         "Non autorisé"
// @Failure      403      {object}  dto.ErrorResponse         "Limite atteinte, non membre du tenant ou permissions insuffisantes"
// @Failure      409      {object}  dto.ErrorResponse         "Nom ou slug de trigger déjà existant"
// @Failure      500      {object}  dto.ErrorResponse         "Erreur interne"
// @Router       /triggers [post]
func (h *TriggerHandler) Create(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	var req dto.CreateTriggerRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid request body",
		})
	}

	if req.Name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "name is required",
		})
	}

	// Initialize tags to empty slice if nil
	tags := req.Tags
	if tags == nil {
		tags = []string{}
	}

	ownerFilter, err := service.ParseOwnerFilter(req.Owner, auth.AccountID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid owner (expected 'personal' or 'tenant:<id>')",
		})
	}

	// Tenant-owned creation requires the credential's tenant:write:<id> scope in
	// addition to the service-level membership check. JWTs have full access.
	if ownerFilter != nil && ownerFilter.OwnerType == domain.OwnerTypeTenant {
		requiredScope := domain.ScopeTenantWrite(ownerFilter.OwnerID.String())
		if !auth.HasScope(requiredScope) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: fmt.Sprintf("insufficient permissions (required scope: %s)", requiredScope),
			})
		}
	}

	// Convert PublicQuota DTO to service params
	var quotaParams *service.PublicQuotaParams
	if req.PublicQuota != nil {
		quotaParams = &service.PublicQuotaParams{
			HourlyLimit: req.PublicQuota.HourlyLimit,
			DailyLimit:  req.PublicQuota.DailyLimit,
		}
	}

	// Determine if public events should be enabled
	allowPublicEvents := false
	if req.AllowPublicEvents != nil {
		allowPublicEvents = *req.AllowPublicEvents
	}

	trigger, err := h.triggerService.Create(c.Context(), auth.AccountID, ownerFilter, req.Name, req.Slug, tags, req.Color, req.Description, req.Visibility, allowPublicEvents, quotaParams, req.EventMode, req.MaxBatchSize, req.GroupID)
	if err != nil {
		if errors.Is(err, service.ErrTenantForbidden) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "forbidden",
				Message: "not a member of this tenant",
			})
		}
		if errors.Is(err, service.ErrTriggerLimitReached) {
			return c.Status(fiber.StatusForbidden).JSON(dto.ErrorResponse{
				Error:   "limit_reached",
				Message: "trigger limit reached for your plan",
			})
		}
		if errors.Is(err, service.ErrTriggerNameExists) {
			return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
				Error:   "name_exists",
				Message: "a trigger with this name already exists",
			})
		}
		if errors.Is(err, service.ErrSlugExists) {
			return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
				Error:   "slug_exists",
				Message: "a trigger with this slug already exists",
			})
		}
		if errors.Is(err, service.ErrInvalidSlug) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid slug format (3-50 characters, lowercase alphanumeric and hyphens)",
			})
		}
		if errors.Is(err, service.ErrInvalidEventMode) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "event_mode must be one of: click, batch, both",
			})
		}
		if errors.Is(err, service.ErrPublicEventsRequiresPublic) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "cannot enable public events on a private trigger",
			})
		}
		if errors.Is(err, service.ErrInvalidVisibility) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "visibility must be one of: private, public",
			})
		}
		if errors.Is(err, service.ErrMaxBatchSizeInvalid) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "max_batch_size must be positive and <= 100",
			})
		}
		if errors.Is(err, service.ErrGroupNotFound) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "group not found",
			})
		}
		if errors.Is(err, service.ErrGroupOwnerMismatch) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "trigger and group must have the same owner",
			})
		}
		slog.Error("create trigger failed", "error", err, "account_id", auth.AccountID)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "create_failed",
			Message: "failed to create trigger",
		})
	}

	// The account's streams were subscribed before this trigger existed: push
	// it to them so they start delivering without a reconnect.
	h.subscribeStreams(auth.AccountID, trigger.ID, trigger.OwnerType, trigger.OwnerID)

	// Fetch quota for response
	quota, _ := h.triggerService.GetQuota(c.Context(), trigger.ID)

	// New trigger has 0 events
	var totalEvents int64 = 0

	return c.Status(fiber.StatusCreated).JSON(dto.NewTriggerResponse(trigger, quota, &totalEvents))
}

// Get handles GET /api/v1/triggers/:id
// @Summary      Obtenir un trigger
// @Description  Retourne les détails d'un trigger spécifique
// @Tags         Triggers
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id   path      string               true  "ID du trigger (UUID)"
// @Success      200  {object}  dto.TriggerResponse  "Détails du trigger"
// @Failure      400  {object}  dto.ErrorResponse    "ID invalide"
// @Failure      401  {object}  dto.ErrorResponse    "Non autorisé"
// @Failure      404  {object}  dto.ErrorResponse    "Trigger non trouvé"
// @Failure      500  {object}  dto.ErrorResponse    "Erreur interne"
// @Router       /triggers/{id} [get]
func (h *TriggerHandler) Get(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	idStr := c.Params("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	trigger, err := h.triggerService.GetByIDForAccount(service.WithAuthSubject(c.Context(), auth), id, auth.AccountID)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) || errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		slog.Error("get trigger failed", "error", err, "trigger_id", id)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to get trigger",
		})
	}

	// Fetch quota for response
	quota, _ := h.triggerService.GetQuota(c.Context(), trigger.ID)

	// Fetch total event count
	totalEvents, _ := h.eventRepo.CountByTriggerID(c.Context(), trigger.ID)

	return c.JSON(dto.NewTriggerResponse(trigger, quota, &totalEvents))
}

// Update handles PATCH /api/v1/triggers/:id
// @Summary      Modifier un trigger
// @Description  Met à jour un trigger. Si version (updated_at lu précédemment) est fourni et périmée, répond 409 stale_update sans rien écrire. Passer en private coupe les flux SSE publics et remet allow_public_events à false. Nécessite le scope trigger:manage:*
// @Tags         Triggers
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id       path      string                    true  "ID du trigger (UUID)"
// @Param        request  body      dto.UpdateTriggerRequest  true  "Nouvelles données"
// @Success      200      {object}  dto.TriggerResponse       "Trigger mis à jour"
// @Failure      400      {object}  dto.ErrorResponse         "Requête invalide"
// @Failure      401      {object}  dto.ErrorResponse         "Non autorisé"
// @Failure      403      {object}  dto.ErrorResponse         "Permissions insuffisantes"
// @Failure      404      {object}  dto.ErrorResponse         "Trigger non trouvé"
// @Failure      409      {object}  dto.ErrorResponse         "Nom ou slug déjà existant, ou version périmée (code stale_update)"
// @Failure      500      {object}  dto.ErrorResponse         "Erreur interne"
// @Router       /triggers/{id} [patch]
func (h *TriggerHandler) Update(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	idStr := c.Params("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	var req dto.UpdateTriggerRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid request body",
		})
	}

	// At least one field must be provided for update
	if req.Name == nil && req.Slug == nil && req.Tags == nil && req.Color == nil && req.Description == nil && req.Visibility == nil && req.AllowPublicEvents == nil && req.PublicQuota == nil && req.EventMode == nil && req.MaxBatchSize == nil && req.GroupID == nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "at least one field (name, slug, tags, color, description, visibility, allow_public_events, public_quota, event_mode, max_batch_size or group_id) is required",
		})
	}

	// Validate name if provided
	if req.Name != nil && *req.Name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "name cannot be empty",
		})
	}

	// Convert PublicQuota DTO to service params
	var quotaParams *service.PublicQuotaParams
	if req.PublicQuota != nil {
		quotaParams = &service.PublicQuotaParams{
			HourlyLimit: req.PublicQuota.HourlyLimit,
			DailyLimit:  req.PublicQuota.DailyLimit,
		}
	}

	// Convert group_id from **string to **uuid.UUID.
	// A JSON null collapses to a nil outer pointer in encoding/json, so an
	// explicit null is indistinguishable from an absent field: the wire format
	// for "clear the group" is an empty string.
	var groupID **uuid.UUID
	if req.GroupID != nil {
		if *req.GroupID == nil || **req.GroupID == "" {
			// Explicit null or empty string → ungroup
			groupID = new(*uuid.UUID)
		} else {
			// Parse UUID string
			parsed, err := uuid.Parse(**req.GroupID)
			if err != nil {
				return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
					Error:   "invalid_request",
					Message: "invalid group_id format",
				})
			}
			groupID = new(*uuid.UUID)
			*groupID = &parsed
		}
	}

	trigger, err := h.triggerService.UpdateIfUnmodified(service.WithAuthSubject(c.Context(), auth), auth.AccountID, id, req.Version, req.Name, req.Slug, req.Tags, req.Color, req.Description, req.Visibility, req.AllowPublicEvents, quotaParams, req.EventMode, req.MaxBatchSize, groupID)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) || errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		if errors.Is(err, service.ErrTriggerNameExists) {
			return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
				Error:   "name_exists",
				Message: "a trigger with this name already exists",
			})
		}
		if errors.Is(err, service.ErrTriggerStale) {
			return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
				Error:   "stale_update",
				Message: "trigger was modified since it was read, reload and retry",
			})
		}
		if errors.Is(err, service.ErrSlugExists) {
			return c.Status(fiber.StatusConflict).JSON(dto.ErrorResponse{
				Error:   "slug_exists",
				Message: "a trigger with this slug already exists",
			})
		}
		if errors.Is(err, service.ErrInvalidSlug) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "invalid slug format (3-50 characters, lowercase alphanumeric and hyphens)",
			})
		}
		if errors.Is(err, service.ErrPublicEventsRequiresPublic) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "cannot enable public events on a private trigger",
			})
		}
		if errors.Is(err, service.ErrInvalidEventMode) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "event_mode must be one of: click, batch, both",
			})
		}
		if errors.Is(err, service.ErrInvalidVisibility) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "visibility must be one of: private, public",
			})
		}
		if errors.Is(err, service.ErrMaxBatchSizeInvalid) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "max_batch_size must be positive and <= 100",
			})
		}
		if errors.Is(err, service.ErrGroupNotFound) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "group not found",
			})
		}
		if errors.Is(err, service.ErrGroupOwnerMismatch) {
			return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
				Error:   "invalid_request",
				Message: "trigger and group must have the same owner",
			})
		}
		slog.Error("update trigger failed", "error", err, "trigger_id", id)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "update_failed",
			Message: "failed to update trigger",
		})
	}

	// Fetch quota for response
	quota, _ := h.triggerService.GetQuota(c.Context(), trigger.ID)

	// Fetch total event count
	totalEvents, _ := h.eventRepo.CountByTriggerID(c.Context(), trigger.ID)

	return c.JSON(dto.NewTriggerResponse(trigger, quota, &totalEvents))
}

// Delete handles DELETE /api/v1/triggers/:id
// @Summary      Supprimer un trigger
// @Description  Supprime définitivement un trigger et tous ses événements. Nécessite trigger:manage:*
// @Tags         Triggers
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Security     ApiKeyAuth
// @Param        id   path      string               true  "ID du trigger (UUID)"
// @Success      204  "No Content"
// @Failure      400  {object}  dto.ErrorResponse    "ID invalide"
// @Failure      401  {object}  dto.ErrorResponse    "Non autorisé"
// @Failure      403  {object}  dto.ErrorResponse    "Permissions insuffisantes"
// @Failure      404  {object}  dto.ErrorResponse    "Trigger non trouvé"
// @Failure      500  {object}  dto.ErrorResponse    "Erreur interne"
// @Router       /triggers/{id} [delete]
func (h *TriggerHandler) Delete(c *fiber.Ctx) error {
	auth := middleware.GetAuthContext(c)
	if auth == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(dto.ErrorResponse{
			Error: "unauthorized",
		})
	}

	idStr := c.Params("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	err = h.triggerService.Delete(service.WithAuthSubject(c.Context(), auth), auth.AccountID, id)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) || errors.Is(err, service.ErrTriggerForbidden) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found",
			})
		}
		slog.Error("delete trigger failed", "error", err, "trigger_id", id)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "delete_failed",
			Message: "failed to delete trigger",
		})
	}

	// The account's streams still list the deleted trigger: drop it.
	h.unsubscribeStreams(auth.AccountID, id)

	return c.SendStatus(fiber.StatusNoContent)
}

// ListPublic handles GET /api/v1/public/triggers
// @Summary      Lister les triggers publics
// @Description  Retourne tous les triggers publics avec pagination et filtrage
// @Tags         Public
// @Accept       json
// @Produce      json
// @Param        limit                query     int                             false  "Nombre de résultats par page (défaut: 20)"
// @Param        offset               query     int                             false  "Offset pour la pagination (défaut: 0)"
// @Param        tags                 query     string                          false  "Filtrer par tags (comma-separated)"
// @Param        allow_public_events  query     bool                            false  "Filtrer par ceux acceptant events publics"
// @Param        search               query     string                          false  "Recherche par nom"
// @Success      200     {object}  dto.PublicTriggerListResponse   "Liste des triggers publics"
// @Failure      500     {object}  dto.ErrorResponse               "Erreur interne"
// @Router       /public/triggers [get]
func (h *TriggerHandler) ListPublic(c *fiber.Ctx) error {
	limit := c.QueryInt("limit", 20)
	offset := c.QueryInt("offset", 0)

	// Clamp values
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	// Build filters
	filters := port.PublicTriggerFilters{
		Limit:  limit,
		Offset: offset,
	}

	// Tags filter (comma-separated)
	if tagsParam := c.Query("tags"); tagsParam != "" {
		tags := strings.Split(tagsParam, ",")
		for i := range tags {
			tags[i] = strings.TrimSpace(tags[i])
		}
		filters.Tags = tags
	}

	// AllowPublicEvents filter
	if apeParam := c.Query("allow_public_events"); apeParam != "" {
		ape := apeParam == "true" || apeParam == "1"
		filters.AllowPublicEvents = &ape
	}

	// Search filter
	if search := c.Query("search"); search != "" {
		filters.Search = search
	}

	triggers, total, err := h.triggerService.ListPublicFiltered(c.Context(), filters)
	if err != nil {
		slog.Error("list public triggers failed", "error", err)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to list public triggers",
		})
	}

	// Fetch event counts for all triggers in a single query
	triggerIDs := make([]uuid.UUID, len(triggers))
	for i, trigger := range triggers {
		triggerIDs[i] = trigger.ID
	}
	eventCounts, _ := h.eventRepo.CountByTriggerIDs(c.Context(), triggerIDs)

	response := make([]*dto.PublicTriggerResponse, len(triggers))
	for i, trigger := range triggers {
		var totalEvents *int64
		if count, ok := eventCounts[trigger.ID]; ok {
			totalEvents = &count
		}
		response[i] = dto.NewPublicTriggerResponse(trigger, totalEvents)
	}

	return c.JSON(dto.PublicTriggerListResponse{
		Triggers: response,
		Total:    total,
		Limit:    limit,
		Offset:   offset,
	})
}

// GetPublic handles GET /api/v1/public/triggers/:id
// @Summary      Obtenir un trigger public
// @Description  Retourne les détails d'un trigger public
// @Tags         Public
// @Accept       json
// @Produce      json
// @Param        id   path      string                    true  "ID du trigger (UUID)"
// @Success      200  {object}  dto.PublicTriggerResponse "Détails du trigger public"
// @Failure      400  {object}  dto.ErrorResponse         "ID invalide"
// @Failure      404  {object}  dto.ErrorResponse         "Trigger non trouvé ou non public"
// @Router       /public/triggers/{id} [get]
func (h *TriggerHandler) GetPublic(c *fiber.Ctx) error {
	idStr := c.Params("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "invalid trigger ID",
		})
	}

	trigger, err := h.triggerService.GetPublicByID(c.Context(), id)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found or not public",
			})
		}
		slog.Error("get public trigger failed", "error", err, "trigger_id", id)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to get trigger",
		})
	}

	// Fetch total event count
	totalEvents, _ := h.eventRepo.CountByTriggerID(c.Context(), trigger.ID)

	return c.JSON(dto.NewPublicTriggerResponse(trigger, &totalEvents))
}

// GetPublicBySlug handles GET /api/v1/public/trigger/:slug
// @Summary      Get public trigger by slug
// @Description  Returns details of a public trigger by its slug
// @Tags         Public
// @Accept       json
// @Produce      json
// @Param        slug  path      string                       true  "Trigger slug"
// @Success      200   {object}  dto.PublicTriggerResponse    "Trigger details"
// @Failure      400   {object}  dto.ErrorResponse            "Invalid slug"
// @Failure      404   {object}  dto.ErrorResponse            "Trigger not found"
// @Failure      500   {object}  dto.ErrorResponse            "Internal error"
// @Router       /public/trigger/{slug} [get]
func (h *TriggerHandler) GetPublicBySlug(c *fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return c.Status(fiber.StatusBadRequest).JSON(dto.ErrorResponse{
			Error:   "invalid_request",
			Message: "slug is required",
		})
	}

	trigger, err := h.triggerService.GetPublicBySlug(c.Context(), slug)
	if err != nil {
		if errors.Is(err, service.ErrTriggerNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(dto.ErrorResponse{
				Error:   "not_found",
				Message: "trigger not found or not public",
			})
		}
		slog.Error("get public trigger by slug failed", "error", err, "slug", slug)
		return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{
			Error:   "fetch_failed",
			Message: "failed to get trigger",
		})
	}

	// Fetch total event count
	totalEvents, _ := h.eventRepo.CountByTriggerID(c.Context(), trigger.ID)

	return c.JSON(dto.NewPublicTriggerResponse(trigger, &totalEvents))
}
