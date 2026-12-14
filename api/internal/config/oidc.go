package config

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// OIDCConfig holds the static OIDC keys. The per-provider settings are read from
// OSTRAKON_AUTH_OIDC_<ID>_* by LoadOIDCProviders.
type OIDCConfig struct {
	Providers       []string `koanf:"providers"`         // Enabled provider ids, e.g. authelia,google
	RedirectBaseURL string   `koanf:"redirect_base_url"` // Public origin of the instance, e.g. https://ostrakon.example.com
}

// OIDCProvider is one OpenID Connect provider. ClientSecret is never serialized
// nor printed.
type OIDCProvider struct {
	ID           string
	Name         string
	Issuer       string
	ClientID     string
	ClientSecret string `json:"-"`
	AllowSignup  bool
}

// String redacts the client secret, so a provider can be logged safely.
func (p OIDCProvider) String() string {
	return fmt.Sprintf("OIDCProvider{id=%s, issuer=%s, client_id=%s, client_secret=[redacted]}",
		p.ID, p.Issuer, p.ClientID)
}

// GoString keeps the secret out of %#v too.
func (p OIDCProvider) GoString() string { return p.String() }

var oidcProviderID = regexp.MustCompile(`^[a-z0-9]{1,32}$`)

// LoadOIDCProviders reads OSTRAKON_AUTH_OIDC_<ID>_* for each id of
// cfg.Auth.OIDC.Providers and validates the whole OIDC setup. getenv takes the
// variable name without the OSTRAKON_ prefix (Getenv in production). devMode
// allows http URLs. It returns every problem, joined with errors.Join, and no
// provider when there is one.
func LoadOIDCProviders(cfg *Config, devMode bool, getenv func(string) string) ([]OIDCProvider, error) {
	ids := cfg.Auth.OIDC.Providers
	if len(ids) == 0 {
		return nil, nil
	}

	var errs []error
	base := cfg.Auth.OIDC.RedirectBaseURL
	if base == "" {
		errs = append(errs, errors.New("auth.oidc.redirect_base_url is required when auth.oidc.providers is set"))
	} else if err := checkURL("auth.oidc.redirect_base_url", base, devMode, true); err != nil {
		errs = append(errs, err)
	}
	// The IdP callback is a cross-site top-level GET: a strict refresh cookie
	// would not reach it, and the callback could not tell the session apart.
	if strings.EqualFold(cfg.Cookie.SameSite, "strict") {
		errs = append(errs, errors.New("cookie.same_site must not be strict when auth.oidc.providers is set"))
	}

	var providers []OIDCProvider
	seen := make(map[string]bool, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if !oidcProviderID.MatchString(id) {
			errs = append(errs, fmt.Errorf("auth.oidc.providers: provider id %q must match [a-z0-9]{1,32}", id))
			continue
		}
		if seen[id] {
			errs = append(errs, fmt.Errorf("auth.oidc.providers: duplicate provider id %q", id))
			continue
		}
		seen[id] = true

		prefix := "AUTH_OIDC_" + strings.ToUpper(id) + "_"
		p := OIDCProvider{
			ID:           id,
			Name:         getenv(prefix + "NAME"),
			Issuer:       getenv(prefix + "ISSUER"),
			ClientID:     getenv(prefix + "CLIENT_ID"),
			ClientSecret: getenv(prefix + "CLIENT_SECRET"),
		}
		if p.Name == "" {
			p.Name = id
		}

		ok := true
		if p.Issuer == "" {
			errs = append(errs, fmt.Errorf("%s%s%s is required", EnvPrefix, prefix, "ISSUER"))
			ok = false
		} else if err := checkURL(EnvPrefix+prefix+"ISSUER", p.Issuer, devMode, false); err != nil {
			errs = append(errs, err)
			ok = false
		}
		if p.ClientID == "" {
			errs = append(errs, fmt.Errorf("%s%s%s is required", EnvPrefix, prefix, "CLIENT_ID"))
			ok = false
		}
		if p.ClientSecret == "" {
			errs = append(errs, fmt.Errorf("%s%s%s is required", EnvPrefix, prefix, "CLIENT_SECRET"))
			ok = false
		}
		switch v := getenv(prefix + "ALLOW_SIGNUP"); v {
		case "", "false", "0":
		case "true", "1":
			p.AllowSignup = true
		default:
			errs = append(errs, fmt.Errorf("%s%sALLOW_SIGNUP must be true, false, 1 or 0", EnvPrefix, prefix))
			ok = false
		}
		if ok {
			providers = append(providers, p)
		}
	}

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return providers, nil
}

// checkURL requires an absolute https URL (http in development). With origin
// set, it also refuses any path, query or fragment: the URL is a bare origin
// that fixed paths are appended to.
func checkURL(name, raw string, devMode, origin bool) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%s must be an absolute URL", name)
	}
	if u.Scheme != "https" && !(devMode && u.Scheme == "http") {
		return fmt.Errorf("%s must use https", name)
	}
	if origin && (strings.ContainsAny(raw, "#?") || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil) {
		return fmt.Errorf("%s must not have a path, query or trailing slash (origin only)", name)
	}
	return nil
}
