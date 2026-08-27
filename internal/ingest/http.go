package ingest

import (
	"encoding/json"
	"net/http"
	"strings"
)

func RegisterHTTP(mux *http.ServeMux, merger Merger, boundary Boundary) {
	mux.HandleFunc("/api/revisions/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path == "" {
			return
		}
		if !matchBatchPath(r.URL.Path) {
			return
		}
		var raw []RawReading
		if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
			writeJSON(w, http.StatusBadRequest, BatchStats{Rejected: 1, Items: []ItemResult{{Code: "BAD_JSON", Status: "REJECTED"}}})
			return
		}
		readings := make([]Reading, 0, len(raw))
		stats := BatchStats{}
		for _, item := range raw {
			reading, code, err := Normalize(item, boundary)
			if err != nil {
				stats.Rejected++
				stats.Items = append(stats.Items, ItemResult{Key: reading.Key, Code: code, Status: "REJECTED"})
				continue
			}
			readings = append(readings, reading)
		}
		merged, _ := merger.MergeBatch(r.Context(), readings)
		stats.Accepted += merged.Accepted
		stats.Duplicate += merged.Duplicate
		stats.Conflicted += merged.Conflicted
		stats.Items = append(stats.Items, merged.Items...)
		writeJSON(w, http.StatusOK, stats)
	})
}

func matchBatchPath(path string) bool {
	return strings.HasPrefix(path, "/api/revisions/") && strings.HasSuffix(path, "/fluorescence:batch")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
