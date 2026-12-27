package jsonvalue_test

import (
	"encoding/json/jsontext"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/jsonvalue"
)

func TestCloneMapAndCloneMapsDeepCopyContainers(t *testing.T) {
	require.Nil(t, jsonvalue.CloneMap(nil))
	require.Nil(t, jsonvalue.CloneMaps(nil))

	original := []map[string]any{{
		"nested": map[string]any{"key": "value"},
		"list":   []any{map[string]any{"inner": "a"}, []string{"x", "y"}},
		"tags":   []string{"one", "two"},
	}}

	cloned := jsonvalue.CloneMaps(original)
	cloned[0]["nested"].(map[string]any)["key"] = "mutated"
	cloned[0]["list"].([]any)[0].(map[string]any)["inner"] = "mutated"
	cloned[0]["list"].([]any)[1].([]string)[0] = "mutated"
	cloned[0]["tags"].([]string)[0] = "mutated"

	require.Equal(t, "value", original[0]["nested"].(map[string]any)["key"])
	require.Equal(t, "a", original[0]["list"].([]any)[0].(map[string]any)["inner"])
	require.Equal(t, "x", original[0]["list"].([]any)[1].([]string)[0])
	require.Equal(t, "one", original[0]["tags"].([]string)[0])
}

func TestUnmarshalStrictPreservesNumbersAndRejectsUnknownMembers(t *testing.T) {
	type sample struct {
		Name  string         `json:"name"`
		Extra map[string]any `json:"extra,omitempty"`
	}

	var decoded sample
	err := jsonvalue.UnmarshalStrict([]byte(`{"name":"demo","extra":{"id":9007199254740993}}`), &decoded)
	require.NoError(t, err)
	require.Equal(t, "demo", decoded.Name)
	require.Equal(t, jsontext.Value("9007199254740993"), decoded.Extra["id"])

	require.ErrorIs(t, jsonvalue.UnmarshalStrict([]byte("   \n\t "), &decoded), jsonvalue.ErrEmptyInput)
	require.Error(t, jsonvalue.UnmarshalStrict([]byte(`{"name":"demo","unknown":true}`), &decoded))

	var items []sample
	require.NoError(t, jsonvalue.UnmarshalStrict([]byte(`[{"name":"a"}]`), &items))
	require.Len(t, items, 1)

	require.ErrorIs(t, jsonvalue.UnmarshalStrictObject([]byte(`[{"name":"a"}]`), &decoded), jsonvalue.ErrNotObject)
}
