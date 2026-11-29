package service_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/service"
)

func scriptDefaultArgs(t *testing.T, values map[string]any) domain.Parameters[jsontext.Value] {
	t.Helper()
	args := domain.Parameters[jsontext.Value]{}
	for key, value := range values {
		args = append(args, domain.Parameter[jsontext.Value]{Key: key, Value: raw(t, value), Enabled: true})
	}
	return args
}

func scriptFileProcessor(t *testing.T, stage domain.Stage, name string, args any) domain.ProcessorSpec {
	t.Helper()
	values := map[string]any{"source": map[string]any{"type": "file", "name": name}}
	if args != nil {
		values["args"] = args
	}
	return domain.ProcessorSpec{Type: "script", Stage: stage, Params: params(t, values)}
}

func TestScriptFileDefaultArgumentsKeepClientOverridesAndDefinitions(t *testing.T) {
	ctx := t.Context()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	script := domain.FileSpec{Name: "args", Kind: domain.FileKindScript, Source: domain.FileSource{Type: "inline", Content: `function main(input, api) { input.file.content = api.json.stringify(input.args); return input; }`}, Args: scriptDefaultArgs(t, map[string]any{
		"message": "default", "enabled": true, "toggle": true, "zero": 9, "nullable": "present", "array": []int{1, 2}, "object": map[string]any{"a": 1, "b": 2},
	})}
	script.Args = append(script.Args, domain.Parameter[jsontext.Value]{Key: "paused", Value: raw(t, "hidden"), Enabled: false, Comment: "Keep disabled"})
	require.NoError(t, svc.PutFile(ctx, script))
	localArgs := domain.Parameters[jsontext.Value]{
		{Key: "message", Value: raw(t, "client"), Enabled: true, Comment: "Client choice"},
		{Key: "enabled", Value: raw(t, false), Enabled: false},
		{Key: "toggle", Value: raw(t, false), Enabled: true},
		{Key: "zero", Value: raw(t, 0), Enabled: true},
		{Key: "nullable", Value: raw(t, nil), Enabled: true},
		{Key: "array", Value: raw(t, []int{}), Enabled: true},
		{Key: "object", Value: raw(t, map[string]any{"local": 3}), Enabled: true},
	}
	clients := []domain.FileSpec{
		{Name: "inherit", Kind: domain.FileKindStatic, Source: domain.FileSource{Type: "inline", Content: "base"}, Processors: []domain.ProcessorSpec{scriptFileProcessor(t, domain.StageFile, "args", nil)}},
		{Name: "override", Kind: domain.FileKindStatic, Source: domain.FileSource{Type: "inline", Content: "base"}, Processors: []domain.ProcessorSpec{scriptFileProcessor(t, domain.StageFile, "args", localArgs)}},
	}
	for _, client := range clients {
		require.NoError(t, svc.PutFile(ctx, client))
	}
	render := func(name string, args map[string]string) string {
		t.Helper()
		result, err := svc.GetFile(ctx, domain.FileRequest{Name: name, Request: domain.RequestInfo{Args: args}})
		require.NoError(t, err)
		require.Contains(t, result.Report.Dependencies, domain.ResourceRef{Kind: "file", Name: "args"})
		return string(result.Content)
	}
	require.JSONEq(t, `{"message":"client","enabled":true,"toggle":false,"zero":0,"nullable":null,"array":[],"object":{"local":3}}`, render("override", nil))
	var inherited map[string]any
	require.NoError(t, json.Unmarshal([]byte(render("inherit", nil)), &inherited))
	require.Equal(t, "default", inherited["message"])
	require.NotContains(t, inherited, "paused")
	var requested map[string]any
	require.NoError(t, json.Unmarshal([]byte(render("override", map[string]string{"message": "request"})), &requested))
	require.Equal(t, "request", requested["message"])
	storedClient, err := svc.GetFileSpec(ctx, "override")
	require.NoError(t, err)
	require.JSONEq(t, string(raw(t, clients[1].Processors)), string(raw(t, storedClient.Processors)))
	storedScript, err := svc.GetFileSpec(ctx, "args")
	require.NoError(t, err)
	require.JSONEq(t, string(raw(t, script.Args)), string(raw(t, storedScript.Args)))
	for i := range script.Args {
		if script.Args[i].Key == "message" {
			script.Args[i].Value = raw(t, "updated")
		}
	}
	require.NoError(t, svc.PutFile(ctx, script))
	require.Contains(t, render("inherit", nil), `"message":"updated"`)
	require.Contains(t, render("override", nil), `"message":"client"`)
	clients[1].Processors[0].Params = append(clients[1].Processors[0].Params, domain.Parameter[jsontext.Value]{Key: "timeout_ms", Value: raw(t, 1000), Enabled: true})
	for i := range clients[1].Processors[0].Params {
		if clients[1].Processors[0].Params[i].Key == "args" {
			clients[1].Processors[0].Params[i].Enabled = false
		}
	}
	require.NoError(t, svc.PutFile(ctx, clients[1]))
	require.Contains(t, render("override", nil), `"message":"updated"`)
}

