package domain

import (
	"time"

	"github.com/google/uuid"
)

type Group struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Color     string    `json:"color"`
	Icon      string    `json:"icon"`
	OwnerType OwnerType `json:"owner_type"`
	OwnerID   uuid.UUID `json:"owner_id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func NewGroup(accountID uuid.UUID, name, color, icon string) *Group {
	now := time.Now()
	return &Group{
		ID:        uuid.New(),
		Name:      name,
		Color:     color,
		Icon:      icon,
		OwnerType: OwnerTypeAccount,
		OwnerID:   accountID,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func NewTenantGroup(tenantID uuid.UUID, createdBy uuid.UUID, name, color, icon string) *Group {
	now := time.Now()
	return &Group{
		ID:        uuid.New(),
		Name:      name,
		Color:     color,
		Icon:      icon,
		OwnerType: OwnerTypeTenant,
		OwnerID:   tenantID,
		CreatedAt: now,
		UpdatedAt: now,
	}
}
