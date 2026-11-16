package service

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseOwnerListFilter(t *testing.T) {
	caller := uuid.New()

	f, err := ParseOwnerListFilter(" all ", caller)
	require.NoError(t, err)
	assert.True(t, f.All)

	f, err = ParseOwnerListFilter("personal", caller)
	require.NoError(t, err)
	assert.False(t, f.All)
	assert.Equal(t, caller, f.OwnerID)

	f, err = ParseOwnerListFilter("", caller)
	require.NoError(t, err)
	assert.Nil(t, f)

	_, err = ParseOwnerListFilter("everything", caller)
	assert.ErrorIs(t, err, ErrInvalidOwnerFilter)

	// "all" stays invalid where a single workspace is required (create, SSE).
	_, err = ParseOwnerFilter("all", caller)
	assert.ErrorIs(t, err, ErrInvalidOwnerFilter)
}
