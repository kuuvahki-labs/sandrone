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
		"args": [{"key":"profile","value":" A&B=旅行 +# ","enabled":false,"comment":"保留说明"},{"key":"blank","value":"","enabled":true},{"key":"arg.literal","value":"/","enabled":true}],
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
	args := domain.Parameters[string]{{Key: "profile", Value: " A&B=旅行 +# ", Enabled: false, Comment: "保留说明"}, {Key: "blank", Value: "", Enabled: true}, {Key: "arg.literal", Value: "/", Enabled: true}}
	require.Equal(t, args, createResult.Share.Args)

	w = httptest.NewRecorder()
	server.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/shares", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), createResult.Share.ID)
	var listResult domain.ShareListResult
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &listResult))
	require.Len(t, listResult.Shares, 1)
	require.Equal(t, args, listResult.Shares[0].Args)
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
	require.Equal(t, args, detailResult.Share.Args)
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
		Args: domain.Parameters[string]{{Key: "name", Value: "shared", Enabled: true}, {Key: "arg.区域&", Value: "", Enabled: false}},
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
		"id":"client-share","target_kind":"file","target_name":"client.json","args":[{"key":"subscription","value":"B","enabled":true}]
	}`)))
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())

	for _, tc := range []struct{ patch, query, want string }{
		{"", "", "node-B"},
		{`{"args":[{"key":"subscription","value":"B","enabled":false}]}`, "", "node-A"},
		{"", "?arg.subscription=C", "node-C"},
		{"", "", "node-A"},
		{`{"args":[{"key":"subscription","value":"B","enabled":true}]}`, "", "node-B"},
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

func TestHTTPPatchShareArgs(t *testing.T) {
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
	for _, args := range []domain.Parameters[string]{
		{{Key: "blank", Value: "", Enabled: true}, {Key: "profile", Value: " A&B=旅行 +# ", Enabled: false, Comment: "第一行\n第二行"}},
		{{Key: "profile", Value: "changed", Enabled: true, Comment: "changed note"}, {Key: "added", Value: "new", Enabled: false}},
		{},
	} {
		body, marshalErr := json.Marshal(domain.ShareArgsPatch{Args: args})
		require.NoError(t, marshalErr)
		w := patch(string(body))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var detail struct {
			Share domain.Share `json:"share"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &detail))
		want := original.Share
		require.False(t, detail.Share.UpdatedAt.Before(want.UpdatedAt))
		want.UpdatedAt = detail.Share.UpdatedAt
		want.Args = args
		if len(args) == 0 {
			want.Args = nil
		}
		require.Equal(t, want, detail.Share)
		list, listErr := rt.Service.ListShares(ctx)
		require.NoError(t, listErr)
		require.Equal(t, []domain.Share{want}, list.Shares)
	}
	for _, invalid := range []string{
		`{}`, `{"args":null}`, `{"args":{}}`,
		`{"args":[{"key":" x","value":"","enabled":true}]}`,
		`{"args":[{"key":"x","value":"1","enabled":true},{"key":"x","value":"2","enabled":false}]}`,
		`{"args":[{"key":"x","value":"1","enabled":null}]}`,
		`{"args":[{"key":"x","value":"1","enabled":"false"}]}`,
		`{"args":[{"key":"x","enabled":true}]}`,
		`{"args":[{"key":"x","value":null,"enabled":true}]}`,
		`{"args":[],"target_name":"../other"}`,
		`{"link_args":{}}`, `{"link_arg_enabled":{"x":false}}`,
	} {
		require.Equal(t, http.StatusBadRequest, patch(invalid).Code, invalid)
	}
	unchanged, err := rt.Service.GetShare(ctx, "client")
	require.NoError(t, err)
	require.Empty(t, unchanged.Args)
	require.NoError(t, rt.Service.DeleteShare(ctx, "client"))
	require.Equal(t, http.StatusNotFound, patch(`{"args":[]}`).Code)
	_, err = rt.Service.GetShare(ctx, "client")
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestHTTPPatchShareDetails(t *testing.T) {
	ctx := t.Context()
	rt := testRuntime(t, app.Config{})
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{
		Name: "client", Kind: domain.FileKindStatic, Source: domain.FileSource{Type: "inline", Content: "original"},
	}))
	require.NoError(t, rt.Service.PutSubscription(ctx, domain.Subscription{
		Name: "nodes", Type: domain.SubscriptionTypeLocal, Format: "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node-a",
	}))
	original, err := rt.Service.CreateShare(ctx, domain.ShareCreateRequest{
		ID: "client", Name: "original", TargetKind: "file", TargetName: "client",
		Meta: map[string]string{"tag": "mobile", "description": "preserved"},
	})
	require.NoError(t, err)
	identity, err := age.GenerateX25519Identity()
	require.NoError(t, err)
	handler := httpapi.New(rt).Handler()
	patch := func(body []byte) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/v1/shares/client", bytes.NewReader(body)))
		return w
	}
	request := domain.SharePatch{
		Name: new("updated"), TargetKind: new("subscription"), TargetName: new("nodes"), TargetFormat: new("mihomo-proxies"),
		ContentType: new("text/plain"), AgeRecipient: new(identity.Recipient().String()),
		ValidFrom:  new(time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)),
		ValidUntil: new(time.Now().UTC().Add(time.Hour).Format(time.RFC3339)),
		Args:       domain.Parameters[string]{{Key: "profile", Value: "home", Enabled: false, Comment: "preserved note"}},
	}
	body, err := json.Marshal(request)
	require.NoError(t, err)
	w := patch(body)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var updated struct {
		Share struct {
			domain.Share
			PublicFilename  string            `json:"public_filename"`
			FormatFilenames map[string]string `json:"format_filenames"`
		} `json:"share"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &updated))
	require.Equal(t, original.CreatedAt, updated.Share.CreatedAt)
	require.Equal(t, original.Meta, updated.Share.Meta)
	require.Equal(t, request.Args, updated.Share.Args)
	require.Equal(t, "nodes", updated.Share.TargetName)
	require.Equal(t, "subscription", updated.Share.TargetKind)
	require.Equal(t, "mihomo-proxies", updated.Share.TargetFormat)
	require.Equal(t, "text/plain", updated.Share.ContentType)
	require.Equal(t, "updated.yaml.age", updated.Share.PublicFilename)
	require.Equal(t, "updated.txt.age", updated.Share.FormatFilenames["base64"])
	require.Equal(t, *request.ValidFrom, updated.Share.ValidFrom.Format(time.RFC3339))
	require.Equal(t, *request.ValidUntil, updated.Share.ValidUntil.Format(time.RFC3339))
	get := httptest.NewRecorder()
	handler.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/v1/shares/client", nil))
	require.Equal(t, http.StatusOK, get.Code)
	require.JSONEq(t, w.Body.String(), get.Body.String())
	public := httptest.NewRecorder()
	handler.ServeHTTP(public, httptest.NewRequest(http.MethodGet, "/s/client/updated.yaml.age?format=mihomo-proxies", nil))
	require.Equal(t, http.StatusOK, public.Code, public.Body.String())
	require.Equal(t, "application/age", public.Header().Get("Content-Type"))
	decrypted, err := age.Decrypt(bytes.NewReader(public.Body.Bytes()), identity)
	require.NoError(t, err)
	plain, err := io.ReadAll(decrypted)
	require.NoError(t, err)
	require.Contains(t, string(plain), "node-a")

	for _, invalid := range []struct {
		body string
		code int
	}{
		{`{"name":"discard","valid_from":"invalid"}`, http.StatusBadRequest},
		{`{"name":"discard","valid_from":"2030-01-02T00:00:00Z","valid_until":"2030-01-01T00:00:00Z"}`, http.StatusBadRequest},
		{`{"name":"discard","age_recipient":"invalid"}`, http.StatusBadRequest},
		{`{"name":"discard","target_kind":"unsupported"}`, http.StatusBadRequest},
		{`{"name":"discard","target_name":"missing"}`, http.StatusNotFound},
		{`{"name":"../discard","args":[]}`, http.StatusBadRequest},
		{`{"name":"discard","args":null}`, http.StatusBadRequest},
		{`{"name":"discard","created_at":"2030-01-01T00:00:00Z"}`, http.StatusBadRequest},
	} {
		w = patch([]byte(invalid.body))
		require.Equal(t, invalid.code, w.Code, w.Body.String())
		stored, err := rt.Service.GetShare(ctx, "client")
		require.NoError(t, err)
		require.Equal(t, updated.Share.Share, *stored)
	}

	body, err = json.Marshal(domain.SharePatch{
		Name: new(""), TargetFormat: new(""), ContentType: new(""), AgeRecipient: new(""),
		ValidFrom: new(""), ValidUntil: new(""), Args: domain.Parameters[string]{},
	})
	require.NoError(t, err)
	w = patch(body)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	updated.Share.Share = domain.Share{}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &updated))
	require.Equal(t, original.CreatedAt, updated.Share.CreatedAt)
	require.Equal(t, original.Meta, updated.Share.Meta)
	require.Empty(t, updated.Share.Name)
	require.Empty(t, updated.Share.Args)
	require.Empty(t, updated.Share.AgeRecipient)
	require.Empty(t, updated.Share.ContentType)
	require.True(t, updated.Share.ValidFrom.IsZero())
	require.True(t, updated.Share.ValidUntil.IsZero())
	require.Equal(t, "base64", updated.Share.TargetFormat)
	require.Equal(t, "nodes.txt", updated.Share.PublicFilename)
	public = httptest.NewRecorder()
	handler.ServeHTTP(public, httptest.NewRequest(http.MethodGet, "/s/client/nodes.txt?format=base64", nil))
	require.Equal(t, http.StatusOK, public.Code, public.Body.String())
	plain, err = base64.StdEncoding.DecodeString(public.Body.String())
	require.NoError(t, err)
	require.Contains(t, string(plain), "node-a")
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

func TestHTTPShareEndpointsExposeTargetTypeAndHandleDeletedTargets(t *testing.T) {
	ctx := t.Context()
	rt := testRuntime(t, app.Config{})
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{
		Name:   "client.json",
		Kind:   domain.FileKindSingBox,
		Source: domain.FileSource{},
		Config: &domain.FileConfig{Settings: []byte(`{"groups":[],"rules":[],"rule_sets":[]}`)},
	}))
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{
		Name:   "mobile.conf",
		Kind:   domain.FileKindShadowrocket,
		Source: domain.FileSource{},
		Config: &domain.FileConfig{Settings: []byte(`{"groups":[],"rules":[],"rule_sets":[]}`)},
	}))
	require.NoError(t, rt.Service.PutFile(ctx, domain.FileSpec{
		Name: "remote.txt",
		Kind: domain.FileKindStatic,
		Source: domain.FileSource{
			Type:   "remote",
			Remote: &domain.RemoteInput{URL: "https://example.invalid/remote.txt"},
		},
	}))
	require.NoError(t, rt.Service.PutSubscription(ctx, domain.Subscription{
		Name:    "local-sub",
		Type:    domain.SubscriptionTypeLocal,
		Format:  "uri-list",
		Content: "ss://aes-128-gcm:secret@example.com:8388#node-a",
	}))
	require.NoError(t, rt.Service.PutSubscription(ctx, domain.Subscription{
		Name: "collection-sub",
		Type: domain.SubscriptionTypeCollection,
		Inputs: []domain.NodeInput{
			{Name: "local-sub", Type: "subscription", Ref: domain.ResourceRef{Kind: "subscription", Name: "local-sub"}},
		},
	}))

	handler := httpapi.New(rt).Handler()

	type shareWire struct {
		ID         string `json:"id"`
		TargetKind string `json:"target_kind"`
		TargetName string `json:"target_name"`
		TargetType string `json:"target_type"`
	}

	createAndAssert := func(id, kind, name, wantType string) {
		body, err := json.Marshal(map[string]any{
			"id":          id,
			"target_kind": kind,
			"target_name": name,
		})
		require.NoError(t, err)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/shares", bytes.NewReader(body)))
		require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		var created struct {
			Share shareWire `json:"share"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &created))
		require.Equal(t, wantType, created.Share.TargetType, id)

		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/shares/"+id, nil))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var fetched struct {
			Share shareWire `json:"share"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &fetched))
		require.Equal(t, wantType, fetched.Share.TargetType, id)
	}

	createAndAssert("s-singbox", "file", "client.json", "sing-box")
	createAndAssert("s-shadowrocket", "file", "mobile.conf", "shadowrocket")
	createAndAssert("s-remote-file", "file", "remote.txt", "remote")
	createAndAssert("s-local-sub", "subscription", "local-sub", "local")
	createAndAssert("s-collection-sub", "subscription", "collection-sub", "collection")

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/v1/shares/s-singbox", bytes.NewBufferString(`{"target_name":"mobile.conf"}`)))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var patched struct {
		Share shareWire `json:"share"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &patched))
	require.Equal(t, "shadowrocket", patched.Share.TargetType)

	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/v1/files/remote.txt", nil))
	require.Equal(t, http.StatusOK, w.Code)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/v1/subscriptions/collection-sub", nil))
	require.Equal(t, http.StatusOK, w.Code)

	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/shares/s-remote-file", nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NotContains(t, w.Body.String(), `"target_type"`)

	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/shares", nil))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var list struct {
		Shares []map[string]any `json:"shares"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	byID := make(map[string]map[string]any, len(list.Shares))
	for _, item := range list.Shares {
		id, _ := item["id"].(string)
		byID[id] = item
	}
	require.Equal(t, "shadowrocket", byID["s-singbox"]["target_type"])
	require.Equal(t, "shadowrocket", byID["s-shadowrocket"]["target_type"])
	require.Equal(t, "local", byID["s-local-sub"]["target_type"])
	_, hasDeletedFileType := byID["s-remote-file"]["target_type"]
	_, hasDeletedSubType := byID["s-collection-sub"]["target_type"]
	require.False(t, hasDeletedFileType)
	require.False(t, hasDeletedSubType)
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
