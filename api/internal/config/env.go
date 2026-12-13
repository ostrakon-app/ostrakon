package config

import (
	"log/slog"
	"os"
	"regexp"
	"sort"
	"strings"
)

// EnvPrefix is the prefix of the environment variables the API reads.
const EnvPrefix = "OSTRAKON_"

// LookupEnv returns the value of OSTRAKON_<name> and whether it is set. A set but
// empty variable returns "" and true (a compose "${VAR:-}" passes one).
func LookupEnv(name string) (string, bool) {
	return os.LookupEnv(EnvPrefix + name)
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

// oidcProviderEnv matches the per-provider OIDC variables read by LoadOIDCProviders.
var oidcProviderEnv = regexp.MustCompile(`^AUTH_OIDC_[A-Z0-9]{1,32}_(NAME|ISSUER|CLIENT_ID|CLIENT_SECRET|ALLOW_SIGNUP)$`)

// isKnownEnv reports whether the suffix is a config key or an allowlisted
// non-config variable.
func isKnownEnv(suffix string) bool {
	if _, ok := nonConfigEnv[suffix]; ok {
		return true
	}
	// Per-provider OIDC settings (AUTH_OIDC_<ID>_*) depend on the ids listed in
	// auth.oidc.providers, so they are read by LoadOIDCProviders, not by Keys.
	if oidcProviderEnv.MatchString(suffix) {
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

// warnEnv logs one warning per OSTRAKON_* variable present in the environment
// that is neither a config key nor allowlisted (a typo would otherwise be
// silent). Values are never logged.
func warnEnv() {
	for _, name := range prefixedEnv(EnvPrefix) {
		if !isKnownEnv(strings.TrimPrefix(name, EnvPrefix)) {
			slog.Warn("unknown environment variable ignored, check the name", "var", name)
		}
	}
}

// envOverrides returns the value of each key set in the environment, by koanf
// path. An empty value counts as unset (a compose "${VAR:-}" passes one), except
// for server.proxy_header: set to empty, it disables the header.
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