func TestScriptFileDefaultsAcrossNodeEntrypointsAndSnapshotUpdates(t *testing.T) {
	ctx := t.Context()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	putProjectSettings(t, svc, ctx, func(update *domain.SettingsUpdate) { update.CacheDefaults.SnapshotTTLSeconds = 60 })
	script := domain.FileSpec{Name: "prefix", Kind: domain.FileKindScript, Source: domain.FileSource{Type: "inline", Content: `function main(input) { input.nodes.forEach(function(n) { n.name = input.args.prefix + n.name; }); return input; }`}, Args: scriptDefaultArgs(t, map[string]any{"prefix": "default-"})}
	require.NoError(t, svc.PutFile(ctx, script))
	processors := []domain.ProcessorSpec{scriptFileProcessor(t, domain.StageNodes, "prefix", nil)}
	uri := []byte("ss://aes-128-gcm:secret@example.com:8388#node")
	parsed, err := svc.Parse(ctx, domain.ParseRequest{Format: "uri-list", Content: uri, Processors: processors})
	require.NoError(t, err)
	require.Equal(t, "default-node", parsed.Nodes[0].Name)
	require.Contains(t, parsed.Report.Dependencies, domain.ResourceRef{Kind: "file", Name: "prefix"})
	rendered, err := svc.Render(ctx, domain.RenderRequest{Format: "json-nodes", Nodes: parsed.Nodes, Processors: processors})
	require.NoError(t, err)
	require.Contains(t, string(rendered.Body), "default-default-node")
	converted, err := svc.Convert(ctx, domain.ConvertRequest{FromFormat: "uri-list", ToFormat: "json-nodes", Content: uri, ParseProcessors: processors})
	require.NoError(t, err)
	require.Contains(t, string(converted.Body), "default-node")
	require.Contains(t, converted.Report.Dependencies, domain.ResourceRef{Kind: "file", Name: "prefix"})
	validated, err := svc.ValidateNodes(ctx, domain.ParseRequest{Format: "uri-list", Content: uri, Processors: processors})
	require.NoError(t, err)
	require.True(t, validated.OK)
	diagnosed, err := svc.Diagnose(ctx, domain.DiagnoseRequest{Kind: domain.DiagnoseInputNodes, Format: "uri-list", Content: uri, Processors: processors})
	require.NoError(t, err)
	require.Equal(t, "default-node", diagnosed.Nodes[0].Name)
	require.Contains(t, diagnosed.Dependencies, domain.ResourceRef{Kind: "file", Name: "prefix"})
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{Name: "sub", Type: domain.SubscriptionTypeLocal, Format: "uri-list", Content: string(uri), Processors: processors}))
	preview := func() *domain.SubscriptionPreviewResult {
		t.Helper()
		result, err := svc.PreviewSubscriptionRequest(ctx, domain.SubscriptionPreviewRequest{Name: "sub"})
		require.NoError(t, err)
		return result
	}
	require.Equal(t, "default-node", preview().Nodes[0].After.Name)
	require.Equal(t, "hit", preview().SnapshotCacheStatus)
	script.Args = scriptDefaultArgs(t, map[string]any{"prefix": "updated-"})
	require.NoError(t, svc.PutFile(ctx, script))
	next := preview()
	require.Equal(t, "miss", next.SnapshotCacheStatus)
	require.Equal(t, "updated-node", next.Nodes[0].After.Name)
	local := []domain.ProcessorSpec{scriptFileProcessor(t, domain.StageNodes, "prefix", map[string]any{"prefix": "client-"})}
	parsed, err = svc.Parse(ctx, domain.ParseRequest{Format: "uri-list", Content: uri, Processors: local})
	require.NoError(t, err)
	require.Equal(t, "client-node", parsed.Nodes[0].Name)
	require.NoError(t, svc.PutSubscription(ctx, domain.Subscription{Name: "sub", Type: domain.SubscriptionTypeLocal, Format: "uri-list", Content: string(uri), Processors: local}))
	requested, err := svc.PreviewSubscriptionRequest(ctx, domain.SubscriptionPreviewRequest{Name: "sub", Request: domain.RequestInfo{Args: map[string]string{"prefix": "request-"}}})
	require.NoError(t, err)
	require.Equal(t, "request-node", requested.Nodes[0].After.Name)
}

