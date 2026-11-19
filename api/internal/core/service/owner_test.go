package service

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

func TestParseOwnerFilter(t *testing.T) {
	caller := uuid.New()
	tenant := uuid.New()

	t.Run("absent returns nil filter", func(t *testing.T) {
		filter, err := ParseOwnerFilter("", caller)
		require.NoError(t, err)
		assert.Nil(t, filter)
	})

	t.Run("personal maps to the caller's account workspace", func(t *testing.T) {
		filter, err := ParseOwnerFilter("personal", caller)
		require.NoError(t, err)
		require.NotNil(t, filter)
		assert.Equal(t, domain.OwnerTypeAccount, filter.OwnerType)
		assert.Equal(t, caller, filter.OwnerID)
	})

	t.Run("tenant maps to the tenant workspace", func(t *testing.T) {
		filter, err := ParseOwnerFilter("tenant:"+tenant.String(), caller)
		require.NoError(t, err)
		require.NotNil(t, filter)
		assert.Equal(t, domain.OwnerTypeTenant, filter.OwnerType)
		assert.Equal(t, tenant, filter.OwnerID)
	})

	t.Run("unknown value is invalid", func(t *testing.T) {
		_, err := ParseOwnerFilter("team:123", caller)
		assert.ErrorIs(t, err, ErrInvalidOwnerFilter)
	})

	t.Run("malformed tenant id is invalid", func(t *testing.T) {
		_, err := ParseOwnerFilter("tenant:not-a-uuid", caller)
		assert.ErrorIs(t, err, ErrInvalidOwnerFilter)
	})
}
