package main

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"

	"aquatic-genetic-target-evidence-vault/internal/analysis"
	"aquatic-genetic-target-evidence-vault/internal/assay"
	"aquatic-genetic-target-evidence-vault/internal/curve"
	"aquatic-genetic-target-evidence-vault/internal/evidence"
	"aquatic-genetic-target-evidence-vault/internal/ingest"
	"aquatic-genetic-target-evidence-vault/internal/workflow"
)

//go:embed static/*
var staticFiles embed.FS

type appState struct {
	assays  *assay.Service
	jobs    *workflow.JobManager
	merger  ingest.Merger
	store   *evidence.SQLiteStore
	analyze *analysis.Service
}

func NewHandler() http.Handler {
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "vault.db"
	}
	store, err := evidence.OpenSQLite(contextOrBackground(), dbPath)
	if err != nil {
		log.Printf("sqlite unavailable, using volatile stores: %v", err)
		mem := assay.NewMemoryStore()
		return newHandler(appState{assays: assay.NewService(mem), jobs: workflow.NewJobManager(), merger: ingest.NewMemoryMerger()})
	}
	state := appState{
		assays:  assay.NewService(store),
		jobs:    workflow.NewJobManager(),
		merger:  store,
		store:   store,
		analyze: analysis.NewService(store),
	}
	return newHandler(state)
}

func newHandler(state appState) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", state.health)
	mux.HandleFunc("/api/assays", state.assaysRoot)
	mux.HandleFunc("/api/revisions/", state.revisions)
	mux.HandleFunc("/api/jobs/", state.jobsRoot)
	sub, _ := fs.Sub(staticFiles, "static")
	mux.Handle("/", http.FileServer(http.FS(sub)))
	return mux
}

func contextOrBackground() context.Context {
	return context.Background()
}

func (s appState) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service":    "aquatic-genetic-target-evidence-vault",
		"status":     "ok",
		"components": []string{"assay", "ingest", "curve", "adjudicate", "workflow", "evidence"},
	})
}

