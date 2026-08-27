package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

func splitRevisionPath(path string) (string, string) {
	if idx := strings.Index(path, "/"); idx >= 0 {
		return path[:idx], path[idx:]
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

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{
		"code": code, "category": "INPUT", "retryable": false, "message": message, "details": map[string]any{},
	}})
}

func nowUTC() time.Time {
	return time.Now().UTC()
}
