package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

// CreatePaneRequest represents the create pane request body
type CreatePaneRequest struct {
	ScopeType string            `json:"scope_type" example:"trigger"`
	ScopeID   uuid.UUID         `json:"scope_id" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6" format:"uuid"`
	Name      string            `json:"name" example:"Hourly activity"`
	Config    domain.PaneConfig `json:"config"`
}

// UpdatePaneRequest represents the update pane request body
type UpdatePaneRequest struct {
	Name   *string            `json:"name,omitempty" example:"Hourly activity"`
	Config *domain.PaneConfig `json:"config,omitempty"`
	Width  *string            `json:"width,omitempty" enums:"half,full" example:"full"`
	// Public shows the pane to anonymous visitors of its trigger: its name and its whole config,
	// filter values included, are published. Only a pane of a trigger the account can manage, with
	// no server-generated ("_") key in its config (axes, measure and filter, map panes included).
	Public *bool `json:"public,omitempty" example:"true"`
}

// ReorderPanesRequest represents the reorder request body: the pane ids of the
// scope in their new display order.
type ReorderPanesRequest struct {
	PaneIDs []uuid.UUID `json:"pane_ids" format:"uuid"`
}

// PaneResponse represents a pane response
type PaneResponse struct {
	ID        uuid.UUID         `json:"id" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6" format:"uuid"`
	AccountID uuid.UUID         `json:"account_id" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6" format:"uuid"`
	ScopeType string            `json:"scope_type" example:"trigger"`
	ScopeID   uuid.UUID         `json:"scope_id" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6" format:"uuid"`
	Name      string            `json:"name" example:"Hourly activity"`
	Config    domain.PaneConfig `json:"config"`
	Position  int               `json:"position" example:"0"`
	Width     string            `json:"width" enums:"half,full" example:"half"`
	Public    bool              `json:"public" example:"false"`
	CreatedAt time.Time         `json:"created_at" format:"date-time"`
	UpdatedAt time.Time         `json:"updated_at" format:"date-time"`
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
		Position:  pane.Position,
		Width:     string(pane.Width),
		Public:    pane.Public,
		CreatedAt: pane.CreatedAt,
		UpdatedAt: pane.UpdatedAt,
	}
}

// PublicPaneResponse is a pane shown to anonymous visitors: no owner, no scope.
type PublicPaneResponse struct {
	ID       uuid.UUID         `json:"id" example:"3fa85f64-5717-4562-b3fc-2c963f66afa6" format:"uuid"`
	Name     string            `json:"name" example:"Hourly activity"`
	Config   domain.PaneConfig `json:"config"`
	Position int               `json:"position" example:"0"`
	Width    string            `json:"width" enums:"half,full" example:"half"`
}

// NewPublicPaneResponse creates a public pane response from domain
func NewPublicPaneResponse(pane *domain.Pane) *PublicPaneResponse {
	return &PublicPaneResponse{
		ID:       pane.ID,
		Name:     pane.Name,
		Config:   pane.Config,
		Position: pane.Position,
		Width:    string(pane.Width),
	}
}