func (s appState) assaysRoot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var rev assay.Revision
	if err := json.NewDecoder(r.Body).Decode(&rev); err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	created, err := s.assays.Create(r.Context(), rev)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "CREATE_FAILED", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s appState) revisions(w http.ResponseWriter, r *http.Request) {
	id, action := splitRevisionPath(strings.TrimPrefix(r.URL.Path, "/api/revisions/"))
	switch {
	case r.Method == http.MethodGet && action == "":
		rev, err := s.assays.Get(r.Context(), id)
		if err != nil {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rev)
	case r.Method == http.MethodPut && action == "/draft":
		var req struct {
			ExpectedVersion int            `json:"expected_version"`
			Revision        assay.Revision `json:"revision"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeAPIError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
			return
		}
		rev, err := s.assays.UpdateDraft(r.Context(), id, req.ExpectedVersion, req.Revision)
		if err != nil {
			writeAPIError(w, http.StatusConflict, "DRAFT_UPDATE_FAILED", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rev)
	case r.Method == http.MethodPost && action == ":freeze":
		var req struct {
			ExpectedVersion int `json:"expected_version"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		rev, err := s.assays.Freeze(r.Context(), id, req.ExpectedVersion)
		if err != nil {
			writeAPIError(w, http.StatusConflict, "FREEZE_FAILED", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, rev)
	case r.Method == http.MethodPost && action == ":start-ingest":
		s.transition(w, r, id, s.assays.StartIngest)
	case r.Method == http.MethodPost && action == ":finish-ingest":
		s.transition(w, r, id, s.assays.FinishIngest)
	case r.Method == http.MethodPost && action == "/fluorescence:batch":
		s.batch(w, r)
	case r.Method == http.MethodPost && action == ":analyze":
		var req struct {
			ExpectedVersion int `json:"expected_version"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		job, err := s.jobs.Analyze(r.Context(), id, req.ExpectedVersion, nowUTC())
		if err != nil {
			writeAPIError(w, http.StatusConflict, "JOB_REJECTED", err.Error())
			return
		}
		if s.analyze != nil {
			go func() {
				job.Status = workflow.JobCompleted
				job.Progress = 100
				s.jobs.Save(job)
				_, _, err := s.analyze.Run(contextOrBackground(), id, req.ExpectedVersion)
				if err != nil {
					job.Status = workflow.JobFailed
					s.jobs.Save(job)
					_ = s.store.SaveJob(contextOrBackground(), job, err.Error())
					return
				}
				_ = s.store.SaveJob(contextOrBackground(), job, "")
			}()
			_ = s.store.SaveJob(r.Context(), job, "")
		}
		writeJSON(w, http.StatusAccepted, job)
	case r.Method == http.MethodPost && action == ":cancel":
		s.transition(w, r, id, s.assays.Cancel)
	case r.Method == http.MethodGet && action == "/curves":
		if s.store == nil {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "persistent results are unavailable")
			return
		}
		curves, err := s.store.GetCurves(r.Context(), id)
		if err != nil {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, curves)
	case r.Method == http.MethodGet && action == "/quality":
		if s.store == nil {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "persistent results are unavailable")
			return
		}
		quality, err := s.store.GetQuality(r.Context(), id)
		if err != nil {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, quality)
	case r.Method == http.MethodGet && action == "/calls":
		if s.store == nil {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "persistent results are unavailable")
			return
		}
		calls, err := s.store.GetCalls(r.Context(), id)
		if err != nil {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, calls)
	case r.Method == http.MethodGet && action == "/evidence":
		if s.store == nil {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "persistent evidence is unavailable")
			return
		}
		archive, err := s.store.GetArchive(r.Context(), id)
		if err != nil {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Evidence-SHA256", archive.SHA256)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(archive.Blob)
	case r.Method == http.MethodPost && action == ":replay":
		if s.store == nil {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "persistent evidence is unavailable")
			return
		}
		archive, err := s.store.GetArchive(r.Context(), id)
		if err != nil {
			writeAPIError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
			return
		}
		result, err := evidence.Replay(r.Context(), s.store, archive)
		if err != nil {
			writeAPIError(w, http.StatusConflict, "REPLAY_FAILED", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, result)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (s appState) transition(w http.ResponseWriter, r *http.Request, id string, fn func(context.Context, string, int) (assay.Revision, error)) {
	var req struct {
		ExpectedVersion int `json:"expected_version"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	rev, err := fn(r.Context(), id, req.ExpectedVersion)
	if err != nil {
		writeAPIError(w, http.StatusConflict, "STATE_REJECTED", err.Error())
		return
	}
	if s.store != nil {
		_ = s.store.AppendEvent(r.Context(), id, "", string(rev.Status), rev.Version, string(rev.Status), nowUTC())
	}
	writeJSON(w, http.StatusOK, rev)
}

func (s appState) batch(w http.ResponseWriter, r *http.Request) {
	var raw []ingest.RawReading
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_JSON", err.Error())
		return
	}
	revisionID := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/revisions/"), "/fluorescence:batch")
	rev, err := s.assays.Get(r.Context(), revisionID)
	if err != nil {
		writeAPIError(w, http.StatusNotFound, "NOT_FOUND", err.Error())
		return
	}
	boundary := ingest.Boundary{KnownWells: assay.IndexLayout(rev).KnownWells(), MaxCycle: rev.Criteria.MaxCycle, MaxSignal: curve.MustFixed("999999.000000")}
	readings := make([]ingest.Reading, 0, len(raw))
	stats := ingest.BatchStats{}
	for _, item := range raw {
		reading, code, err := ingest.Normalize(item, boundary)
		if err != nil {
			stats.Rejected++
			stats.Items = append(stats.Items, ingest.ItemResult{Key: reading.Key, Code: code, Status: "REJECTED"})
			continue
		}
		readings = append(readings, reading)
	}
	merged, _ := s.merger.MergeBatch(r.Context(), readings)
	stats.Accepted += merged.Accepted
	stats.Duplicate += merged.Duplicate
	stats.Conflicted += merged.Conflicted
	stats.Items = append(stats.Items, merged.Items...)
	writeJSON(w, http.StatusOK, stats)
}

func (s appState) jobsRoot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/jobs/")
	job, ok := s.jobs.Get(r.Context(), strings.TrimPrefix(id, "job-"))
	if !ok {
		writeAPIError(w, http.StatusNotFound, "NOT_FOUND", "job not found")
		return
	}
	writeJSON(w, http.StatusOK, job)
}
