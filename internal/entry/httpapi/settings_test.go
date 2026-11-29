package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/app"
	"github.com/kuuvahki-labs/sandrone/internal/domain"
	"github.com/kuuvahki-labs/sandrone/internal/entry/httpapi"
	projectsettings "github.com/kuuvahki-labs/sandrone/internal/settings"
)

func TestSettingsEndpointPersistsSettings(t *testing.T) {
	rt := testRuntime(t, app.Config{})
	server := httpapi.New(rt)

	update := settingsUpdate()
	update.HTTP.Listen = "127.0.0.1:2237"
	update.Appearance.ThemeMode = "light"
	update.Subscriptions.AutoLoadTraffic = true
	update.Subscriptions.IgnoredWarnings = []domain.IgnoredWarning{{
		Code:   "parse_unknown_field",
		Field:  "uri.query.mode",
		Source: "uri-list",
	}}
	update.ScriptDefaults.TimeoutMS = 3500
	update.ScheduledRefresh = domain.ScheduledRefreshSettings{
		Enabled:  true,
		Schedule: "@daily",
		Targets:  []domain.ScheduledRefreshTarget{{Kind: "file", Name: "missing.yaml"}},
	}
	put := httptest.NewRecorder()
	server.Handler().ServeHTTP(put, httptest.NewRequest(http.MethodPut, "/v1/settings", jsonBody(t, update)))
	require.Equal(t, http.StatusOK, put.Code)

	get := httptest.NewRecorder()
	server.Handler().ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/v1/settings", nil))
	require.Equal(t, http.StatusOK, get.Code)

	var snapshot domain.SettingsSnapshot
	require.NoError(t, json.Unmarshal(get.Body.Bytes(), &snapshot))
	require.Equal(t, "127.0.0.1:2237", snapshot.Settings.HTTP.Listen)
	require.Equal(t, "light", snapshot.Effective.Appearance.ThemeMode)
	require.True(t, snapshot.Effective.Subscriptions.AutoLoadTraffic)
	require.Equal(t, update.Subscriptions.IgnoredWarnings, snapshot.Effective.Subscriptions.IgnoredWarnings)
	require.Equal(t, 3500, snapshot.Effective.ScriptDefaults.TimeoutMS)
	require.Equal(t, update.ScheduledRefresh, snapshot.Effective.ScheduledRefresh)
	require.Contains(t, snapshot.RestartRequired, "http.listen")

	body, err := os.ReadFile(filepath.Join(rt.Config.DataDir, "settings.json"))
	require.NoError(t, err)
	var persisted domain.Settings
	require.NoError(t, json.Unmarshal(body, &persisted))
	require.Equal(t, update.ScheduledRefresh, persisted.ScheduledRefresh)
	require.Equal(t, update.Subscriptions.IgnoredWarnings, persisted.Subscriptions.IgnoredWarnings)
}

func TestSettingsEndpointIgnoresUnknownField(t *testing.T) {
	rt := testRuntime(t, app.Config{})
	server := httpapi.New(rt)

	body, err := json.Marshal(settingsUpdate())
	require.NoError(t, err)
	body = bytes.Replace(body, []byte(`"schema_version":1`), []byte(`"schema_version":1,"future":true`), 1)
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/v1/settings", bytes.NewReader(body)))
	require.Equal(t, http.StatusOK, response.Code)
	stored, err := os.ReadFile(filepath.Join(rt.Config.DataDir, "settings.json"))
	require.NoError(t, err)
	require.NotContains(t, string(stored), `"future"`)
}

func TestSettingsEndpointCannotChangeOrDiscloseStartupToken(t *testing.T) {
	rt := testRuntime(t, app.Config{HTTP: app.HTTPConfig{Token: "active-secret"}})
	server := httpapi.New(rt)

	update := struct {
		domain.SettingsUpdate
		HTTP struct {
			Listen        string `json:"listen"`
			Token         string `json:"token"`
			TokenRequired bool   `json:"token_required"`
		} `json:"http"`
	}{SettingsUpdate: settingsUpdate()}
	update.HTTP.Listen = update.SettingsUpdate.HTTP.Listen
	update.HTTP.Token = "next-start-secret"
	request := httptest.NewRequest(http.MethodPut, "/v1/settings", jsonBody(t, update))
	request.Header.Set("Authorization", "Bearer active-secret")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	require.Equal(t, http.StatusOK, response.Code)
	require.NotContains(t, response.Body.String(), "active-secret")
	require.NotContains(t, response.Body.String(), "next-start-secret")
	persisted, err := os.ReadFile(filepath.Join(rt.Config.DataDir, "settings.json"))
	require.NoError(t, err)
	require.NotContains(t, string(persisted), "active-secret")
	require.NotContains(t, string(persisted), "next-start-secret")

	request = httptest.NewRequest(http.MethodGet, "/v1/settings", nil)
	request.Header.Set("Authorization", "Bearer next-start-secret")
	response = httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	require.Equal(t, http.StatusUnauthorized, response.Code)

	response = httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/settings", nil))
	require.Equal(t, http.StatusUnauthorized, response.Code)

	request = httptest.NewRequest(http.MethodGet, "/v1/settings", nil)
	request.Header.Set("Authorization", "Bearer active-secret")
	response = httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	require.Equal(t, http.StatusOK, response.Code)
}

