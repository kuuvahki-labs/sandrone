package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/app"
	"github.com/kuuvahki-labs/sandrone/internal/entry/httpapi"
	"github.com/kuuvahki-labs/sandrone/internal/service"
	"github.com/kuuvahki-labs/sandrone/internal/store"
)

func TestMissingResourcesReturnSanitizedNotFoundWithoutHostPaths(t *testing.T) {
	secretHostDir := filepath.Join(t.TempDir(), "secret-openwrt-host-dir", "data")
	require.NoError(t, os.MkdirAll(secretHostDir, 0o755))

	rt, err := app.NewRuntime(app.Config{DataDir: secretHostDir}, nil)
	require.NoError(t, err)
	handler := httpapi.New(rt).Handler()

	paths := []string{
		"/s/sh_missing",
		"/v1/shares/sh_missing",
		"/v1/files/missing-file",
		"/v1/files/missing-file?mode=spec",
		"/v1/files/missing-file?mode=source",
		"/v1/subscriptions/missing-sub",
	}
	for _, reqPath := range paths {
		t.Run(reqPath, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, reqPath, nil))
			require.Equal(t, http.StatusNotFound, w.Code)
			require.JSONEq(t, `{"error":{"code":"file_input_not_found","message":"requested resource was not found"}}`, w.Body.String())
			require.NotContains(t, w.Body.String(), secretHostDir)
			require.NotContains(t, w.Body.String(), "secret-openwrt-host-dir")
			require.NotContains(t, w.Body.String(), ".json")
		})
	}
}

func TestUnexpectedStoreErrorsReturnSanitizedInternalError(t *testing.T) {
	sensitiveErr := errors.New("open /root/openwrt/sandrone/data/shares/sh_secret.json: credential=top-secret-token permission denied")
	baseStore := store.NewFSStore(afero.NewMemMapFs())
	rt := testRuntime(t, app.Config{})
	rt.Service = service.New(
		service.WithStore(&failingReadStore{Store: baseStore, err: sensitiveErr}),
		service.WithLogger(rt.Logger),
	)
	handler := httpapi.New(rt).Handler()

	paths := []string{
		"/s/sh_secret",
		"/v1/shares/sh_secret",
		"/v1/files/secret-file?mode=spec",
		"/v1/subscriptions/secret-sub",
	}
	for _, reqPath := range paths {
		t.Run(reqPath, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, reqPath, nil))
			require.Equal(t, http.StatusInternalServerError, w.Code)
			require.JSONEq(t, `{"error":{"code":"internal_error","message":"internal server error"}}`, w.Body.String())
			require.NotContains(t, w.Body.String(), "/root/openwrt")
			require.NotContains(t, w.Body.String(), "top-secret-token")
			require.NotContains(t, w.Body.String(), ".json")
		})
	}
}

type failingReadStore struct {
	store.Store
	err error
}

func (s *failingReadStore) Read(context.Context, string) ([]byte, error) {
	return nil, s.err
}
