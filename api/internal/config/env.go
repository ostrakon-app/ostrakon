package config

import (
	"log/slog"
	"os"
	"sort"
	"strings"
)

const (
	// EnvPrefix is the prefix of the environment variables the API reads.
	EnvPrefix = "OSTRAKON_"
	// LegacyEnvPrefix is the pre-rename prefix. It is still read as a fallback so
	// an existing deployment keeps running unchanged; EnvPrefix wins when both
	// are set for the same variable.
	LegacyEnvPrefix = "BECOUNTED_"
)

// LookupEnv returns the value of OSTRAKON_<name>, or BECOUNTED_<name> when the
// OSTRAKON_ one is not set. A variable that is set but empty counts as set.
func LookupEnv(name string) (string, bool) {
	if v, ok := os.LookupEnv(EnvPrefix + name); ok {
		return v, true
	}
	return os.LookupEnv(LegacyEnvPrefix + name)
}

// warnLegacyEnv logs one deprecation warning per BECOUNTED_* variable present in
// the environment. Values are never logged.
func warnLegacyEnv() {
	var names []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, LegacyEnvPrefix) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		repl := EnvPrefix + strings.TrimPrefix(name, LegacyEnvPrefix)
		if _, ok := os.LookupEnv(repl); ok {
			slog.Warn("deprecated environment variable ignored, "+repl+" takes precedence", "var", name)
			continue
		}
		slog.Warn("deprecated environment variable, rename it", "var", name, "replacement", repl)
	}
}

// Getenv is LookupEnv without the presence flag.
func Getenv(name string) string {
	v, _ := LookupEnv(name)
	return v
}
