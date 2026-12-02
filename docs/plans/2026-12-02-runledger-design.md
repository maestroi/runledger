# RunLedger Design

Approved 2026-12-02.

## Goal

Self-hosted dashboard + read-only MCP for local LLM coding benchmarks (Bonsai / Inkling / Caveling via OpenCode). Swarm-hosted, single replica, SQLite.

## Architecture

One Go process, one port, shared bearer token:

- `/` — server-rendered dashboard
- `/api/...` — JSON + worker claim/heartbeat/submit
- `/mcp` — read-only MCP tools
- CLI: `serve`, `import`, mock worker for e2e

SQLite + `artifacts/` on one volume. Import copies non-transcript files; transcripts only via opt-in upload. Leave live runner integration and prod deploy for later.

## Data model

- `model_profiles`, `tasks`, `run_snapshots` (immutable; `cloned_from_id`)
- `runs` (queued/running/complete/interrupted/import_incomplete)
- `attempts` (agent_exit + judge_exit separate; artifact paths)
- `workers`, `imports` (idempotent by fingerprint)
- Unknown historical fields preserved as JSON
- Cohorts `5m` / `15m` / `30m` kept distinct

## Key behaviors

- Compare only on shared tasks; show missing + config diffs
- Retest clones snapshot; compare-with-changes creates new snapshot + diff
- One active GPU job per worker; missed heartbeat → interrupted
- Double import produces no duplicates
- Timeout + passing judge shows both outcomes (`clean=false`)
