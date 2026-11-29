package service_test

import (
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

func TestScriptFileKindServesSourcesWithoutExecutingJavaScript(t *testing.T) {
	ctx := t.Context()
	const content = `throw new Error("must not execute when reading a script file");`
	var requests atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(content))
	}))
	defer remote.Close()

	for _, source := range []domain.FileSource{
		{Type: "inline", Content: content},
		{Type: "remote", Remote: &domain.RemoteInput{URL: remote.URL}},
	} {
		t.Run(source.Type, func(t *testing.T) {
			svc := service.New(service.WithFS(afero.NewMemMapFs()))
			spec := domain.FileSpec{Name: "source", Kind: domain.FileKindScript, Source: source}
			before := requests.Load()
			require.NoError(t, svc.PutFile(ctx, spec))
			require.Equal(t, before, requests.Load(), "saving a source does not fetch or execute it")
			stored, err := svc.GetFileSpec(ctx, spec.Name)
			require.NoError(t, err)
			require.Equal(t, domain.FileKindScript, stored.Kind)
			result, err := svc.GetFile(ctx, domain.FileRequest{Name: spec.Name})
			require.NoError(t, err)
			require.Equal(t, content, string(result.Content))
			require.Equal(t, "script", result.File.Kind)
			require.Equal(t, "text/javascript; charset=utf-8", result.ContentType)
			original, err := svc.GetFileSource(ctx, spec.Name)
			require.NoError(t, err)
			require.Equal(t, content, string(original.Content))
			require.Equal(t, "script", original.Kind)
			share, err := svc.CreateShare(ctx, domain.ShareCreateRequest{TargetKind: "file", TargetName: spec.Name})
			require.NoError(t, err)
			shared, err := svc.RenderShare(ctx, domain.ShareRenderRequest{ID: share.ID})
			require.NoError(t, err)
			require.Equal(t, content, string(shared.Body))
			list, err := svc.ListFiles(ctx)
			require.NoError(t, err)
			require.Len(t, list.Items, 1)
			require.Equal(t, "script", list.Items[0].Target)
		})
	}
}

func TestScriptFileKindWorksAsDirectSourceWithLegacyCompatibility(t *testing.T) {
	for _, test := range []struct {
		name string
		kind domain.FileKind
	}{
		{"typed-source-without-extension", domain.FileKindScript},
		{"legacy.js", domain.FileKindStatic},
	} {
		t.Run(string(test.kind), func(t *testing.T) {
			ctx := t.Context()
			svc := service.New(service.WithFS(afero.NewMemMapFs()))
			require.NoError(t, svc.PutFile(ctx, domain.FileSpec{Name: test.name, Kind: test.kind, Source: domain.FileSource{Type: "inline", Content: `function main(input) { input.file.content = input.args.prefix + input.file.content; return input; }`}}))
			processor := domain.ProcessorSpec{Type: "script", Stage: domain.StageFile, Params: params(t, map[string]any{"source": map[string]any{"type": "file", "name": test.name}, "args": map[string]any{"prefix": "local-"}})}
			file := domain.FileSpec{Name: "client", Kind: domain.FileKindStatic, Source: domain.FileSource{Type: "inline", Content: "body"}, Processors: []domain.ProcessorSpec{processor}}
			result, err := svc.GetFile(ctx, domain.FileRequest{Spec: &file})
			require.NoError(t, err)
			require.Equal(t, "local-body", string(result.Content))

		})
	}
}

func TestScriptFileKindValidatesStructureAndDiagnosesAsFile(t *testing.T) {
	ctx := t.Context()
	svc := service.New(service.WithFS(afero.NewMemMapFs()))
	for _, spec := range []domain.FileSpec{
		{Name: "no-source", Kind: domain.FileKindScript},
		{Name: "with-config", Kind: domain.FileKindScript, Source: domain.FileSource{Type: "inline"}, Config: &domain.FileConfig{}},
	} {
		err := svc.PutFile(ctx, spec)
		require.True(t, domain.IsCode(err, domain.CodeInvalidArgument), "%v", err)
		require.ErrorContains(t, err, `file kind "script"`)
	}
	spec := domain.FileSpec{Name: "source", Kind: domain.FileKindScript, Source: domain.FileSource{Type: "inline", Content: `throw new Error("raw content");`}}
	body, err := json.Marshal(spec)
	require.NoError(t, err)
	result, err := svc.Diagnose(ctx, domain.DiagnoseRequest{Kind: domain.DiagnoseInputAuto, Content: body})
	require.NoError(t, err)
	require.Equal(t, domain.DiagnoseStatusOK, result.Status)
	require.Equal(t, domain.DiagnoseInputFile, result.Input.Kind)
}
