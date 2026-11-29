package domain_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func TestParametersKeepOrderNotesTypesAndDisabledValues(t *testing.T) {
	const input = `[{"key":"text","value":"true","enabled":true,"comment":"keep text"},{"key":"flag","value":false,"enabled":true},{"key":"count","value":9007199254740993,"enabled":true},{"key":"object","value":{"x":[null,2]},"enabled":false,"comment":"paused"}]`
	var params domain.Parameters[jsontext.Value]
	require.NoError(t, json.Unmarshal([]byte(input), &params))
	require.Equal(t, "text", params[0].Key)
	require.Equal(t, "object", params[3].Key)
	require.Equal(t, "paused", params[3].Comment)
	require.Equal(t, jsontext.Value(`9007199254740993`), params.Values()["count"])
	require.NotContains(t, params.Values(), "object")
	body, err := json.Marshal(params)
	require.NoError(t, err)
	require.JSONEq(t, input, string(body))
	copy := params.Clone()
	copy[0].Value[0] = 'x'
	require.Equal(t, jsontext.Value(`"true"`), params[0].Value)
}

func TestParametersRejectAmbiguousOrIncompleteDeclarations(t *testing.T) {
	for _, input := range []string{
		`{}`, `null`,
		`[{"key":"a","value":"v"}]`,
		`[{"key":"a","enabled":true}]`,
		`[{"value":"v","enabled":true}]`,
		`[{"key":"a","value":"v","enabled":null}]`,
		`[{"key":"a","value":"v","enabled":"false"}]`,
		`[{"key":"a","value":"v","enabled":true,"unknown":1}]`,
		`[{"key":"a","value":"v","enabled":true,"comment":null}]`,
		`[{"key":" a","value":"v","enabled":true}]`,
		`[{"key":"","value":"v","enabled":true}]`,
		`[{"key":"a","value":"v","enabled":true},{"key":"a","value":"other","enabled":false}]`,
	} {
		t.Run(input, func(t *testing.T) {
			var params domain.Parameters[string]
			require.Error(t, json.Unmarshal([]byte(input), &params))
		})
	}
	var params domain.Parameters[string]
	require.Error(t, json.Unmarshal([]byte(`[{"key":"a","value":null,"enabled":true}]`), &params))
	require.Error(t, json.Unmarshal([]byte(`[{"key":"a","value":false,"enabled":true}]`), &params))
}

func TestProcessorParametersValidateDisabledScriptArguments(t *testing.T) {
	specs := []domain.ProcessorSpec{{Type: "script", Enabled: new(false), Params: domain.Parameters[jsontext.Value]{{Key: "args", Value: jsontext.Value(`{"old":"object"}`), Enabled: false}}}}
	require.Error(t, domain.ValidateProcessorParameters(specs))
	specs[0].Params[0].Value = jsontext.Value(`[{"key":"flag","value":false,"enabled":false,"comment":"paused"}]`)
	require.NoError(t, domain.ValidateProcessorParameters(specs))
}
