package httpapi

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func TestWriteJSONRejectsEncodingFailureBeforeCommittingResponse(t *testing.T) {
	for name, value := range map[string]any{
		"invalid UTF-8 source": sourceResponse{Body: "private-source\xff"},
		"invalid raw JSON":     map[string]jsontext.Value{"private": jsontext.Value(`{"incomplete":`)},
		"nonfinite number":     map[string]any{"value": math.NaN()},
	} {
		t.Run(name, func(t *testing.T) {
			response := httptest.NewRecorder()
			writeJSON(response, http.StatusOK, value)
			require.Equal(t, http.StatusInternalServerError, response.Code)
			require.Equal(t, "application/json", response.Header().Get("Content-Type"))
			require.JSONEq(t, `{"error":{"code":"internal_error","message":"failed to encode JSON response"}}`, response.Body.String())
			require.NotContains(t, response.Body.String(), "private")
		})
	}
}

func TestWriteJSONKeepsSuccessfulStatusAndContent(t *testing.T) {
	response := httptest.NewRecorder()
	writeJSON(response, http.StatusCreated, map[string]any{"name": "配置", "ok": true})
	require.Equal(t, http.StatusCreated, response.Code)
	require.JSONEq(t, `{"name":"配置","ok":true}`, response.Body.String())
}

func TestWriteServiceErrorSanitizesNonAppErrors(t *testing.T) {
	t.Run("not exist returns sanitized 404 envelope", func(t *testing.T) {
		response := httptest.NewRecorder()
		writeServiceError(response, fmt.Errorf("open /srv/sandrone-host/data/shares/sh_secret.json: %w", os.ErrNotExist))
		require.Equal(t, http.StatusNotFound, response.Code)
		require.JSONEq(t, `{"error":{"code":"file_input_not_found","message":"requested resource was not found"}}`, response.Body.String())
		require.NotContains(t, response.Body.String(), "/srv/sandrone-host")
		require.NotContains(t, response.Body.String(), "sh_secret.json")
	})

	t.Run("unknown internal error hides sensitive details", func(t *testing.T) {
		response := httptest.NewRecorder()
		writeServiceError(response, errors.New("open /srv/sandrone-host/data/secret.json: postgres://user:pass@db.internal/prod"))
		require.Equal(t, http.StatusInternalServerError, response.Code)
		require.JSONEq(t, `{"error":{"code":"internal_error","message":"internal server error"}}`, response.Body.String())
		require.NotContains(t, response.Body.String(), "/srv/sandrone-host")
		require.NotContains(t, response.Body.String(), "postgres://")
		require.NotContains(t, response.Body.String(), "pass")
	})

	t.Run("AppError keeps code and message without cause", func(t *testing.T) {
		response := httptest.NewRecorder()
		err := domain.WrapError(domain.CodeInvalidArgument, "invalid resource name", errors.New("secret-cause"))
		writeServiceError(response, err)
		require.Equal(t, http.StatusBadRequest, response.Code)
		require.JSONEq(t, `{"error":{"code":"invalid_argument","message":"invalid resource name"}}`, response.Body.String())
		require.NotContains(t, response.Body.String(), "secret-cause")
	})

	t.Run("explicit writeError preserves handler validation message", func(t *testing.T) {
		response := httptest.NewRecorder()
		writeError(response, errBackupExportFailed, http.StatusInternalServerError)
		require.Equal(t, http.StatusInternalServerError, response.Code)
		require.JSONEq(t, `{"error":{"code":"internal_error","message":"backup export failed"}}`, response.Body.String())
	})
}
