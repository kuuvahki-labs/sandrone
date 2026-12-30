package httpapi

import (
	"encoding/json/v2"
	"net/http"

	"github.com/kuuvahki-labs/sandrone/internal/domain"
)

func toShareResponse(share domain.Share, presentation domain.SharePresentation) shareResponse {
	return shareResponse{
		Share:           share,
		TargetType:      presentation.TargetType,
		PublicFilename:  presentation.PublicFilename,
		FormatFilenames: presentation.FormatFilenames,
	}
}

func (s *Server) listShares(w http.ResponseWriter, r *http.Request) {
	result, err := s.rt.Service.ListShares(r.Context())
	if err != nil {
		writeResult(w, nil, err)
		return
	}
	shares := make([]shareResponse, 0, len(result.Shares))
	for _, share := range result.Shares {
		shares = append(shares, toShareResponse(share, result.Presentations[share.ID]))
	}
	writeResult(w, shareListResponse{Shares: shares}, nil)
}

func (s *Server) createShare(w http.ResponseWriter, r *http.Request) {
	var req domain.ShareCreateRequest
	if !decodeJSON(w, r, &req, json.RejectUnknownMembers(true)) {
		return
	}
	for _, candidate := range []struct {
		label string
		name  string
	}{
		{label: "share id", name: req.ID},
		{label: "share name", name: req.Name},
		{label: "share target name", name: req.TargetName},
	} {
		if err := validateOptionalPublicResourceName(candidate.label, candidate.name); err != nil {
			writeError(w, err, http.StatusBadRequest)
			return
		}
	}
	result, err := s.rt.Service.CreateShare(r.Context(), req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"share": toShareResponse(result.Share, result.Presentation),
	})
}

func (s *Server) getShare(w http.ResponseWriter, r *http.Request) {
	id, err := pathResourceName(r.URL.EscapedPath(), "/v1/shares/")
	if err != nil {
		writeError(w, err, http.StatusBadRequest)
		return
	}
	result, err := s.rt.Service.GetShare(r.Context(), id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	presentation := s.rt.Service.PresentShare(r.Context(), *result)
	writeJSON(w, http.StatusOK, map[string]any{
		"share": toShareResponse(*result, presentation),
	})
}

func (s *Server) deleteShare(w http.ResponseWriter, r *http.Request) {
	s.deleteResource(w, r, "/v1/shares/", s.rt.Service.DeleteShare)
}

func (s *Server) updateShare(w http.ResponseWriter, r *http.Request) {
	id, err := pathResourceName(r.URL.EscapedPath(), "/v1/shares/")
	if err != nil {
		writeError(w, err, http.StatusBadRequest)
		return
	}
	var req domain.SharePatch
	if !decodeJSON(w, r, &req, json.RejectUnknownMembers(true)) {
		return
	}
	for _, candidate := range []struct {
		label string
		name  *string
	}{
		{label: "share name", name: req.Name},
		{label: "share target name", name: req.TargetName},
	} {
		if candidate.name != nil {
			if err := validateOptionalPublicResourceName(candidate.label, *candidate.name); err != nil {
				writeError(w, err, http.StatusBadRequest)
				return
			}
		}
	}
	share, err := s.rt.Service.UpdateShare(r.Context(), id, req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	presentation := s.rt.Service.PresentShare(r.Context(), *share)
	writeJSON(w, http.StatusOK, map[string]any{
		"share": toShareResponse(*share, presentation),
	})
}

func (s *Server) publicShare(w http.ResponseWriter, r *http.Request) {
	id, filename, err := publicSharePath(r.URL.EscapedPath())
	if err != nil {
		writeError(w, err, http.StatusBadRequest)
		return
	}
	query := r.URL.Query()
	result, err := s.rt.Service.RenderShare(r.Context(), domain.ShareRenderRequest{
		ID:                id,
		Format:            query.Get("format"),
		PresentedFilename: filename,
		Request: domain.RequestInfo{
			Args: queryArgs(query),
		},
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	for key, value := range result.Headers {
		w.Header().Set(key, value)
	}
	contentType := result.ContentType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	if w.Header().Get("Content-Type") == "" {
		w.Header().Set("Content-Type", contentType)
	}
	status := result.Status
	if status == 0 {
		status = http.StatusOK
	}
	w.WriteHeader(status)
	_, _ = w.Write(result.Body)
}
