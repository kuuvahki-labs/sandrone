package httpapi_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/metacubex/age"
	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/app"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/entry/httpapi"
)

func TestShareManagementAndPublicEndpoint(t *testing.T) {
	ctx := context.Background()
	rt := testRuntime(t, app.Config{})
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{
		Name:   "default.yaml",
		Kind:   domain.FileKindStatic,
		Source: domain.FileSource{Type: "inline", Content: "proxies: []\n"},
	}))
	server := httpapi.New(rt)

	createReq := httptest.NewRequest(http.MethodPost, "/v1/shares", bytes.NewBufferString(`{
		"name": "default mihomo",
		"target_kind": "file",
		"target_name": "default.yaml",
		"content_type": "application/yaml",
		"link_args": {"profile": " A&B=旅行 +# ", "blank": "", "arg.literal": "/"},
		"link_arg_enabled": {"profile": false, "blank": true},
		"meta": {"target": "mihomo"}
	}`))
	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, createReq)
	require.Equal(t, http.StatusCreated, w.Code)
	for _, field := range []string{`"valid_from"`, `"valid_until"`} {
		require.NotContains(t, w.Body.String(), field)
	}
	var createResult struct {
		Share domain.Share `json:"share"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &createResult))
	require.NotEmpty(t, createResult.Share.ID)
	linkArgs := map[string]string{"profile": " A&B=旅行 +# ", "blank": "", "arg.literal": "/"}
	require.Equal(t, linkArgs, createResult.Share.LinkArgs)
	require.Equal(t, map[string]bool{"profile": false}, createResult.Share.LinkArgEnabled)

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/shares", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), createResult.Share.ID)
	var listResult domain.ShareListResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &listResult))
	require.Len(t, listResult.Shares, 1)
	require.Equal(t, linkArgs, listResult.Shares[0].LinkArgs)
	require.Equal(t, createResult.Share.LinkArgEnabled, listResult.Shares[0].LinkArgEnabled)
	for _, field := range []string{`"valid_from"`, `"valid_until"`} {
		require.NotContains(t, w.Body.String(), field)
	}

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/shares/"+createResult.Share.ID, nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"target_name": "default.yaml"`)
	var detailResult struct {
		Share domain.Share `json:"share"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &detailResult))
	require.Equal(t, linkArgs, detailResult.Share.LinkArgs)
	require.Equal(t, createResult.Share.LinkArgEnabled, detailResult.Share.LinkArgEnabled)
	for _, field := range []string{`"valid_from"`, `"valid_until"`} {
		require.NotContains(t, w.Body.String(), field)
	}

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/"+createResult.Share.ID, nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/yaml", w.Header().Get("Content-Type"))
	requireInlineHTTPFilename(t, w.Header(), "default mihomo")
	require.Equal(t, "proxies: []\n", w.Body.String())

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/v1/shares/"+createResult.Share.ID, nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"ok": true}`, w.Body.String())

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/"+createResult.Share.ID, nil))
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestHTTPCreateAndRenderSubscriptionShareWithFormatOverride(t *testing.T) {
	ctx := context.Background()
	rt := testRuntime(t, app.Config{})
	require.NoError(t, rt.Service.PutSubscription(ctx, domain.Subscription{
		Name:    "nodes",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node-a",
	}))
	server := httpapi.New(rt)

	createBody := `{"id":"nodes-share","name":"nodes-share","target_kind":"subscription","target_name":"nodes","target_format":"uri-list"}`
	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/shares", bytes.NewBufferString(createBody)))
	require.Equal(t, http.StatusCreated, w.Code)
	require.Contains(t, w.Body.String(), `"target_kind": "subscription"`)

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/nodes-share?format=mihomo-proxies", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Header().Get("Content-Type"), "application/yaml")
	requireInlineHTTPFilename(t, w.Header(), "nodes-share.yaml")
	require.Contains(t, w.Body.String(), "proxies:")
	require.Contains(t, w.Body.String(), "node-a")
}

