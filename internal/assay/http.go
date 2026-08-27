package assay

import (
	"encoding/json"
	"net/http"
	"strings"
)

func RegisterHTTP(mux *http.ServeMux, service *Service) {
	mux.HandleFunc("/api/assays", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var rev Revision
		if err := json.NewDecoder(r.Body).Decode(&rev); err != nil {
			writeError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
			return
		}
		created, err := service.Create(r.Context(), rev)
		if err != nil {
			writeError(w, http.StatusBadRequest, "CREATE_FAILED", err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, created)
	})
	mux.HandleFunc("/api/revisions/", func(w http.ResponseWriter, r *http.Request) {
		id, action := splitRevisionPath(strings.TrimPrefix(r.URL.Path, "/api/revisions/"))
		switch {
		case r.Method == http.MethodGet && action == "":
			rev, err := service.store.GetRevision(r.Context(), id)
			if err != nil {
				writeError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
				return
			}
			writeJSON(w, http.StatusOK, rev)
		case r.Method == http.MethodPost && action == ":freeze":
			expected := 0
			_ = json.NewDecoder(r.Body).Decode(&struct {
				ExpectedVersion *int `json:"expected_version"`
			}{ExpectedVersion: &expected})
			rev, err := service.Freeze(r.Context(), id, expected)
			if err != nil {
				writeError(w, http.StatusConflict, "FREEZE_FAILED", err.Error())
				return
			}
			writeJSON(w, http.StatusOK, rev)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func splitRevisionPath(path string) (string, string) {
	if idx := strings.Index(path, "/"); idx >= 0 {
		return path[:idx], path[idx+1:]
	}
	if idx := strings.Index(path, ":"); idx >= 0 {
		return path[:idx], path[idx:]
	}
	return path, ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{
		"code": code, "category": "INPUT", "retryable": false, "message": message,
	}})
}
