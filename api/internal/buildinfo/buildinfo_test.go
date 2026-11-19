package buildinfo_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/hokanosekai/becounted/api/internal/buildinfo"
)

func TestGet_Defaults(t *testing.T) {
	info := buildinfo.Get()
	assert.Equal(t, "dev", info.Version)
	assert.Equal(t, "unknown", info.Commit)
	assert.Equal(t, "unknown", info.BuildDate)
}
