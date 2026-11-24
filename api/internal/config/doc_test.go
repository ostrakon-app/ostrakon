package config_test

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
)

var updateDoc = flag.Bool("update", false, "rewrite the config key table in docs/configuration.md")

const (
	docPath    = "../../../docs/configuration.md"
	tableStart = "<!-- config-keys:start -->"
	tableEnd   = "<!-- config-keys:end -->"
)

func renderKeyTable() string {
	var b strings.Builder
	b.WriteString("| Key | Env var | Legacy env var | Type | Default |\n")
	b.WriteString("|-----|---------|----------------|------|---------|\n")
	for _, k := range config.Keys() {
		def := "(empty)"
		if k.Default != "" {
			def = "`" + k.Default + "`"
		}
		fmt.Fprintf(&b, "| `%s` | `%s%s` | `%s%s` | %s | %s |\n",
			k.Path, config.EnvPrefix, k.Name, config.LegacyEnvPrefix, k.Name, k.Type, def)
	}
	return b.String()
}

// TestConfigurationDocKeyTable fails when the key table of docs/configuration.md
// differs from the config struct. Regenerate it with:
//
//	cd api && go test ./internal/config -run TestConfigurationDocKeyTable -update
func TestConfigurationDocKeyTable(t *testing.T) {
	raw, err := os.ReadFile(docPath)
	require.NoError(t, err)
	doc := string(raw)
	i := strings.Index(doc, tableStart)
	j := strings.Index(doc, tableEnd)
	require.True(t, i >= 0 && j > i, "docs/configuration.md must contain %s and %s", tableStart, tableEnd)

	want := tableStart + "\n" + renderKeyTable() + tableEnd
	if *updateDoc {
		doc = doc[:i] + want + doc[j+len(tableEnd):]
		require.NoError(t, os.WriteFile(docPath, []byte(doc), 0o644))
		return
	}
	require.Equal(t, want, doc[i:j+len(tableEnd)],
		"config key table is stale, run: cd api && go test ./internal/config -run TestConfigurationDocKeyTable -update")
}
