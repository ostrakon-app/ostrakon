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

// LookupEnv returns the value of OSTRAKON_<name>, or of BECOUNTED_<name> when the
// OSTRAKON_ one is unset or empty (a compose "${VAR:-}" passes an empty one next
// to a real legacy value). The first non-empty value wins; when both are empty
// or only one is set, it returns "" and true if either variable is set.
func LookupEnv(name string) (string, bool) {
	v, ok := os.LookupEnv(EnvPrefix + name)
	if ok && v != "" {
		return v, true
	}
	lv, lok := os.LookupEnv(LegacyEnvPrefix + name)
	if lok && lv != "" {
		return lv, true
	}
	return "", ok || lok
}

// prefixedEnv returns the sorted names of the environment variables that carry prefix.
func prefixedEnv(prefix string) []string {
	var names []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// isKnownEnv reports whether the suffix is a config key or an allowlisted
// non-config variable.
func isKnownEnv(suffix string) bool {
	if _, ok := nonConfigEnv[suffix]; ok {
		return true
	}
	return isConfigEnv(suffix)
}

func isConfigEnv(suffix string) bool {
	for _, k := range Keys() {
		if k.Name == suffix {
			return true
		}
	}
	return false
}

// warnEnv logs one warning per OSTRAKON_* or BECOUNTED_* variable present in the
// environment: a deprecation notice for a legacy one, an unknown-variable notice
// for one that is neither a config key nor allowlisted (a typo would otherwise
// be silent). Values are never logged.
func warnEnv() {
	for _, name := range prefixedEnv(EnvPrefix) {
		if !isKnownEnv(strings.TrimPrefix(name, EnvPrefix)) {
			slog.Warn("unknown environment variable ignored, check the name", "var", name)
		}
	}
	for _, name := range prefixedEnv(LegacyEnvPrefix) {
		suffix := strings.TrimPrefix(name, LegacyEnvPrefix)
		if !isKnownEnv(suffix) {
			slog.Warn("unknown environment variable ignored, check the name", "var", name)
			continue
		}
		if !nonConfigEnv[suffix] && !isConfigEnv(suffix) {
			continue // a web build variable, not ours to rename
		}
		repl := EnvPrefix + suffix
		if v, ok := os.LookupEnv(repl); ok && v != "" {
			slog.Warn("deprecated environment variable ignored, "+repl+" takes precedence", "var", name)
			continue
		}
		slog.Warn("deprecated environment variable, rename it", "var", name, "replacement", repl)
	}
}

// envOverrides returns the value of each key set in the environment, by koanf
// path. The first non-empty of OSTRAKON_ then BECOUNTED_ wins. An empty value
// counts as unset (a compose "${VAR:-}" passes one), except for
// server.proxy_header: when neither prefix has a non-empty value and one is set
// (empty), the header is disabled.
func envOverrides() map[string]any {
	out := map[string]any{}
	for _, k := range Keys() {
		v, ok := LookupEnv(k.Name)
		if !ok || (v == "" && k.Path != "server.proxy_header") {
			continue
		}
		if k.Type == "string list" {
			// koanf does not split a string into a list on its own.
			out[k.Path] = strings.Split(v, ",")
			continue
		}
		out[k.Path] = v
	}
	return out
}

// Getenv is LookupEnv without the presence flag.
func Getenv(name string) string {
	v, _ := LookupEnv(name)
	return v
}
