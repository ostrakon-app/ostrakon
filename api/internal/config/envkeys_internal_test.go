package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// leaf is a config field found by walking the struct by its own koanf tags,
// independently of Keys.
type leaf struct {
	path  string
	index []int
}

func leaves(t reflect.Type, prefix string, index []int) []leaf {
	var out []leaf
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		path := prefix + f.Tag.Get("koanf")
		idx := append(append([]int{}, index...), i)
		if f.Type.Kind() == reflect.Struct {
			out = append(out, leaves(f.Type, path+".", idx)...)
			continue
		}
		out = append(out, leaf{path: path, index: idx})
	}
	return out
}

// sample returns an env string and the value it must decode to, different from
// the current one.
func sample(cur reflect.Value) (string, any) {
	if cur.Kind() == reflect.Ptr {
		// A tri-state key (nil = unset): set it to the opposite of its zero
		// elem, the result is a pointer to that value.
		elem := reflect.New(cur.Type().Elem()).Elem()
		raw, want := sample(elem)
		elem.Set(reflect.ValueOf(want).Convert(elem.Type()))
		ptr := reflect.New(elem.Type())
		ptr.Elem().Set(elem)
		return raw, ptr.Interface()
	}
	switch {
	case cur.Type() == durationType:
		d := time.Duration(cur.Int()) + 7*time.Second
		return d.String(), d
	case cur.Kind() == reflect.String:
		return "sample-value", "sample-value"
	case cur.Kind() == reflect.Bool:
		return map[bool]string{true: "false", false: "true"}[cur.Bool()], !cur.Bool()
	case cur.CanInt():
		return "7", reflect.ValueOf(int64(7)).Convert(cur.Type()).Interface()
	case cur.CanUint():
		return "7", reflect.ValueOf(uint64(7)).Convert(cur.Type()).Interface()
	}
	return "a,b", []string{"a", "b"}
}

// TestKeysResolve fails when a config field has no env var, or when the env var
// does not decode into that very field. A field added to the config struct
// without a koanf tag or with an unsupported type fails here too.
func TestKeysResolve(t *testing.T) {
	byPath := map[string]Key{}
	for _, k := range Keys() {
		byPath[k.Path] = k
	}

	ls := leaves(reflect.TypeOf(Config{}), "", nil)
	require.Len(t, byPath, len(ls), "every config field must have exactly one key")

	missing := filepath.Join(t.TempDir(), "none.yaml")
	for _, l := range ls {
		t.Run(l.path, func(t *testing.T) {
			key, ok := byPath[l.path]
			require.True(t, ok, "config field %s has no env var", l.path)
			assert.Equal(t, strings.ToUpper(strings.ReplaceAll(l.path, ".", "_")), key.Name)

			cur := reflect.ValueOf(defaultConfig()).Elem().FieldByIndex(l.index)
			raw, want := sample(cur)
			t.Setenv(EnvPrefix+key.Name, raw)

			cfg, err := loadUnvalidated(missing)
			require.NoError(t, err)
			assert.Equal(t, want, reflect.ValueOf(cfg).Elem().FieldByIndex(l.index).Interface())
		})
	}
}

func TestKeysHaveNoDuplicateEnvName(t *testing.T) {
	_, err := configKeys()
	require.NoError(t, err)
}

func TestKeysOfRejectsAmbiguousEnvNames(t *testing.T) {
	type inner struct {
		C string `koanf:"c"`
	}
	type other struct {
		BC string `koanf:"b_c"`
	}
	type root struct {
		A   other `koanf:"a"`
		A_B inner `koanf:"a_b"`
	}
	v := reflect.ValueOf(root{})
	_, err := keysOf(v.Type(), v)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "a.b_c")
	assert.Contains(t, err.Error(), "a_b.c")
	assert.Contains(t, err.Error(), "A_B_C")
}

func TestKeysOfRejectsUntaggedAndUnsupportedFields(t *testing.T) {
	type untagged struct{ X string }
	v := reflect.ValueOf(untagged{})
	_, err := keysOf(v.Type(), v)
	require.Error(t, err)

	type unsupported struct {
		X map[string]string `koanf:"x"`
	}
	v = reflect.ValueOf(unsupported{})
	_, err = keysOf(v.Type(), v)
	require.Error(t, err)
}
