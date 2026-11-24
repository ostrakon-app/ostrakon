package dto

import (
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// CreateGroupRequest represents the create group request body
type CreateGroupRequest struct {
	Name  string `json:"name" example:"Claude Code"`
	Color string `json:"color" example:"#a855f7"`
	Icon  string `json:"icon" example:"bot"`
	Owner string `json:"owner,omitempty" example:"personal" enums:"personal,tenant:<id>"`
}

// UpdateGroupRequest represents the update group request body
type UpdateGroupRequest struct {
	Name  *string `json:"name,omitempty"`
	Color *string `json:"color,omitempty"`
	Icon  *string `json:"icon,omitempty"`
}

// GroupResponse represents a group response
type GroupResponse struct {
	ID           uuid.UUID `json:"id" format:"uuid"`
	Name         string    `json:"name"`
	Color        string    `json:"color"`
	Icon         string    `json:"icon"`
	OwnerType    string    `json:"owner_type"`
	OwnerID      uuid.UUID `json:"owner_id" format:"uuid"`
	OwnerName    string    `json:"owner_name,omitempty" example:"Acme"` // organization name, only set by owner=all
	TriggerCount int       `json:"trigger_count"`
	TotalEvents  int64     `json:"total_events"`
	CreatedAt    time.Time `json:"created_at" format:"date-time"`
	UpdatedAt    time.Time `json:"updated_at" format:"date-time"`
}

// NewGroupResponse creates a group response from domain
func NewGroupResponse(group *domain.Group, triggerCount int, totalEvents int64) *GroupResponse {
	return &GroupResponse{
		ID:           group.ID,
		Name:         group.Name,
		Color:        group.Color,
		Icon:         group.Icon,
		OwnerType:    string(group.OwnerType),
		OwnerID:      group.OwnerID,
		TriggerCount: triggerCount,
		TotalEvents:  totalEvents,
		CreatedAt:    group.CreatedAt,
		UpdatedAt:    group.UpdatedAt,
	}
}

// GroupStatsResponse represents aggregated stats for a group
type GroupStatsResponse struct {
	GroupID uuid.UUID          `json:"group_id" format:"uuid"`
	From    string             `json:"from"`
	To      string             `json:"to"`
	Total   int64              `json:"total"`
	Buckets []port.StatsBucket `json:"buckets"`
}

// NewGroupStatsResponse creates a group stats response from port result
func NewGroupStatsResponse(groupID uuid.UUID, result *port.GroupStatsResult) *GroupStatsResponse {
	return &GroupStatsResponse{
		GroupID: groupID,
		From:    result.From,
		To:      result.To,
		Total:   result.Total,
		Buckets: result.Buckets,
	}
}

// GroupGeoStatsResponse represents event counts grouped by country and by city for a group
type GroupGeoStatsResponse struct {
	GroupID   uuid.UUID         `json:"group_id" example:"550e8400-e29b-41d4-a716-446655440000" format:"uuid"`
	Countries map[string]int64  `json:"countries" example:"FR:120,US:45"`
	Cities    []GeoCityResponse `json:"cities"`
}

// NewGroupGeoStatsResponse creates a group geo stats response from the repository result
func NewGroupGeoStatsResponse(groupID uuid.UUID, result *port.GeoStatsResult) *GroupGeoStatsResponse {
	geo := NewGeoStatsResponse(groupID, result)
	return &GroupGeoStatsResponse{
		GroupID:   groupID,
		Countries: geo.Countries,
		Cities:    geo.Cities,
	}
}
