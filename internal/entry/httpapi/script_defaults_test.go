package httpapi_test

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/app"
	"github.com/kuuvahki-labs/sandrone/internal/entry/httpapi"
)

func TestScriptFileDefaultArgumentsThroughFileAPI(t *testing.T) {
	handler := httpapi.New(testRuntime(t, app.Config{})).Handler()
	request := func(method, path string, body any, status int) string {
		t.Helper()
		var encoded []byte
		if body != nil {
			var err error
			encoded, err = json.Marshal(body)
			require.NoError(t, err)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(method, path, bytes.NewReader(encoded)))
		require.Equal(t, status, response.Code, response.Body.String())
		return response.Body.String()
	}
	defaults := []any{
		map[string]any{"key": "port", "value": 7890, "enabled": true, "comment": "Default port"},
		map[string]any{"key": "nested", "value": map[string]any{"items": []any{1, false, nil}}, "enabled": true},
		map[string]any{"key": "paused", "value": false, "enabled": false, "comment": "Preserve disabled"},
	}
	code := "function main(input, api) { input.file.content = api.json.stringify(input.args); return input; }"
	script := map[string]any{"name": "defaults-code", "kind": "script", "source": map[string]any{"type": "inline", "content": code}, "args": defaults}
	request(http.MethodPost, "/v1/files", script, http.StatusCreated)
	var definition map[string]any
	require.NoError(t, json.Unmarshal([]byte(request(http.MethodGet, "/v1/files/defaults-code?mode=spec", nil, http.StatusOK)), &definition))
	wantArgs, err := json.Marshal(defaults)
	require.NoError(t, err)
	gotArgs, err := json.Marshal(definition["args"])
	require.NoError(t, err)
	require.JSONEq(t, string(wantArgs), string(gotArgs))
	require.Equal(t, code, request(http.MethodGet, "/v1/files/defaults-code", nil, http.StatusOK), "reading a script file returns its source body")

	client := func(name string, overrides []any) map[string]any {
		params := []any{map[string]any{"key": "source", "value": map[string]any{"type": "file", "name": "defaults-code"}, "enabled": true}}
		if overrides != nil {
			params = append(params, map[string]any{"key": "args", "value": overrides, "enabled": true})
		}
		return map[string]any{"name": name, "kind": "static", "source": map[string]any{"type": "inline", "content": "base"}, "processors": []any{map[string]any{"type": "script", "stage": "file", "params": params}}}
	}
	request(http.MethodPost, "/v1/files", client("inherited", nil), http.StatusCreated)
	request(http.MethodPost, "/v1/files", client("overridden", []any{map[string]any{"key": "port", "value": 7891, "enabled": true, "comment": "Client port"}}), http.StatusCreated)
	before := request(http.MethodGet, "/v1/files/overridden?mode=spec", nil, http.StatusOK)
	require.JSONEq(t, `{"port":7890,"nested":{"items":[1,false,null]}}`, request(http.MethodGet, "/v1/files/inherited", nil, http.StatusOK))
	require.JSONEq(t, `{"port":7891,"nested":{"items":[1,false,null]}}`, request(http.MethodGet, "/v1/files/overridden", nil, http.StatusOK))
	require.JSONEq(t, `{"port":"7894","nested":{"items":[1,false,null]}}`, request(http.MethodGet, "/v1/files/overridden?arg.port=7894", nil, http.StatusOK))

	defaults[0].(map[string]any)["value"] = 7892
	request(http.MethodPost, "/v1/files", script, http.StatusCreated)
	require.JSONEq(t, `{"port":7892,"nested":{"items":[1,false,null]}}`, request(http.MethodGet, "/v1/files/inherited", nil, http.StatusOK))
	require.JSONEq(t, `{"port":7891,"nested":{"items":[1,false,null]}}`, request(http.MethodGet, "/v1/files/overridden", nil, http.StatusOK))
	require.JSONEq(t, before, request(http.MethodGet, "/v1/files/overridden?mode=spec", nil, http.StatusOK))
}
