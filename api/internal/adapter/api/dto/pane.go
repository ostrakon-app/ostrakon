package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/hoka/becounted/internal/core/domain"
)

// CreatePaneRequest represents the create pane request body
type CreatePaneRequest struct {
	ScopeType string            `json:"scope_type" example:"trigger"`
	ScopeID   uuid.UUID         `json:"scope_id" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	Name      string            `json:"name" example:"Hourly activity"`
	Config    domain.PaneConfig `json:"config"`
	Pinned    bool              `json:"pinned" example:"false"`
}

// UpdatePaneRequest represents the update pane request body
type UpdatePaneRequest struct {
	Name   *string            `json:"name,omitempty" example:"Hourly activity"`
	Config *domain.PaneConfig `json:"config,omitempty"`
	Pinned *bool              `json:"pinned,omitempty" example:"true"`
	Width  *string            `json:"width,omitempty" enums:"half,full" example:"full"`
}

// ReorderPanesRequest represents the reorder request body: the pane ids of the
// scope in their new display order.
type ReorderPanesRequest struct {
	PaneIDs []uuid.UUID `json:"pane_ids"`
}

// PinPaneRequest represents the pin request body. When pinned is omitted the
// current state is toggled.
type PinPaneRequest struct {
	Pinned *bool `json:"pinned,omitempty" example:"true"`
}

// PaneResponse represents a pane response
type PaneResponse struct {
	ID        uuid.UUID         `json:"id" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	AccountID uuid.UUID         `json:"account_id" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	ScopeType string            `json:"scope_type" example:"trigger"`
	ScopeID   uuid.UUID         `json:"scope_id" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6"`
	Name      string            `json:"name" example:"Hourly activity"`
	Config    domain.PaneConfig `json:"config"`
	Pinned    bool              `json:"pinned" example:"false"`
	Position  int               `json:"position" example:"0"`
	Width     string            `json:"width" enums:"half,full" example:"half"`
	CreatedAt time.Time         `json:"created_at"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// NewPaneResponse creates a pane response from domain
func NewPaneResponse(pane *domain.Pane) *PaneResponse {
	return &PaneResponse{
		ID:        pane.ID,
		AccountID: pane.AccountID,
		ScopeType: string(pane.ScopeType),
		ScopeID:   pane.ScopeID,
		Name:      pane.Name,
		Config:    pane.Config,
		Pinned:    pane.Pinned,
		Position:  pane.Position,
		Width:     string(pane.Width),
		CreatedAt: pane.CreatedAt,
		UpdatedAt: pane.UpdatedAt,
	}
}
