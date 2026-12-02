package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	DB        *sql.DB
	DataDir   string
	Artifacts string
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	artifacts := filepath.Join(dataDir, "artifacts")
	if err := os.MkdirAll(artifacts, 0o755); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dataDir, "runledger.db")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{DB: db, DataDir: dataDir, Artifacts: artifacts}
	if _, err := db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.DB.Close()
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func (s *Store) UpsertModelProfile(ctx context.Context, p ModelProfile) error {
	if p.CreatedAt == "" {
		p.CreatedAt = now()
	}
	if p.UnknownJSON == "" {
		p.UnknownJSON = "{}"
	}
	_, err := s.DB.ExecContext(ctx, `
INSERT INTO model_profiles (id, name, file_hash, runtime, runtime_version, quant, mtp, unknown_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  name=excluded.name,
  file_hash=COALESCE(excluded.file_hash, model_profiles.file_hash),
  runtime=COALESCE(excluded.runtime, model_profiles.runtime),
  runtime_version=COALESCE(excluded.runtime_version, model_profiles.runtime_version),
  quant=COALESCE(excluded.quant, model_profiles.quant),
  mtp=COALESCE(excluded.mtp, model_profiles.mtp),
  unknown_json=excluded.unknown_json
`, p.ID, p.Name, nullStr(p.FileHash), nullStr(p.Runtime), nullStr(p.RuntimeVersion),
		nullStr(p.Quant), nullStr(p.MTP), p.UnknownJSON, p.CreatedAt)
	return err
}

func (s *Store) UpsertTask(ctx context.Context, t Task) error {
	if t.CreatedAt == "" {
		t.CreatedAt = now()
	}
	if t.UnknownJSON == "" {
		t.UnknownJSON = "{}"
	}
	control := 0
	if t.Control {
		control = 1
	}
	_, err := s.DB.ExecContext(ctx, `
INSERT INTO tasks (id, prompt, fixture_rev, judge_rev, repo, control, unknown_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
  prompt=excluded.prompt,
  fixture_rev=excluded.fixture_rev,
  judge_rev=excluded.judge_rev,
  repo=excluded.repo,
  control=excluded.control,
  unknown_json=excluded.unknown_json
`, t.ID, t.Prompt, nullStr(t.FixtureRev), nullStr(t.JudgeRev), nullStr(t.Repo), control, t.UnknownJSON, t.CreatedAt)
	return err
}

