package evidence

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"aquatic-genetic-target-evidence-vault/internal/assay"
	"aquatic-genetic-target-evidence-vault/internal/curve"
	"aquatic-genetic-target-evidence-vault/internal/ingest"
	"aquatic-genetic-target-evidence-vault/internal/workflow"

	_ "modernc.org/sqlite"
)

type SQLiteStore struct {
	db *sql.DB
}

type sqlTx struct {
	tx *sql.Tx
}

func OpenSQLite(ctx context.Context, path string) (*SQLiteStore, error) {
	if path == "" {
		path = "evidence-vault.db"
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	store := &SQLiteStore{db: db}
	if err := store.configure(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := store.Migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *SQLiteStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *SQLiteStore) configure(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `PRAGMA foreign_keys = ON`); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx, `PRAGMA busy_timeout = 5000`); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `PRAGMA journal_mode = WAL`)
	return err
}

func (s *SQLiteStore) Exec(ctx context.Context, statement string) error {
	_, err := s.db.ExecContext(ctx, statement)
	return err
}

func (s *SQLiteStore) Transact(ctx context.Context, fn func(Transaction) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(sqlTx{tx: tx}); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (t sqlTx) Exec(ctx context.Context, statement string, args ...any) error {
	_, err := t.tx.ExecContext(ctx, statement, args...)
	return err
}

func (s *SQLiteStore) Migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS assay_revisions (
	id TEXT PRIMARY KEY,
	target TEXT NOT NULL,
	status TEXT NOT NULL,
	version INTEGER NOT NULL,
	plan_hash TEXT NOT NULL DEFAULT '',
	algorithm_version TEXT NOT NULL,
	document_json BLOB NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	sealed_at TEXT
);
CREATE TABLE IF NOT EXISTS idempotency_records (
	scope TEXT NOT NULL,
	endpoint TEXT NOT NULL,
	idempotency_key TEXT NOT NULL,
	request_hash TEXT NOT NULL,
	response_json BLOB NOT NULL,
	status_code INTEGER NOT NULL,
	revision_id TEXT,
	created_at TEXT NOT NULL,
	PRIMARY KEY(scope, endpoint, idempotency_key)
);
CREATE TABLE IF NOT EXISTS fluorescence_variants (
	revision_id TEXT NOT NULL,
	instrument_run TEXT NOT NULL,
	well TEXT NOT NULL,
	cycle INTEGER NOT NULL,
	channel TEXT NOT NULL,
	payload_hash TEXT NOT NULL,
	fluorescence TEXT NOT NULL,
	status TEXT NOT NULL,
	code TEXT NOT NULL,
	duplicate_count INTEGER NOT NULL,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL,
	PRIMARY KEY(revision_id, instrument_run, well, cycle, channel, payload_hash)
);
CREATE INDEX IF NOT EXISTS fluorescence_key_idx ON fluorescence_variants(revision_id, instrument_run, well, cycle, channel);
CREATE TABLE IF NOT EXISTS analysis_jobs (
	revision_id TEXT PRIMARY KEY,
	job_id TEXT NOT NULL UNIQUE,
	version INTEGER NOT NULL,
	status TEXT NOT NULL,
	progress INTEGER NOT NULL,
	attempt INTEGER NOT NULL,
	lease_until TEXT NOT NULL,
	deadline TEXT NOT NULL,
	error_code TEXT NOT NULL DEFAULT '',
	updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS state_events (
	revision_id TEXT NOT NULL,
	seq INTEGER NOT NULL,
	from_status TEXT NOT NULL,
	to_status TEXT NOT NULL,
	version INTEGER NOT NULL,
	reason TEXT NOT NULL,
	occurred_at TEXT NOT NULL,
	PRIMARY KEY(revision_id, seq)
);
CREATE TABLE IF NOT EXISTS evidence_archives (
	revision_id TEXT PRIMARY KEY,
	manifest_version TEXT NOT NULL,
	blob BLOB NOT NULL,
	sha256 TEXT NOT NULL,
	length INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS curve_results (
	revision_id TEXT NOT NULL,
	well TEXT NOT NULL,
	document_json BLOB NOT NULL,
	PRIMARY KEY(revision_id, well)
);
CREATE TABLE IF NOT EXISTS standard_curve_results (
	revision_id TEXT PRIMARY KEY,
	document_json BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS quality_results (
	revision_id TEXT PRIMARY KEY,
	document_json BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS sample_calls (
	revision_id TEXT NOT NULL,
	sample_id TEXT NOT NULL,
	document_json BLOB NOT NULL,
	PRIMARY KEY(revision_id, sample_id)
);`)
	return err
}

func (s *SQLiteStore) CreateRevision(ctx context.Context, r assay.Revision) (assay.Revision, error) {
	if r.ID == "" {
		id, err := s.nextRevisionID(ctx)
		if err != nil {
			return assay.Revision{}, err
		}
		r.ID = id
	}
	if r.Status == "" {
		r.Status = assay.StatusDraft
	}
	if r.Version == 0 {
		r.Version = 1
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	doc, err := json.Marshal(r)
	if err != nil {
		return assay.Revision{}, err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO assay_revisions(id,target,status,version,plan_hash,algorithm_version,document_json,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		r.ID, r.Target, string(r.Status), r.Version, r.PlanHash, r.AlgorithmVersion, doc, now, now)
	if err != nil {
		return assay.Revision{}, err
	}
	_ = s.AppendEvent(ctx, r.ID, "", string(r.Status), r.Version, "REVISION_CREATED", time.Now().UTC())
	return r, nil
}

func (s *SQLiteStore) nextRevisionID(ctx context.Context) (string, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) + 1 FROM assay_revisions`).Scan(&n); err != nil {
		return "", err
	}
	return fmt.Sprintf("rev-%d", n), nil
}

func (s *SQLiteStore) GetRevision(ctx context.Context, id string) (assay.Revision, error) {
	var doc []byte
	err := s.db.QueryRowContext(ctx, `SELECT document_json FROM assay_revisions WHERE id = ?`, id).Scan(&doc)
	if errors.Is(err, sql.ErrNoRows) {
		return assay.Revision{}, errors.New("NOT_FOUND")
	}
	if err != nil {
		return assay.Revision{}, err
	}
	var r assay.Revision
	if err := json.Unmarshal(doc, &r); err != nil {
		return assay.Revision{}, err
	}
	return r, nil
}

func (s *SQLiteStore) SaveRevision(ctx context.Context, r assay.Revision) error {
	doc, err := json.Marshal(r)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := s.db.ExecContext(ctx, `UPDATE assay_revisions SET target=?, status=?, version=?, plan_hash=?, algorithm_version=?, document_json=?, updated_at=? WHERE id=?`,
		r.Target, string(r.Status), r.Version, r.PlanHash, r.AlgorithmVersion, doc, now, r.ID)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err == nil && affected == 0 {
		return errors.New("NOT_FOUND")
	}
	return nil
}

func (s *SQLiteStore) StoreIdempotency(ctx context.Context, record IdempotencyRecord) error {
	body, err := json.Marshal(record.Response)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO idempotency_records(scope,endpoint,idempotency_key,request_hash,response_json,status_code,revision_id,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		record.Scope, record.Endpoint, record.Key, record.RequestHash, body, record.StatusCode, record.RevisionID, record.CreatedAt.UTC().Format(time.RFC3339Nano))
	return err
}

func (s *SQLiteStore) LookupIdempotency(ctx context.Context, scope, endpoint, key string) (IdempotencyRecord, bool, error) {
	var record IdempotencyRecord
	var body []byte
	var created string
	err := s.db.QueryRowContext(ctx, `SELECT scope,endpoint,idempotency_key,request_hash,response_json,status_code,revision_id,created_at FROM idempotency_records WHERE scope=? AND endpoint=? AND idempotency_key=?`,
		scope, endpoint, key).Scan(&record.Scope, &record.Endpoint, &record.Key, &record.RequestHash, &body, &record.StatusCode, &record.RevisionID, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return IdempotencyRecord{}, false, nil
	}
	if err != nil {
		return IdempotencyRecord{}, false, err
	}
	_ = json.Unmarshal(body, &record.Response)
	record.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	return record, true, nil
}

func (s *SQLiteStore) AppendEvent(ctx context.Context, revisionID, from, to string, version int, reason string, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO state_events(revision_id,seq,from_status,to_status,version,reason,occurred_at)
VALUES(?, COALESCE((SELECT max(seq)+1 FROM state_events WHERE revision_id=?), 1), ?, ?, ?, ?, ?)`,
		revisionID, revisionID, from, to, version, reason, at.UTC().Format(time.RFC3339Nano))
	return err
}

func (s *SQLiteStore) ListEvents(ctx context.Context, revisionID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT printf('%06d:%s:%s:%d:%s', seq, from_status, to_status, version, reason) FROM state_events WHERE revision_id=? ORDER BY seq`, revisionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []string
	for rows.Next() {
		var event string
		if err := rows.Scan(&event); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func (s *SQLiteStore) SaveJob(ctx context.Context, job workflow.Job, errCode string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO analysis_jobs(revision_id,job_id,version,status,progress,attempt,lease_until,deadline,error_code,updated_at)
VALUES(?,?,?,?,?,?,?,?,?,?)
ON CONFLICT(revision_id) DO UPDATE SET job_id=excluded.job_id, version=excluded.version, status=excluded.status, progress=excluded.progress, attempt=excluded.attempt, lease_until=excluded.lease_until, deadline=excluded.deadline, error_code=excluded.error_code, updated_at=excluded.updated_at`,
		job.RevisionID, job.ID, job.Version, string(job.Status), job.Progress, job.Attempt, job.LeaseUntil.UTC().Format(time.RFC3339Nano), job.Deadline.UTC().Format(time.RFC3339Nano), errCode, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

func (s *SQLiteStore) GetJob(ctx context.Context, revisionID string) (workflow.Job, string, bool, error) {
	var job workflow.Job
	var status, lease, deadline, errCode string
	err := s.db.QueryRowContext(ctx, `SELECT job_id,revision_id,version,status,progress,attempt,lease_until,deadline,error_code FROM analysis_jobs WHERE revision_id=?`, revisionID).
		Scan(&job.ID, &job.RevisionID, &job.Version, &status, &job.Progress, &job.Attempt, &lease, &deadline, &errCode)
	if errors.Is(err, sql.ErrNoRows) {
		return workflow.Job{}, "", false, nil
	}
	if err != nil {
		return workflow.Job{}, "", false, err
	}
	job.Status = workflow.JobStatus(status)
	job.LeaseUntil, _ = time.Parse(time.RFC3339Nano, lease)
	job.Deadline, _ = time.Parse(time.RFC3339Nano, deadline)
	return job, errCode, true, nil
}

func (s *SQLiteStore) RecoverableJobs(ctx context.Context, now time.Time) ([]workflow.Job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT revision_id FROM analysis_jobs WHERE status=? AND lease_until<=? ORDER BY revision_id`, string(workflow.JobRunning), now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []workflow.Job
	for rows.Next() {
		var revisionID string
		if err := rows.Scan(&revisionID); err != nil {
			return nil, err
		}
		job, _, ok, err := s.GetJob(ctx, revisionID)
		if err != nil {
			return nil, err
		}
		if ok {
			jobs = append(jobs, job)
		}
	}
	return jobs, rows.Err()
}

func (s *SQLiteStore) Seal(ctx context.Context, archive Archive) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	var existing string
	err = tx.QueryRowContext(ctx, `SELECT sha256 FROM evidence_archives WHERE revision_id=?`, archive.RevisionID).Scan(&existing)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = tx.ExecContext(ctx, `INSERT INTO evidence_archives(revision_id,manifest_version,blob,sha256,length,created_at) VALUES(?,?,?,?,?,?)`,
			archive.RevisionID, archive.ManifestVersion, archive.Blob, archive.SHA256, archive.Length, archive.CreatedAt)
	case err == nil && existing == archive.SHA256:
		err = nil
	case err == nil:
		err = errors.New("EVIDENCE_HASH_CONFLICT")
	}
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE assay_revisions SET sealed_at=? WHERE id=? AND sealed_at IS NULL`, archive.CreatedAt, archive.RevisionID); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) GetArchive(ctx context.Context, revisionID string) (Archive, error) {
	var archive Archive
	err := s.db.QueryRowContext(ctx, `SELECT revision_id,manifest_version,blob,sha256,length,created_at FROM evidence_archives WHERE revision_id=?`, revisionID).
		Scan(&archive.RevisionID, &archive.ManifestVersion, &archive.Blob, &archive.SHA256, &archive.Length, &archive.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Archive{}, errors.New("NOT_FOUND")
	}
	return archive, err
}

func (s *SQLiteStore) MergeBatch(ctx context.Context, readings []ingest.Reading) (ingest.BatchStats, error) {
	stats := ingest.BatchStats{}
	err := s.Transact(ctx, func(tx Transaction) error {
		for _, r := range readings {
			item, err := s.mergeOne(ctx, tx.(sqlTx).tx, r)
			if err != nil {
				return err
			}
			stats.Items = append(stats.Items, item)
			switch item.Code {
			case "ACCEPTED":
				stats.Accepted++
			case "DUPLICATE":
				stats.Duplicate++
			case "CONFLICT":
				stats.Conflicted++
			}
		}
		return nil
	})
	return stats, err
}

func (s *SQLiteStore) mergeOne(ctx context.Context, tx *sql.Tx, r ingest.Reading) (ingest.ItemResult, error) {
	rows, err := tx.QueryContext(ctx, `SELECT payload_hash,status FROM fluorescence_variants WHERE revision_id=? AND instrument_run=? AND well=? AND cycle=? AND channel=?`,
		r.Key.RevisionID, r.Key.InstrumentRun, r.Key.Well, r.Key.Cycle, r.Key.Channel)
	if err != nil {
		return ingest.ItemResult{}, err
	}
	defer rows.Close()
	found := false
	matched := false
	for rows.Next() {
		found = true
		var hash, status string
		if err := rows.Scan(&hash, &status); err != nil {
			return ingest.ItemResult{}, err
		}
		if hash == r.PayloadHash {
			matched = true
		}
	}
	if err := rows.Err(); err != nil {
		return ingest.ItemResult{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if !found {
		_, err := tx.ExecContext(ctx, `INSERT INTO fluorescence_variants(revision_id,instrument_run,well,cycle,channel,payload_hash,fluorescence,status,code,duplicate_count,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
			r.Key.RevisionID, r.Key.InstrumentRun, r.Key.Well, r.Key.Cycle, r.Key.Channel, r.PayloadHash, r.Fluorescence.String(), string(ingest.VariantAccepted), "ACCEPTED", 1, now, now)
		return ingest.ItemResult{Key: r.Key, Status: string(ingest.VariantAccepted), Code: "ACCEPTED"}, err
	}
	if matched {
		_, err := tx.ExecContext(ctx, `UPDATE fluorescence_variants SET duplicate_count=duplicate_count+1, updated_at=? WHERE revision_id=? AND instrument_run=? AND well=? AND cycle=? AND channel=? AND payload_hash=?`,
			now, r.Key.RevisionID, r.Key.InstrumentRun, r.Key.Well, r.Key.Cycle, r.Key.Channel, r.PayloadHash)
		return ingest.ItemResult{Key: r.Key, Status: string(ingest.VariantAccepted), Code: "DUPLICATE"}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE fluorescence_variants SET status=?, code=?, updated_at=? WHERE revision_id=? AND instrument_run=? AND well=? AND cycle=? AND channel=?`,
		string(ingest.VariantConflict), "CONFLICT", now, r.Key.RevisionID, r.Key.InstrumentRun, r.Key.Well, r.Key.Cycle, r.Key.Channel); err != nil {
		return ingest.ItemResult{}, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO fluorescence_variants(revision_id,instrument_run,well,cycle,channel,payload_hash,fluorescence,status,code,duplicate_count,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.Key.RevisionID, r.Key.InstrumentRun, r.Key.Well, r.Key.Cycle, r.Key.Channel, r.PayloadHash, r.Fluorescence.String(), string(ingest.VariantConflict), "CONFLICT", 1, now, now)
	return ingest.ItemResult{Key: r.Key, Status: string(ingest.VariantConflict), Code: "CONFLICT"}, err
}

func (s *SQLiteStore) Variants(ctx context.Context) []ingest.Variant {
	variants, _ := s.ListVariants(ctx, "")
	return variants
}

func (s *SQLiteStore) ListVariants(ctx context.Context, revisionID string) ([]ingest.Variant, error) {
	query := `SELECT revision_id,instrument_run,well,cycle,channel,payload_hash,fluorescence,status,duplicate_count,code FROM fluorescence_variants`
	args := []any{}
	if revisionID != "" {
		query += ` WHERE revision_id=?`
		args = append(args, revisionID)
	}
	query += ` ORDER BY revision_id,instrument_run,well,cycle,channel,payload_hash`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ingest.Variant
	for rows.Next() {
		var v ingest.Variant
		var status, fluorescence string
		if err := rows.Scan(&v.Reading.Key.RevisionID, &v.Reading.Key.InstrumentRun, &v.Reading.Key.Well, &v.Reading.Key.Cycle, &v.Reading.Key.Channel, &v.Reading.PayloadHash, &fluorescence, &status, &v.DuplicateCount, &v.Code); err != nil {
			return nil, err
		}
		value, err := curve.ParseFixed(fluorescence)
		if err != nil {
			return nil, err
		}
		v.Reading.Fluorescence = value
		v.Status = ingest.VariantStatus(status)
		out = append(out, v)
	}
	return out, rows.Err()
}
