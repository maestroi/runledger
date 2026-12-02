package store

const schema = `
CREATE TABLE IF NOT EXISTS model_profiles (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  file_hash TEXT,
  runtime TEXT,
  runtime_version TEXT,
  quant TEXT,
  mtp TEXT,
  unknown_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tasks (
  id TEXT PRIMARY KEY,
  prompt TEXT NOT NULL DEFAULT '',
  fixture_rev TEXT,
  judge_rev TEXT,
  repo TEXT,
  control INTEGER NOT NULL DEFAULT 0,
  unknown_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS run_snapshots (
  id TEXT PRIMARY KEY,
  cohort TEXT NOT NULL,
  opencode_version TEXT,
  context_tokens INTEGER,
  reasoning_budget INTEGER,
  seed INTEGER,
  temperature REAL,
  deadline_seconds INTEGER,
  task_prompt_suite TEXT,
  fixture_revision TEXT,
  judge_revision TEXT,
  model_profile_ids_json TEXT NOT NULL DEFAULT '[]',
  task_ids_json TEXT NOT NULL DEFAULT '[]',
  config_json TEXT NOT NULL DEFAULT '{}',
  unknown_json TEXT NOT NULL DEFAULT '{}',
  cloned_from_id TEXT,
  created_at TEXT NOT NULL,
  FOREIGN KEY (cloned_from_id) REFERENCES run_snapshots(id)
);

CREATE TABLE IF NOT EXISTS runs (
  id TEXT PRIMARY KEY,
  snapshot_id TEXT NOT NULL,
  status TEXT NOT NULL,
  source TEXT NOT NULL DEFAULT 'manual',
  import_id TEXT,
  worker_id TEXT,
  leased_at TEXT,
  last_heartbeat TEXT,
  started_at TEXT,
  finished_at TEXT,
  created_at TEXT NOT NULL,
  FOREIGN KEY (snapshot_id) REFERENCES run_snapshots(id)
);

CREATE TABLE IF NOT EXISTS attempts (
  id TEXT PRIMARY KEY,
  run_id TEXT NOT NULL,
  task_id TEXT NOT NULL,
  model_profile_id TEXT NOT NULL,
  iteration INTEGER NOT NULL DEFAULT 1,
  agent_exit INTEGER,
  judge_exit INTEGER,
  seconds REAL,
  gpu_peak_mib REAL,
  clean INTEGER NOT NULL DEFAULT 0,
  artifact_dir TEXT,
  transcript_path TEXT,
  fingerprint TEXT NOT NULL,
  unknown_json TEXT NOT NULL DEFAULT '{}',
  created_at TEXT NOT NULL,
  UNIQUE(fingerprint),
  FOREIGN KEY (run_id) REFERENCES runs(id),
  FOREIGN KEY (task_id) REFERENCES tasks(id),
  FOREIGN KEY (model_profile_id) REFERENCES model_profiles(id)
);

CREATE TABLE IF NOT EXISTS workers (
  id TEXT PRIMARY KEY,
  active_run_id TEXT,
  last_heartbeat TEXT,
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS imports (
  id TEXT PRIMARY KEY,
  source_path TEXT NOT NULL,
  cohort TEXT NOT NULL,
  status TEXT NOT NULL,
  run_id TEXT,
  error TEXT,
  created_at TEXT NOT NULL,
  finished_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_attempts_run ON attempts(run_id);
CREATE INDEX IF NOT EXISTS idx_runs_snapshot ON runs(snapshot_id);
CREATE INDEX IF NOT EXISTS idx_runs_status ON runs(status);
`