func TestHTTPNewSubscriptionShareDefaultsToBase64(t *testing.T) {
	ctx := context.Background()
	rt := testRuntime(t, app.Config{})
	require.NoError(t, rt.Service.PutSubscription(ctx, domain.Subscription{
		Name:    "nodes",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node-a",
	}))
	server := httpapi.New(rt)

	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(
		http.MethodPost,
		"/v1/shares",
		bytes.NewBufferString(`{"id":"nodes-share","name":"mobile","target_kind":"subscription","target_name":"nodes"}`),
	))
	require.Equal(t, http.StatusCreated, w.Code)
	var created struct {
		Share struct {
			TargetFormat    string            `json:"target_format"`
			PublicFilename  string            `json:"public_filename"`
			FormatFilenames map[string]string `json:"format_filenames"`
		} `json:"share"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
	require.Equal(t, "base64", created.Share.TargetFormat)
	require.Equal(t, "mobile.txt", created.Share.PublicFilename)
	require.Equal(t, "mobile.txt", created.Share.FormatFilenames["base64"])
	require.Equal(t, "mobile.txt", created.Share.FormatFilenames["uri-list"])

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/nodes-share", nil))
	require.Equal(t, http.StatusOK, w.Code)
	decoded, err := base64.StdEncoding.DecodeString(w.Body.String())
	require.NoError(t, err)
	require.Contains(t, string(decoded), "ss://")

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/nodes-share?format=uri-list", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), "ss://")
}

func TestHTTPCreateShareReturnsPresentation(t *testing.T) {
	ctx := context.Background()
	rt := testRuntime(t, app.Config{})
	require.NoError(t, rt.Service.PutSubscription(ctx, domain.Subscription{
		Name:    "provider",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node",
	}))
	server := httpapi.New(rt)

	createBody := `{"name":"mobile.conf","target_kind":"subscription","target_name":"provider","target_format":"mihomo-proxies"}`
	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/shares", bytes.NewBufferString(createBody)))
	require.Equal(t, http.StatusCreated, w.Code)

	var response struct {
		Share struct {
			ID              string            `json:"id"`
			PublicFilename  string            `json:"public_filename"`
			FormatFilenames map[string]string `json:"format_filenames"`
		} `json:"share"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
	require.NotEmpty(t, response.Share.ID)
	require.Equal(t, "mobile.yaml", response.Share.PublicFilename)
	require.Equal(t, "mobile.txt", response.Share.FormatFilenames["base64"])
	require.Equal(t, "mobile.txt", response.Share.FormatFilenames["uri-list"])
}

func TestHTTPPublicShareFriendlyFilename(t *testing.T) {
	ctx := context.Background()
	rt := testRuntime(t, app.Config{})
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{
		Name:   "client",
		Kind:   domain.FileKindStatic,
		Source: domain.FileSource{Type: "inline", Content: "ok"},
	}))
	_, err := rt.Service.CreateShare(ctx, domain.ShareCreateRequest{
		ID:         "file-share",
		Name:       "shadowrocket.conf",
		TargetKind: "file",
		TargetName: "client",
	})
	require.NoError(t, err)
	require.NoError(t, rt.Service.PutSubscription(ctx, domain.Subscription{
		Name:    "nodes",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node-a",
	}))
	_, err = rt.Service.CreateShare(ctx, domain.ShareCreateRequest{
		ID:           "nodes-share",
		Name:         "配置.conf",
		TargetKind:   "subscription",
		TargetName:   "nodes",
		TargetFormat: "uri-list",
	})
	require.NoError(t, err)
	server := httpapi.New(rt)

	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/file-share/shadowrocket.conf", nil))
	require.Equal(t, http.StatusOK, w.Code)
	requireInlineHTTPFilename(t, w.Header(), "shadowrocket.conf")

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/nodes-share/%E9%85%8D%E7%BD%AE.yaml?format=mihomo-proxies", nil))
	require.Equal(t, http.StatusOK, w.Code)
	requireInlineHTTPFilename(t, w.Header(), "配置.yaml")
	require.Contains(t, w.Body.String(), "proxies:")

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/nodes-share/%E9%85%8D%E7%BD%AE.yaml?format=shadowrocket-proxies", nil))
	require.Equal(t, http.StatusOK, w.Code)
	requireInlineHTTPFilename(t, w.Header(), "配置.yaml")
	require.Contains(t, w.Body.String(), "proxies:")
}

func TestHTTPPublicShareRejectsInvalidFriendlyPath(t *testing.T) {
	ctx := context.Background()
	rt := testRuntime(t, app.Config{})
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{
		Name:   "client",
		Kind:   domain.FileKindStatic,
		Source: domain.FileSource{Type: "inline", Content: "ok"},
	}))
	_, err := rt.Service.CreateShare(ctx, domain.ShareCreateRequest{
		ID:         "file-share",
		Name:       "client.conf",
		TargetKind: "file",
		TargetName: "client",
	})
	require.NoError(t, err)
	server := httpapi.New(rt)

	for _, path := range []string{
		"/s/file-share/wrong.conf",
		"/s/file-share/client.conf/extra",
		"/s/file-share/",
		"/s/file-share/client%2Fconf",
		"/s/file-share/client%5Cconf",
	} {
		t.Run(path, func(t *testing.T) {
			w := httptest.NewRecorder()
			server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			require.Equal(t, http.StatusBadRequest, w.Code)
			require.Contains(t, w.Body.String(), `"code": "invalid_argument"`)
		})
	}

	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/file-share/client.conf", nil))
	require.Equal(t, http.StatusOK, w.Code)
}