func TestScheduledRefreshStatusEndpointUsesAuthenticationAndStableShape(t *testing.T) {
	rt := testRuntime(t, app.Config{HTTP: app.HTTPConfig{Token: "active-secret"}})
	server := httpapi.New(rt)

	unauthorized := httptest.NewRecorder()
	server.Handler().ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/v1/settings/scheduled-refresh-status", nil))
	require.Equal(t, http.StatusUnauthorized, unauthorized.Code)

	request := httptest.NewRequest(http.MethodGet, "/v1/settings/scheduled-refresh-status", nil)
	request.Header.Set("Authorization", "Bearer active-secret")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	require.Equal(t, http.StatusOK, response.Code)
	var status domain.ScheduledRefreshStatus
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &status))
	require.False(t, status.Enabled)
	require.False(t, status.Running)
	require.Zero(t, status.LastSuccessCount)
	require.Zero(t, status.LastFailureCount)
	require.Zero(t, status.SkippedCount)
}

func TestScheduledRefreshRunEndpointAcceptsCurrentConfiguration(t *testing.T) {
	rt := testRuntime(t, app.Config{})
	server := httpapi.New(rt)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		rt.Service.RunScheduledRefresh(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	update := settingsUpdate()
	update.ScheduledRefresh = domain.ScheduledRefreshSettings{
		Enabled: true, Schedule: "@daily",
		Targets: []domain.ScheduledRefreshTarget{{Kind: "file", Name: "missing.yaml"}},
	}
	put := httptest.NewRecorder()
	server.Handler().ServeHTTP(put, httptest.NewRequest(http.MethodPut, "/v1/settings", jsonBody(t, update)))
	require.Equal(t, http.StatusOK, put.Code)

	run := httptest.NewRecorder()
	server.Handler().ServeHTTP(run, httptest.NewRequest(http.MethodPost, "/v1/settings/scheduled-refresh/run", nil))
	require.Equal(t, http.StatusAccepted, run.Code)
	require.JSONEq(t, `{"accepted":true}`, run.Body.String())
	require.Eventually(t, func() bool {
		status := rt.Service.ScheduledRefreshStatus(t.Context())
		return !status.Running && status.LastFailureCount == 1
	}, time.Second, 10*time.Millisecond)
}

func TestScheduledRefreshRunEndpointRejectsUnavailableScheduler(t *testing.T) {
	cfg := app.Config{DataDir: t.TempDir()}
	rt, err := app.NewRuntimeContext(t.Context(), cfg, nil, app.WithSchedulerEnabled(false))
	require.NoError(t, err)
	server := httpapi.New(rt)

	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/v1/settings/scheduled-refresh/run", nil))
	require.Equal(t, http.StatusServiceUnavailable, response.Code)
	require.JSONEq(t, `{
		"error": {
			"code": "not_implemented",
			"message": "scheduled refresh is not available"
		}
	}`, response.Body.String())
}

func TestSettingsEndpointExcludesOverriddenStartupPathsFromRestartRequired(t *testing.T) {
	rt := testRuntime(t, app.Config{HTTP: app.HTTPConfig{Listen: "127.0.0.1:3237"}})
	server := httpapi.New(rt)
	update := settingsUpdate()
	update.HTTP.Listen = "127.0.0.1:2237"

	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/v1/settings", jsonBody(t, update)))
	require.Equal(t, http.StatusOK, response.Code)

	var snapshot domain.SettingsSnapshot
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &snapshot))
	require.Equal(t, "programmatic", snapshot.Overrides["http.listen"])
	require.Equal(t, "127.0.0.1:2237", snapshot.Settings.HTTP.Listen)
	require.Equal(t, "127.0.0.1:3237", snapshot.Effective.HTTP.Listen)
	require.NotContains(t, snapshot.RestartRequired, "http.listen")
}

func TestSettingsEndpointLimitsRequestBody(t *testing.T) {
	server := httpapi.New(testRuntime(t, app.Config{}))
	body := &countingSettingsBody{}
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/v1/settings", body))
	require.Equal(t, http.StatusRequestEntityTooLarge, response.Code)
	require.LessOrEqual(t, body.bytesRead, int64((16<<20)+1))
}

func settingsUpdate() domain.SettingsUpdate {
	value := projectsettings.Default()
	return domain.SettingsUpdate{
		SchemaVersion:    value.SchemaVersion,
		HTTP:             value.HTTP,
		MCP:              value.MCP,
		Log:              value.Log,
		RemoteDefaults:   value.RemoteDefaults,
		ProbeDefaults:    value.ProbeDefaults,
		ScriptDefaults:   value.ScriptDefaults,
		CacheDefaults:    value.CacheDefaults,
		Appearance:       value.Appearance,
		Subscriptions:    value.Subscriptions,
		ScheduledRefresh: value.ScheduledRefresh,
	}
}

func jsonBody(t *testing.T, value any) *bytes.Reader {
	t.Helper()
	body, err := json.Marshal(value)
	require.NoError(t, err)
	return bytes.NewReader(body)
}

type countingSettingsBody struct {
	bytesRead int64
}

func (r *countingSettingsBody) Read(body []byte) (int, error) {
	clear(body)
	r.bytesRead += int64(len(body))
	return len(body), nil
}

func (*countingSettingsBody) Close() error {
	return nil
}

var _ io.ReadCloser = (*countingSettingsBody)(nil)