func TestScriptFileDefaultArgumentsDoNotLeakIntoScriptGeneration(t *testing.T) {
	ctx := t.Context()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	var requests atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(`function main(input) { input.file.content = MARKER + ":" + input.args.message; return input; }`))
	}))
	defer remote.Close()
	script := domain.FileSpec{Name: "generated", Kind: domain.FileKindScript, Source: domain.FileSource{Type: "remote", Remote: &domain.RemoteInput{URL: remote.URL}}, Args: scriptDefaultArgs(t, map[string]any{"message": "default", "generator": "must-not-leak"}), Processors: []domain.ProcessorSpec{{Type: "script", Stage: domain.StageFile, Params: params(t, map[string]any{
		"source": map[string]any{"type": "inline", "content": `function main(input, api) { if (input.args.message !== undefined) throw new Error("leaked message"); input.file.content = "var MARKER = " + api.json.stringify(input.args.generator) + ";\n" + input.file.content; return input; }`},
		"args":   map[string]any{"generator": "generated"},
	})}}}
	require.NoError(t, svc.PutFile(ctx, script))
	require.Zero(t, requests.Load(), "saving a remote script does not fetch its source")
	client := domain.FileSpec{Name: "client", Kind: domain.FileKindStatic, Source: domain.FileSource{Type: "inline", Content: "base"}, Processors: []domain.ProcessorSpec{scriptFileProcessor(t, domain.StageFile, "generated", map[string]any{"message": "client"})}}
	result, err := svc.GetFile(ctx, domain.FileRequest{Spec: &client, Request: domain.RequestInfo{Args: map[string]string{"message": "request", "generator": "request-must-not-leak"}}})
	require.NoError(t, err)
	require.Equal(t, "generated:request", string(result.Content))
	rawResult, err := svc.GetFile(ctx, domain.FileRequest{Name: "generated"})
	require.NoError(t, err)
	require.Contains(t, string(rawResult.Content), `var MARKER = "generated";`)
	require.Contains(t, string(rawResult.Content), "function main(input)")
}

func TestScriptFileDefaultArgumentsValidateOnlyOnScriptFiles(t *testing.T) {
	ctx := t.Context()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	for _, file := range []domain.FileSpec{
		{Name: "static", Kind: domain.FileKindStatic, Source: domain.FileSource{Type: "inline"}, Args: scriptDefaultArgs(t, map[string]any{"x": 1})},
		{Name: "bad-key", Kind: domain.FileKindScript, Source: domain.FileSource{Type: "inline"}, Args: domain.Parameters[jsontext.Value]{{Key: " x", Value: raw(t, 1), Enabled: true}}},
		{Name: "duplicates", Kind: domain.FileKindScript, Source: domain.FileSource{Type: "inline"}, Args: domain.Parameters[jsontext.Value]{{Key: "x", Value: raw(t, 1), Enabled: true}, {Key: "x", Value: raw(t, 2), Enabled: false}}},
	} {
		require.Error(t, svc.PutFile(ctx, file))
	}
	file := domain.FileSpec{Name: "client", Kind: domain.FileKindStatic, Source: domain.FileSource{Type: "inline", Content: "base"}, Processors: []domain.ProcessorSpec{scriptFileProcessor(t, domain.StageFile, "missing", nil)}}
	file.Processors[0].Enabled = new(false)
	result, err := service.New().GetFile(ctx, domain.FileRequest{Spec: &file})
	require.NoError(t, err)
	require.Equal(t, "base", string(result.Content))
	file.Processors[0].Enabled = nil
	file.Processors[0].Stage = domain.StageNodes
	result, err = service.New().GetFile(ctx, domain.FileRequest{Spec: &file})
	require.NoError(t, err)
	require.Equal(t, "base", string(result.Content))
}