func TestHTTPShareListIncludesPublicFilenames(t *testing.T) {
	ctx := context.Background()
	rt := testRuntime(t, app.Config{})
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{
		Name:   "client",
		Kind:   domain.FileKindStatic,
		Source: domain.FileSource{Type: "inline", Content: "ok"},
	}))
	_, err := rt.Service.CreateShare(ctx, domain.ShareCreateRequest{
		ID:         "file-share",
		Name:       "shadowrocket.conf",
		TargetKind: "file",
		TargetName: "client",
	})
	require.NoError(t, err)
	require.NoError(t, rt.Service.PutSubscription(ctx, domain.Subscription{
		Name:    "nodes",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node-a",
	}))
	_, err = rt.Service.CreateShare(ctx, domain.ShareCreateRequest{
		ID:           "nodes-share",
		Name:         "mobile.conf",
		TargetKind:   "subscription",
		TargetName:   "nodes",
		TargetFormat: "uri-list",
	})
	require.NoError(t, err)
	server := httpapi.New(rt)

	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/shares", nil))
	require.Equal(t, http.StatusOK, w.Code)
	var result struct {
		Shares []struct {
			ID              string            `json:"id"`
			PublicFilename  string            `json:"public_filename"`
			FormatFilenames map[string]string `json:"format_filenames"`
		} `json:"shares"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	require.Equal(t, []struct {
		ID              string            `json:"id"`
		PublicFilename  string            `json:"public_filename"`
		FormatFilenames map[string]string `json:"format_filenames"`
	}{
		{
			ID:             "file-share",
			PublicFilename: "shadowrocket.conf",
		},
		{
			ID:             "nodes-share",
			PublicFilename: "mobile.txt",
			FormatFilenames: map[string]string{
				"base64":               "mobile.txt",
				"uri-list":             "mobile.txt",
				"mihomo-proxies":       "mobile.yaml",
				"shadowrocket-proxies": "mobile.yaml",
				"sing-box-outbounds":   "mobile.json",
				"json-nodes":           "mobile.json",
			},
		},
	}, result.Shares)
}

func TestHTTPPublicShareReturnsAgePayloadRepeatedly(t *testing.T) {
	ctx := context.Background()
	identity, err := age.GenerateX25519Identity()
	require.NoError(t, err)
	rt := testRuntime(t, app.Config{})
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{Name: "secret", Kind: domain.FileKindStatic, Source: domain.FileSource{Type: "inline", Content: "secret"}}))
	_, err = rt.Service.CreateShare(ctx, domain.ShareCreateRequest{ID: "encrypted", TargetKind: "file", TargetName: "secret", AgeRecipient: identity.Recipient().String()})
	require.NoError(t, err)
	server := httpapi.New(rt)

	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/encrypted", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/age", w.Header().Get("Content-Type"))
	require.Equal(t, "application/octet-stream", w.Header().Get("X-Sandrone-Original-Content-Type"))
	requireInlineHTTPFilename(t, w.Header(), "secret.age")
	reader, err := age.Decrypt(bytes.NewReader(w.Body.Bytes()), identity)
	require.NoError(t, err)
	plain, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Equal(t, "secret", string(plain))

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/encrypted", nil))
	require.Equal(t, http.StatusOK, w.Code)
}

func TestHTTPPublicSharePassesRequestArgs(t *testing.T) {
	ctx := context.Background()
	rt := testRuntime(t, app.Config{})
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{
		Name:   "args.txt",
		Kind:   domain.FileKindStatic,
		Source: domain.FileSource{Type: "inline", Content: "hello"},
		Processors: []domain.ProcessorSpec{{
			Type:  "script",
			Stage: domain.StageFile,
			Params: params(t, map[string]any{
				"source": inlineScriptSource("function main(input) { input.file.content = JSON.stringify(input.args); return input; }"),
				"args":   map[string]string{"name": "default"},
			}),
		}},
	}))
	_, err := rt.Service.CreateShare(ctx, domain.ShareCreateRequest{
		ID: "file-share", TargetKind: "file", TargetName: "args.txt",
		LinkArgs: map[string]string{"name": "shared", "arg.区域&": ""}, LinkArgEnabled: map[string]bool{"arg.区域&": false},
	})
	require.NoError(t, err)
	server := httpapi.New(rt)

	for _, tc := range []struct{ path, want string }{
		{"/s/file-share", `{"name":"shared"}`},
		{"/s/file-share/args.txt?arg.name=&" + url.QueryEscape("arg.arg.区域&") + "=", `{"name":"","arg.区域&":""}`},
		{"/s/file-share?format=json-nodes&arg.name=" + url.QueryEscape(" A&B=旅行 +# "), `{"name":" A&B=旅行 +# "}`},
		{"/s/file-share", `{"name":"shared"}`},
	} {
		w := httptest.NewRecorder()
		server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		require.Equal(t, http.StatusOK, w.Code)
		requireInlineHTTPFilename(t, w.Header(), "args.txt")
		require.JSONEq(t, tc.want, w.Body.String())
	}
}

func TestHTTPFileShareSelectsSubscriptionPerRequest(t *testing.T) {
	ctx := t.Context()
	rt := testRuntime(t, app.Config{})
	for _, name := range []string{"A", "B", "C"} {
		require.NoError(t, rt.Service.PutSubscription(ctx, domain.Subscription{
			Name: name, Type: domain.SubscriptionTypeLocal, Format: "uri-list",
			Content: "ss://aes-128-gcm:fixture@example.com:8388#node-" + name,
		}))
	}
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{
		Name: "client.json", Kind: domain.FileKindSingBox,
		Source: domain.FileSource{Type: "inline", Content: "{}"},
		Config: &domain.FileConfig{Subscriptions: []string{"A"}, Settings: []byte(`{"groups":[],"rules":[],"rule_sets":[]}`)},
	}))
	handler := httpapi.New(rt).Handler()
	created := httptest.NewRecorder()
	handler.ServeHTTP(created, httptest.NewRequest(http.MethodPost, "/v1/shares", bytes.NewBufferString(`{
		"id":"client-share","target_kind":"file","target_name":"client.json","link_args":{"subscription":"B"}
	}`)))
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())

	for _, tc := range []struct{ patch, query, want string }{
		{"", "", "node-B"},
		{`{"link_arg_enabled":{"subscription":false}}`, "", "node-A"},
		{"", "?arg.subscription=C", "node-C"},
		{"", "", "node-A"},
		{`{"link_arg_enabled":{"subscription":true}}`, "", "node-B"},
		{"", "?arg.subscription=", "node-A"},
		{"", "", "node-B"},
	} {
		if tc.patch != "" {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/v1/shares/client-share", bytes.NewBufferString(tc.patch)))
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/client-share/client.json"+tc.query, nil))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var output struct {
			Outbounds []struct {
				Type string `json:"type"`
				Tag  string `json:"tag"`
			} `json:"outbounds"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &output))
		var nodes []string
		for _, outbound := range output.Outbounds {
			if outbound.Type == "shadowsocks" {
				nodes = append(nodes, outbound.Tag)
			}
		}
		require.Equal(t, []string{tc.want}, nodes, "query %q", tc.query)
	}
	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/s/client-share?arg.subscription=missing", nil))
	require.Equal(t, http.StatusNotFound, missing.Code)
}