func (s *Store) InsertSnapshot(ctx context.Context, snap RunSnapshot) error {
	if snap.CreatedAt == "" {
		snap.CreatedAt = now()
	}
	if snap.ConfigJSON == "" {
		snap.ConfigJSON = "{}"
	}
	if snap.UnknownJSON == "" {
		snap.UnknownJSON = "{}"
	}
	if snap.ModelProfileIDsJSON == "" {
		snap.ModelProfileIDsJSON = "[]"
	}
	if snap.TaskIDsJSON == "" {
		snap.TaskIDsJSON = "[]"
	}
	_, err := s.DB.ExecContext(ctx, `
INSERT INTO run_snapshots (
  id, cohort, opencode_version, context_tokens, reasoning_budget, seed, temperature,
  deadline_seconds, task_prompt_suite, fixture_revision, judge_revision,
  model_profile_ids_json, task_ids_json, config_json, unknown_json, cloned_from_id, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, snap.ID, snap.Cohort, nullStr(snap.OpenCodeVersion), nullInt(snap.ContextTokens),
		nullInt(snap.ReasoningBudget), nullInt(snap.Seed), nullFloat(snap.Temperature),
		nullInt(snap.DeadlineSeconds), nullStr(snap.TaskPromptSuite), nullStr(snap.FixtureRevision),
		nullStr(snap.JudgeRevision), snap.ModelProfileIDsJSON, snap.TaskIDsJSON,
		snap.ConfigJSON, snap.UnknownJSON, nullStr(snap.ClonedFromID), snap.CreatedAt)
	return err
}

func (s *Store) InsertRun(ctx context.Context, r Run) error {
	if r.CreatedAt == "" {
		r.CreatedAt = now()
	}
	_, err := s.DB.ExecContext(ctx, `
INSERT INTO runs (id, snapshot_id, status, source, import_id, worker_id, leased_at, last_heartbeat, started_at, finished_at, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, r.ID, r.SnapshotID, r.Status, r.Source, nullStr(r.ImportID), nullStr(r.WorkerID),
		nullStr(r.LeasedAt), nullStr(r.LastHeartbeat), nullStr(r.StartedAt), nullStr(r.FinishedAt), r.CreatedAt)
	return err
}

func (s *Store) UpdateRunStatus(ctx context.Context, id, status string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE runs SET status=? WHERE id=?`, status, id)
	return err
}

// InsertAttemptIdempotent inserts an attempt; returns (inserted, error). Duplicate fingerprint is a no-op.
func (s *Store) InsertAttemptIdempotent(ctx context.Context, a Attempt) (bool, error) {
	if a.CreatedAt == "" {
		a.CreatedAt = now()
	}
	if a.UnknownJSON == "" {
		a.UnknownJSON = "{}"
	}
	clean := 0
	if a.Clean {
		clean = 1
	}
	res, err := s.DB.ExecContext(ctx, `
INSERT OR IGNORE INTO attempts (
  id, run_id, task_id, model_profile_id, iteration, agent_exit, judge_exit, seconds,
  gpu_peak_mib, clean, artifact_dir, transcript_path, fingerprint, unknown_json, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, a.ID, a.RunID, a.TaskID, a.ModelProfileID, a.Iteration, nullInt(a.AgentExit), nullInt(a.JudgeExit),
		nullFloat(a.Seconds), nullFloat(a.GPUPeakMiB), clean, nullStr(a.ArtifactDir),
		nullStr(a.TranscriptPath), a.Fingerprint, a.UnknownJSON, a.CreatedAt)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (s *Store) GetRun(ctx context.Context, id string) (*Run, error) {
	row := s.DB.QueryRowContext(ctx, `
SELECT id, snapshot_id, status, source, import_id, worker_id, leased_at, last_heartbeat, started_at, finished_at, created_at
FROM runs WHERE id=?`, id)
	var r Run
	var importID, workerID, leased, hb, started, finished sql.NullString
	if err := row.Scan(&r.ID, &r.SnapshotID, &r.Status, &r.Source, &importID, &workerID, &leased, &hb, &started, &finished, &r.CreatedAt); err != nil {
		return nil, err
	}
	r.ImportID = importID.String
	r.WorkerID = workerID.String
	r.LeasedAt = leased.String
	r.LastHeartbeat = hb.String
	r.StartedAt = started.String
	r.FinishedAt = finished.String
	return &r, nil
}

func (s *Store) ListRuns(ctx context.Context) ([]Run, error) {
	rows, err := s.DB.QueryContext(ctx, `
SELECT id, snapshot_id, status, source, import_id, worker_id, leased_at, last_heartbeat, started_at, finished_at, created_at
FROM runs ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		var r Run
		var importID, workerID, leased, hb, started, finished sql.NullString
		if err := rows.Scan(&r.ID, &r.SnapshotID, &r.Status, &r.Source, &importID, &workerID, &leased, &hb, &started, &finished, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.ImportID = importID.String
		r.WorkerID = workerID.String
		r.LeasedAt = leased.String
		r.LastHeartbeat = hb.String
		r.StartedAt = started.String
		r.FinishedAt = finished.String
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) GetSnapshot(ctx context.Context, id string) (*RunSnapshot, error) {
	row := s.DB.QueryRowContext(ctx, `
SELECT id, cohort, opencode_version, context_tokens, reasoning_budget, seed, temperature,
  deadline_seconds, task_prompt_suite, fixture_revision, judge_revision,
  model_profile_ids_json, task_ids_json, config_json, unknown_json, cloned_from_id, created_at
FROM run_snapshots WHERE id=?`, id)
	var snap RunSnapshot
	var oc, suite, fix, judge, cloned sql.NullString
	var ctxTok, reason, seed, deadline sql.NullInt64
	var temp sql.NullFloat64
	if err := row.Scan(&snap.ID, &snap.Cohort, &oc, &ctxTok, &reason, &seed, &temp, &deadline,
		&suite, &fix, &judge, &snap.ModelProfileIDsJSON, &snap.TaskIDsJSON, &snap.ConfigJSON,
		&snap.UnknownJSON, &cloned, &snap.CreatedAt); err != nil {
		return nil, err
	}
	snap.OpenCodeVersion = oc.String
	snap.TaskPromptSuite = suite.String
	snap.FixtureRevision = fix.String
	snap.JudgeRevision = judge.String
	snap.ClonedFromID = cloned.String
	if ctxTok.Valid {
		v := int(ctxTok.Int64)
		snap.ContextTokens = &v
	}
	if reason.Valid {
		v := int(reason.Int64)
		snap.ReasoningBudget = &v
	}
	if seed.Valid {
		v := int(seed.Int64)
		snap.Seed = &v
	}
	if deadline.Valid {
		v := int(deadline.Int64)
		snap.DeadlineSeconds = &v
	}
	if temp.Valid {
		v := temp.Float64
		snap.Temperature = &v
	}
	return &snap, nil
}

func (s *Store) ListAttemptsForRun(ctx context.Context, runID string) ([]Attempt, error) {
	rows, err := s.DB.QueryContext(ctx, `
SELECT id, run_id, task_id, model_profile_id, iteration, agent_exit, judge_exit, seconds,
  gpu_peak_mib, clean, artifact_dir, transcript_path, fingerprint, unknown_json, created_at
FROM attempts WHERE run_id=? ORDER BY task_id, model_profile_id, iteration`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Attempt
	for rows.Next() {
		a, err := scanAttemptRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) ListModelProfiles(ctx context.Context) ([]ModelProfile, error) {
	rows, err := s.DB.QueryContext(ctx, `
SELECT id, name, file_hash, runtime, runtime_version, quant, mtp, unknown_json, created_at
FROM model_profiles ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ModelProfile
	for rows.Next() {
		var p ModelProfile
		var hash, runtime, rv, quant, mtp sql.NullString
		if err := rows.Scan(&p.ID, &p.Name, &hash, &runtime, &rv, &quant, &mtp, &p.UnknownJSON, &p.CreatedAt); err != nil {
			return nil, err
		}
		p.FileHash = hash.String
		p.Runtime = runtime.String
		p.RuntimeVersion = rv.String
		p.Quant = quant.String
		p.MTP = mtp.String
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) InsertImport(ctx context.Context, imp ImportRecord) error {
	if imp.CreatedAt == "" {
		imp.CreatedAt = now()
	}
	_, err := s.DB.ExecContext(ctx, `
INSERT INTO imports (id, source_path, cohort, status, run_id, error, created_at, finished_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
`, imp.ID, imp.SourcePath, imp.Cohort, imp.Status, nullStr(imp.RunID), nullStr(imp.Error), imp.CreatedAt, nullStr(imp.FinishedAt))
	return err
}

func (s *Store) FinishImport(ctx context.Context, id, status, errMsg string) error {
	_, err := s.DB.ExecContext(ctx, `
UPDATE imports SET status=?, error=?, finished_at=? WHERE id=?
`, status, nullStr(errMsg), now(), id)
	return err
}

func (s *Store) GetImport(ctx context.Context, id string) (*ImportRecord, error) {
	row := s.DB.QueryRowContext(ctx, `
SELECT id, source_path, cohort, status, run_id, error, created_at, finished_at FROM imports WHERE id=?`, id)
	var imp ImportRecord
	var runID, errMsg, finished sql.NullString
	if err := row.Scan(&imp.ID, &imp.SourcePath, &imp.Cohort, &imp.Status, &runID, &errMsg, &imp.CreatedAt, &finished); err != nil {
		return nil, err
	}
	imp.RunID = runID.String
	imp.Error = errMsg.String
	imp.FinishedAt = finished.String
	return &imp, nil
}

func (s *Store) CountAttempts(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM attempts`).Scan(&n)
	return n, err
}

func (s *Store) FindAttemptByFingerprint(ctx context.Context, fp string) (*Attempt, error) {
	row := s.DB.QueryRowContext(ctx, `
SELECT id, run_id, task_id, model_profile_id, iteration, agent_exit, judge_exit, seconds,
  gpu_peak_mib, clean, artifact_dir, transcript_path, fingerprint, unknown_json, created_at
FROM attempts WHERE fingerprint=?`, fp)
	a, err := scanAttemptRow(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func scanAttemptRow(sc interface{ Scan(dest ...any) error }) (Attempt, error) {
	var a Attempt
	var agent, judge sql.NullInt64
	var seconds, gpu sql.NullFloat64
	var art, trans sql.NullString
	var clean int
	err := sc.Scan(&a.ID, &a.RunID, &a.TaskID, &a.ModelProfileID, &a.Iteration, &agent, &judge, &seconds,
		&gpu, &clean, &art, &trans, &a.Fingerprint, &a.UnknownJSON, &a.CreatedAt)
	if err != nil {
		return a, err
	}
	var extensions struct {
		Telemetry *Telemetry `json:"telemetry"`
	}
	if json.Unmarshal([]byte(a.UnknownJSON), &extensions) == nil {
		a.Telemetry = extensions.Telemetry
	}
	a.Clean = clean == 1
	a.ArtifactDir = art.String
	a.TranscriptPath = trans.String
	if agent.Valid {
		v := int(agent.Int64)
		a.AgentExit = &v
	}
	if judge.Valid {
		v := int(judge.Int64)
		a.JudgeExit = &v
	}
	if seconds.Valid {
		v := seconds.Float64
		a.Seconds = &v
	}
	if gpu.Valid {
		v := gpu.Float64
		a.GPUPeakMiB = &v
	}
	return a, nil
}

func (s *Store) ClaimQueuedRun(ctx context.Context, workerID string) (*Run, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var active sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT active_run_id FROM workers WHERE id=?`, workerID).Scan(&active); err != nil {
		if err == sql.ErrNoRows {
			if _, err := tx.ExecContext(ctx, `INSERT INTO workers (id, active_run_id, last_heartbeat, created_at) VALUES (?, NULL, ?, ?)`,
				workerID, now(), now()); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	} else if active.Valid && active.String != "" {
		return nil, fmt.Errorf("worker already has active run %s", active.String)
	}

	row := tx.QueryRowContext(ctx, `
SELECT id FROM runs WHERE status='queued' ORDER BY created_at ASC LIMIT 1`)
	var runID string
	if err := row.Scan(&runID); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	ts := now()
	if _, err := tx.ExecContext(ctx, `
UPDATE runs SET status='running', worker_id=?, leased_at=?, last_heartbeat=?, started_at=? WHERE id=? AND status='queued'`,
		workerID, ts, ts, ts, runID); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
INSERT INTO workers (id, active_run_id, last_heartbeat, created_at) VALUES (?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET active_run_id=excluded.active_run_id, last_heartbeat=excluded.last_heartbeat
`, workerID, runID, ts, ts); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetRun(ctx, runID)
}

func (s *Store) Heartbeat(ctx context.Context, workerID, runID string) error {
	ts := now()
	res, err := s.DB.ExecContext(ctx, `
UPDATE runs SET last_heartbeat=? WHERE id=? AND worker_id=? AND status='running'`, ts, runID, workerID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("no active lease")
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE workers SET last_heartbeat=? WHERE id=?`, ts, workerID)
	return err
}

func (s *Store) SubmitAttempt(ctx context.Context, a Attempt) error {
	_, err := s.InsertAttemptIdempotent(ctx, a)
	return err
}

func (s *Store) CompleteRun(ctx context.Context, workerID, runID string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	ts := now()
	res, err := tx.ExecContext(ctx, `
UPDATE runs SET status='complete', finished_at=? WHERE id=? AND worker_id=? AND status='running'`, ts, runID, workerID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("cannot complete run")
	}
	if _, err := tx.ExecContext(ctx, `UPDATE workers SET active_run_id=NULL, last_heartbeat=? WHERE id=?`, ts, workerID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) InterruptStaleRuns(ctx context.Context, olderThan time.Duration) (int, error) {
	cutoff := time.Now().UTC().Add(-olderThan).Format(time.RFC3339Nano)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `
SELECT id, worker_id FROM runs WHERE status='running' AND last_heartbeat < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	type pair struct{ runID, workerID string }
	var stale []pair
	for rows.Next() {
		var p pair
		var wid sql.NullString
		if err := rows.Scan(&p.runID, &wid); err != nil {
			rows.Close()
			return 0, err
		}
		p.workerID = wid.String
		stale = append(stale, p)
	}
	rows.Close()
	ts := now()
	for _, p := range stale {
		if _, err := tx.ExecContext(ctx, `UPDATE runs SET status='interrupted', finished_at=? WHERE id=?`, ts, p.runID); err != nil {
			return 0, err
		}
		if p.workerID != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE workers SET active_run_id=NULL WHERE id=? AND active_run_id=?`, p.workerID, p.runID); err != nil {
				return 0, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(stale), nil
}

func (s *Store) CloneSnapshot(ctx context.Context, sourceID, newID string) (*RunSnapshot, error) {
	src, err := s.GetSnapshot(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	src.ID = newID
	src.ClonedFromID = sourceID
	src.CreatedAt = now()
	if err := s.InsertSnapshot(ctx, *src); err != nil {
		return nil, err
	}
	return s.GetSnapshot(ctx, newID)
}

func (s *Store) SnapshotConfigMap(snap *RunSnapshot) map[string]any {
	m := map[string]any{
		"cohort":            snap.Cohort,
		"opencode_version":  snap.OpenCodeVersion,
		"context_tokens":    snap.ContextTokens,
		"reasoning_budget":  snap.ReasoningBudget,
		"seed":              snap.Seed,
		"temperature":       snap.Temperature,
		"deadline_seconds":  snap.DeadlineSeconds,
		"task_prompt_suite": snap.TaskPromptSuite,
		"fixture_revision":  snap.FixtureRevision,
		"judge_revision":    snap.JudgeRevision,
		"model_profile_ids": jsonRaw(snap.ModelProfileIDsJSON),
		"task_ids":          jsonRaw(snap.TaskIDsJSON),
	}
	var cfg map[string]any
	_ = json.Unmarshal([]byte(snap.ConfigJSON), &cfg)
	for k, v := range cfg {
		m[k] = v
	}
	return m
}

func jsonRaw(s string) any {
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return s
	}
	return v
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func nullFloat(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func (s *Store) ListTasks(ctx context.Context) ([]Task, error) {
	rows, err := s.DB.QueryContext(ctx, `
SELECT id, prompt, fixture_rev, judge_rev, repo, control, unknown_json, created_at
FROM tasks ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Task
	for rows.Next() {
		var t Task
		var fix, judge, repo sql.NullString
		var control int
		if err := rows.Scan(&t.ID, &t.Prompt, &fix, &judge, &repo, &control, &t.UnknownJSON, &t.CreatedAt); err != nil {
			return nil, err
		}
		t.FixtureRev, t.JudgeRev, t.Repo, t.Control = fix.String, judge.String, repo.String, control == 1
		out = append(out, t)
	}
	return out, rows.Err()
}
