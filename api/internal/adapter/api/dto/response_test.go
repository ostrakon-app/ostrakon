package dto_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/api/dto"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
)

func TestNewTriggerResponse_ExposesOwnershipAndVisibility(t *testing.T) {
	accountID := uuid.New()
	tenantID := uuid.New()

	tests := []struct {
		name           string
		trigger        *domain.Trigger
		wantOwnerType  string
		wantOwnerID    uuid.UUID
		wantVisibility string
	}{
		{
			name:           "account-owned private trigger",
			trigger:        factory.ValidTrigger(accountID),
			wantOwnerType:  "account",
			wantOwnerID:    accountID,
			wantVisibility: "private",
		},
		{
			name:           "tenant-owned private trigger",
			trigger:        factory.TenantTrigger(tenantID, accountID),
			wantOwnerType:  "tenant",
			wantOwnerID:    tenantID,
			wantVisibility: "private",
		},
		{
			name:           "account-owned public trigger",
			trigger:        factory.PublicTrigger(accountID),
			wantOwnerType:  "account",
			wantOwnerID:    accountID,
			wantVisibility: "public",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := dto.NewTriggerResponse(tt.trigger, nil, nil)

			require.NotNil(t, resp)
			assert.Equal(t, tt.wantOwnerType, resp.OwnerType)
			require.NotNil(t, resp.OwnerID)
			assert.Equal(t, tt.wantOwnerID, *resp.OwnerID)
			assert.Equal(t, tt.wantVisibility, resp.Visibility)
		})
	}
}

func TestNewTriggerResponse_SerializesOwnershipFields(t *testing.T) {
	accountID := uuid.New()
	trigger := factory.ValidTrigger(accountID)

	payload, err := json.Marshal(dto.NewTriggerResponse(trigger, nil, nil))
	require.NoError(t, err)

	var raw map[string]any
	require.NoError(t, json.Unmarshal(payload, &raw))

	assert.Equal(t, "account", raw["owner_type"])
	assert.Equal(t, accountID.String(), raw["owner_id"])
	assert.Equal(t, "private", raw["visibility"])
}
