package evidence

const Schema = `
PRAGMA foreign_keys = ON;
PRAGMA journal_mode = WAL;

CREATE TABLE IF NOT EXISTS assay_revisions (
  id TEXT PRIMARY KEY,
  target TEXT NOT NULL,
  status TEXT NOT NULL,
  version INTEGER NOT NULL,
  plan_hash TEXT NOT NULL DEFAULT '',
  algorithm_version TEXT NOT NULL DEFAULT '',
  sealed_at TEXT
);

CREATE TABLE IF NOT EXISTS idempotency_records (
  scope TEXT NOT NULL,
  endpoint TEXT NOT NULL,
  idempotency_key TEXT NOT NULL,
  request_hash TEXT NOT NULL,
  response_body BLOB NOT NULL,
  status_code INTEGER NOT NULL,
  revision_id TEXT,
  PRIMARY KEY (scope, endpoint, idempotency_key)
);

CREATE TABLE IF NOT EXISTS fluorescence_variants (
  revision_id TEXT NOT NULL,
  instrument_run TEXT NOT NULL,
  well TEXT NOT NULL,
  cycle INTEGER NOT NULL,
  channel TEXT NOT NULL,
  payload_hash TEXT NOT NULL,
  fixed_value TEXT NOT NULL,
  status TEXT NOT NULL,
  duplicate_count INTEGER NOT NULL,
  PRIMARY KEY (revision_id, instrument_run, well, cycle, channel, payload_hash)
);

CREATE TABLE IF NOT EXISTS analysis_jobs (
  id TEXT PRIMARY KEY,
  revision_id TEXT NOT NULL,
  status TEXT NOT NULL,
  attempt INTEGER NOT NULL,
  lease_until TEXT,
  deadline TEXT NOT NULL,
  progress INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS evidence_archives (
  revision_id TEXT PRIMARY KEY,
  manifest_version TEXT NOT NULL,
  manifest_blob BLOB NOT NULL,
  sha256 TEXT NOT NULL,
  length INTEGER NOT NULL,
  created_at TEXT NOT NULL
);
`
