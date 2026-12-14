package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

var errBackupExportFailed = errors.New("backup export failed")

func (s *Server) getBackup(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	result, err := s.rt.Service.ExportBackup(r.Context())
	if err != nil {
		writeError(w, errBackupExportFailed, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename="+strconv.Quote(result.Filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(result.Body)
}

func (s *Server) restoreBackup(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	body, ok := readBackupBody(w, r)
	if !ok {
		return
	}
	if err := s.rt.Service.RestoreBackup(r.Context(), body); err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) backupSignature(host, expires string) string {
	mac := hmac.New(sha256.New, []byte(s.backupKey))
	_, _ = io.WriteString(mac, "sandrone-backup\n"+host+"\n"+expires)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Server) createBackupLink(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	expires := strconv.FormatInt(time.Now().Add(5*time.Minute).Unix(), 10)
	writeJSON(w, http.StatusOK, map[string]string{"ticket": expires + "." + s.backupSignature(r.Host, expires)})
}

func (s *Server) redeemBackupLink(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128))
	expires, signature, ok := strings.Cut(string(body), ".")
	deadline, parseErr := strconv.ParseInt(expires, 10, 64)
	if err != nil || !ok || parseErr != nil || deadline <= time.Now().Unix() ||
		!hmac.Equal([]byte(signature), []byte(s.backupSignature(r.Host, expires))) {
		writeError(w, domain.NewError(domain.CodeInvalidArgument, "invalid or expired backup link"), http.StatusUnauthorized)
		return
	}
	s.getBackup(w, r)
}
