package mcpapi_test

import (
	"context"
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/app"
	"github.com/kuuvahki-labs/sandrone/internal/entry/mcpapi"
)

func TestScriptFileDefaultsRoundTripAndExecuteThroughExistingTools(t *testing.T) {
	ctx := context.Background()
	session := connect(t, ctx, mcpapi.SDKServer(testRuntime(t, app.Config{})))
	defer session.Close()
	defaults := []any{
		map[string]any{"key": "prefix", "value": "default-", "enabled": true, "comment": "Common prefix"},
		map[string]any{"key": "nested", "value": map[string]any{"items": []any{1, false, nil}}, "enabled": true},
		map[string]any{"key": "paused", "value": false, "enabled": false, "comment": "Retain disabled"},
	}
	script := map[string]any{
		"name": "prefix-code", "kind": "script",
		"source": map[string]any{"type": "inline", "content": "function main(input) { input.nodes.forEach(function(node) { node.name = input.args.prefix + node.name; }); return input; }"},
		"args":   defaults,
	}
	callToolSuccess(t, ctx, session, "sandrone_put_file", script)
	stored := callToolSuccess(t, ctx, session, "sandrone_get_file", map[string]any{"file": "prefix-code", "mode": "spec"})["spec"].(map[string]any)
	want, err := json.Marshal(defaults)
	require.NoError(t, err)
	got, err := json.Marshal(stored["args"])
	require.NoError(t, err)
	require.JSONEq(t, string(want), string(got))
	var resource map[string]any
	readJSONResource(t, ctx, session, "sandrone://files/prefix-code", &resource)
	got, err = json.Marshal(resource["args"])
	require.NoError(t, err)
	require.JSONEq(t, string(want), string(got))

	for _, name := range []string{"inherited", "overridden"} {
		values := map[string]any{"source": map[string]any{"type": "file", "name": "prefix-code"}}
		if name == "overridden" {
			values["args"] = []any{map[string]any{"key": "prefix", "value": "client-", "enabled": true, "comment": "Local choice"}}
		}
		callToolSuccess(t, ctx, session, "sandrone_put_subscription", map[string]any{
			"name": name, "type": "local", "format": "uri-list", "content": "ss://aes-128-gcm:secret@example.com:8388#node",
			"processors": []any{map[string]any{"type": "script", "stage": "nodes", "params": parameterEntries(values)}},
		})
	}
	var before map[string]any
	readJSONResource(t, ctx, session, "sandrone://subscriptions/overridden", &before)
	render := func(name string, args map[string]string) string {
		t.Helper()
		input := map[string]any{"name": name, "format": "uri-list"}
		if args != nil {
			input["args"] = args
		}
		return callToolSuccess(t, ctx, session, "sandrone_render_subscription", input)["body"].(string)
	}
	require.Contains(t, render("inherited", nil), "#default-node")
	require.Contains(t, render("overridden", nil), "#client-node")
	require.Contains(t, render("overridden", map[string]string{"prefix": "request-"}), "#request-node")
	defaults[0].(map[string]any)["value"] = "updated-"
	callToolSuccess(t, ctx, session, "sandrone_put_file", script)
	require.Contains(t, render("inherited", nil), "#updated-node")
	require.Contains(t, render("overridden", nil), "#client-node")
	var after map[string]any
	readJSONResource(t, ctx, session, "sandrone://subscriptions/overridden", &after)
	require.Equal(t, before, after)
}
