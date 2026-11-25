package config

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"time"
)

// Key describes one config key and the environment variable that sets it.
type Key struct {
	// Path is the koanf path, e.g. "database.ssl_mode".
	Path string
	// Name is the env suffix, e.g. "DATABASE_SSL_MODE": the path uppercased with
	// "." replaced by "_". OSTRAKON_<Name> sets the key.
	Name string
	// Type is a short human type: string, boolean, integer, duration, string list.
	Type string
	// Default is the default value as text, empty when the default is empty.
	Default string
}

var durationType = reflect.TypeOf(time.Duration(0))

// envName derives the env suffix from a koanf path.
func envName(path string) string {
	return strings.ToUpper(strings.ReplaceAll(path, ".", "_"))
}

// keysOf walks a config struct type by its koanf tags and returns one Key per
// leaf field, in declaration order. Different paths can map to the same env name
// (a.b_c and a_b.c both give A_B_C): that is an error, because the env name could
// not be resolved to one key. A field without a koanf tag or of an unsupported
// type is an error too, so a new field cannot be added without an env var.
func keysOf(t reflect.Type, defaults reflect.Value) ([]Key, error) {
	var keys []Key
	if err := walkKeys(t, defaults, "", &keys); err != nil {
		return nil, err
	}
	seen := make(map[string]string, len(keys))
	for _, k := range keys {
		if other, ok := seen[k.Name]; ok {
			return nil, fmt.Errorf("config keys %q and %q give the same env name %s", other, k.Path, k.Name)
		}
		seen[k.Name] = k.Path
	}
	return keys, nil
}

func walkKeys(t reflect.Type, v reflect.Value, prefix string, out *[]Key) error {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("koanf")
		if tag == "" {
			return fmt.Errorf("config field %s.%s has no koanf tag", t.Name(), f.Name)
		}
		path := prefix + tag
		fv := v.Field(i)
		if f.Type.Kind() == reflect.Struct {
			if err := walkKeys(f.Type, fv, path+".", out); err != nil {
				return err
			}
			continue
		}
		typ, ok := typeName(f.Type)
		if !ok {
			return fmt.Errorf("config key %s has unsupported type %s", path, f.Type)
		}
		*out = append(*out, Key{Path: path, Name: envName(path), Type: typ, Default: formatDefault(fv)})
	}
	return nil
}

func typeName(t reflect.Type) (string, bool) {
	// A pointer to a supported scalar is a tri-state key: nil means unset, so a
	// default can follow another setting (plans.enabled follows the edition).
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	switch {
	case t == durationType:
		return "duration", true
	case t.Kind() == reflect.String:
		return "string", true
	case t.Kind() == reflect.Bool:
		return "boolean", true
	case t.Kind() >= reflect.Int && t.Kind() <= reflect.Uint64:
		return "integer", true
	case t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.String:
		return "string list", true
	}
	return "", false
}

func formatDefault(v reflect.Value) string {
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return "" // unset: the default is derived, see the key's description
		}
		v = v.Elem()
	}
	switch {
	case v.Type() == durationType:
		return time.Duration(v.Int()).String()
	case v.Kind() == reflect.Slice:
		parts := make([]string, v.Len())
		for i := range parts {
			parts[i] = v.Index(i).String()
		}
		return strings.Join(parts, ",")
	}
	return fmt.Sprint(v.Interface())
}

var configKeys = sync.OnceValues(func() ([]Key, error) {
	d := reflect.ValueOf(defaultConfig()).Elem()
	return keysOf(d.Type(), d)
})

// Keys returns every config key with its env suffix, type and default. It
// panics when the config struct is inconsistent (duplicate env name, untagged or
// unsupported field); TestKeysResolve keeps that from reaching a release.
func Keys() []Key {
	keys, err := configKeys()
	if err != nil {
		panic("config: " + err.Error())
	}
	return keys
}

// nonConfigEnv lists variables that carry the prefix but are not config keys, so
// the unknown-variable warning leaves them alone. ENV guards the dev-only seed
// commands (internal/devseed); DOCS_DIR is a web build variable
// (web/vite.config.ts), not an API one. API_BIN, DB_WAIT_TIMEOUT and DB_WAIT_INTERVAL
// are read by the Docker image entrypoint (api/entrypoint.sh).
var nonConfigEnv = map[string]struct{}{
	"ENV":              {},
	"DOCS_DIR":         {},
	"API_BIN":          {},
	"DB_WAIT_TIMEOUT":  {},
	"DB_WAIT_INTERVAL": {},
}