func TestHTTPPatchShareLinkArgs(t *testing.T) {
	ctx := t.Context()
	rt := testRuntime(t, app.Config{})
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{
		Name: "client", Kind: domain.FileKindStatic, Source: domain.FileSource{Type: "inline", Content: "test"},
	}))
	identity, err := age.GenerateX25519Identity()
	require.NoError(t, err)
	original, err := rt.Service.CreateShare(ctx, domain.ShareCreateRequest{
		ID: "client", Name: "A client", TargetKind: "file", TargetName: "client",
		ContentType: "text/plain", AgeRecipient: identity.Recipient().String(), Meta: map[string]string{"name": "preserve"},
		ValidFrom: time.Now().UTC(), ValidUntil: time.Now().UTC().Add(time.Hour),
	})
	require.NoError(t, err)
	server := httpapi.New(rt)
	patch := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/v1/shares/client", bytes.NewBufferString(body)))
		return w
	}
	_, err = rt.Service.ListShares(ctx)
	require.NoError(t, err)
	for _, tc := range []struct {
		body    string
		args    map[string]string
		enabled map[string]bool
	}{
		{`{"link_args":{"blank":"","profile":" A&B=旅行 +# "},"link_arg_enabled":{"profile":false}}`, map[string]string{"blank": "", "profile": " A&B=旅行 +# "}, map[string]bool{"profile": false}},
		{`{"link_arg_enabled":{"blank":false}}`, map[string]string{"blank": "", "profile": " A&B=旅行 +# "}, map[string]bool{"profile": false, "blank": false}},
		{`{"link_args":{"profile":"changed","added":"new"}}`, map[string]string{"profile": "changed", "added": "new"}, map[string]bool{"profile": false}},
		{`{"link_arg_enabled":{"profile":true}}`, map[string]string{"profile": "changed", "added": "new"}, nil},
		{`{"link_args":{}}`, nil, nil},
	} {
		w := patch(tc.body)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var detail struct {
			Share domain.Share `json:"share"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &detail))
		want := original.Share
		require.False(t, detail.Share.UpdatedAt.Before(want.UpdatedAt))
		want.UpdatedAt = detail.Share.UpdatedAt
		want.LinkArgs = tc.args
		want.LinkArgEnabled = tc.enabled
		require.Equal(t, want, detail.Share)
		list, err := rt.Service.ListShares(ctx)
		require.NoError(t, err)
		require.Equal(t, []domain.Share{want}, list.Shares)
	}
	for _, invalid := range []string{
		`{}`, `{"link_args":null}`, `{"link_args":[]}`, `{"link_args":{" x":""}}`, `{"link_args":{},"target_name":"other"}`,
		`{"link_arg_enabled":{"unknown":false}}`, `{"link_args":{"a":"new"},"link_arg_enabled":{"b":true}}`,
		`{"link_args":{"a":"new"},"link_arg_enabled":{"a":null}}`, `{"link_args":{"a":"new"},"link_arg_enabled":{"a":"false"}}`,
		`{"link_args":{},"link_arg_enabled":null}`, `{"link_args":null,"link_arg_enabled":{}}`,
	} {
		require.Equal(t, http.StatusBadRequest, patch(invalid).Code, invalid)
	}
	unchanged, err := rt.Service.GetShare(ctx, "client")
	require.NoError(t, err)
	require.Empty(t, unchanged.LinkArgs)
	require.Empty(t, unchanged.LinkArgEnabled)
	require.NoError(t, rt.Service.DeleteShare(ctx, "client"))
	require.Equal(t, http.StatusNotFound, patch(`{"link_args":{}}`).Code)
	_, err = rt.Service.GetShare(ctx, "client")
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestHTTPDeleteSharePhysicallyDeletesPublicShare(t *testing.T) {
	ctx := context.Background()
	rt := testRuntime(t, app.Config{})
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{
		Name:   "client",
		Kind:   domain.FileKindStatic,
		Source: domain.FileSource{Type: "inline", Content: "ok: true\n"},
	}))
	_, err := rt.Service.CreateShare(ctx, domain.ShareCreateRequest{ID: "client-share", TargetKind: "file", TargetName: "client"})
	require.NoError(t, err)
	server := httpapi.New(rt)

	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/v1/shares/client-share", nil))
	require.Equal(t, http.StatusOK, w.Code)

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/client-share", nil))
	require.Equal(t, http.StatusNotFound, w.Code)

	_, err = rt.Service.GetShare(ctx, "client-share")
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestPublicShareEndpointDoesNotRequireBearerToken(t *testing.T) {
	ctx := context.Background()
	rt := testRuntime(t, app.Config{HTTP: app.HTTPConfig{Token: "secret"}})
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{
		Name:   "public.json",
		Kind:   domain.FileKindStatic,
		Source: domain.FileSource{Type: "inline", Content: `[{"name":"a"}]`},
	}))
	share, err := rt.Service.CreateShare(ctx, domain.ShareCreateRequest{
		Name:        "snapshot",
		TargetKind:  "file",
		TargetName:  "public.json",
		ContentType: "application/json",
	})
	require.NoError(t, err)
	server := httpapi.New(rt)

	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/s/"+share.ID, nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, "application/json", w.Header().Get("Content-Type"))
	require.Equal(t, `[{"name":"a"}]`, w.Body.String())

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/shares", nil))
	require.Equal(t, http.StatusUnauthorized, w.Code)

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/s/"+share.ID, nil))
	require.Equal(t, http.StatusMethodNotAllowed, w.Code)

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/s/"+share.ID, nil))
	require.Equal(t, http.StatusMethodNotAllowed, w.Code)
}

func requireInlineHTTPFilename(t *testing.T, header http.Header, expected string) {
	t.Helper()
	disposition := header.Get("Content-Disposition")
	require.NotEmpty(t, disposition)
	mediaType, params, err := mime.ParseMediaType(disposition)
	require.NoError(t, err)
	require.Equal(t, "inline", mediaType)
	require.Equal(t, expected, params["filename"])
}
