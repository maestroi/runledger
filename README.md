# RunLedger

Self-hosted dashboard and read-only MCP server for local LLM coding benchmarks.

One Go process, SQLite on a persistent volume, shared bearer token for the UI, worker API, and MCP.

## Quick start (local)

```bash
export RUNLEDGER_TOKEN=dev-token
go run ./cmd/runledger serve --data ./data --token "$RUNLEDGER_TOKEN" --addr :8080
```

Import synthetic fixtures (or a real cohort directory — read-only):

```bash
go run ./cmd/runledger import --data ./data \
  --source ./testdata/synthetic/cohort-5m --cohort 5m
```

Import the live threeway artifacts without touching running jobs:

```bash
go run ./cmd/runledger import --data ./data \
  --source /home/maestro/.cache/opencode-threeway-20261202 --cohort 5m
go run ./cmd/runledger import --data ./data \
  --source /home/maestro/.cache/opencode-threeway-20261202/pilot-15m --cohort 15m
# leave pilot-30m alone while the benchmark is running if you prefer
```

## Docker Compose (local validation)

```bash
export RUNLEDGER_TOKEN=dev-token
docker compose up --build -d
docker compose exec runledger runledger import --data /data \
  --source /testdata/synthetic/cohort-5m --cohort 5m
```

Open `http://127.0.0.1:18080/` with `Authorization: Bearer $RUNLEDGER_TOKEN` (or `?token=`).

## Image publish

Pushes to `main` build `ghcr.io/maestroi/runledger:<sha>` (and `:latest`) via GitHub Actions.

## Swarm stack (local `docker-stack.yml`, not in git)

1. Create the secret: `printf '%s' "$RUNLEDGER_TOKEN" | docker secret create runledger_token -`
2. Label a node: `docker node update --label-add runledger=true <node>`
3. `RUNLEDGER_IMAGE=ghcr.io/maestroi/runledger:<sha> docker stack deploy -c docker-stack.yml runledger`

## Worker API

- `POST /api/worker/claim` `{ "worker_id": "..." }`
- `POST /api/worker/heartbeat` `{ "worker_id", "run_id" }`
- `POST /api/worker/submit` attempt payload
- `POST /api/worker/complete` `{ "worker_id", "run_id" }`

One active GPU job per worker. Missed heartbeats mark the run `interrupted`.

```bash
go run ./cmd/runledger mock-worker --url http://127.0.0.1:8080 --token "$RUNLEDGER_TOKEN"
```

## MCP (read-only)

`POST /mcp` JSON-RPC tools: `list_runs`, `get_run`, `compare_runs`, `list_model_profiles`.

## Backup

Stop or quiesce writes, then copy the data directory (`runledger.db` + `artifacts/`). On Swarm, back up the `runledger-data` volume from the pinned node.

## Acceptance

```bash
./scripts/acceptance.sh
```

## Notes

- Transcripts are not imported; upload remains opt-in.
- Agent exit and judge verdict are stored separately (timeout + passing patch is visible).
- Cohorts `5m` / `15m` / `30m` stay distinct. Unknown import fields are preserved as JSON.
