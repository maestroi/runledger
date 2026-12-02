Build RunLedger, a small self-hosted dashboard and MCP server for tracking local LLM coding benchmarks.

## Context

I run Bonsai, Inkling, and Caveling through OpenCode on a single RTX 4090. Docker Swarm will host RunLedger. The workstation owns model files, GPU execution, and the benchmark runner. A 30-minute benchmark is already running. Leave its processes, services, ports, and files alone. Existing artifacts are read-only import sources.

Start with these local references if available:

- `/home/maestro/Documents/projects/sysadmin/docs/benchmarks/2026-12-02-inkling-and-caveling-vs-bonsai.md`
- `/home/maestro/.cache/opencode-threeway-20261202/`
- The `pilot-15m/` and `pilot-30m/` directories inside that cache

## Run history and comparison

- Show runs, model profiles, task suites, and per-attempt results.
- Show agent exit status and independent judge verdict separately. An agent can time out after writing a patch that passes.
- Show wall time, timeouts, peak GPU memory, and wall time per verified clean pass, charging failed attempts to the time total.
- Compare models only on tasks they both attempted. Show missing results and config differences clearly.
- Link to logs, transcripts, and judge output. Make transcript upload opt-in because it may contain private repository code.

## Reproducible configs

- Snapshot each run’s model and hash, runtime and version, quant, MTP settings, OpenCode version, context, reasoning budget, seed, temperature, deadline, task prompt, fixture revision, and judge revision or hash.
- Keep old snapshots immutable. “Retest” clones the exact snapshot and links back to the original. “Compare with changes” creates a new run and shows the config diff.
- Preserve unknown fields as unknown when importing historical runs. Keep 5-, 15-, and 30-minute cohorts distinct.

## Import and worker integration

- Provide an idempotent importer for the existing runner artifacts. Verify it against sample data from the actual files if available.
- Add a small worker API for claiming a queued run, sending heartbeats, and submitting results. Allow only one active GPU job per worker. Make retries safe and flag interrupted jobs when the worker goes offline.
- The worker resolves approved model and task IDs to local configs. Keep shell commands and filesystem paths on the worker.
- Use a mock worker for end-to-end testing. Leave integration with the live workstation runner for a separate, explicitly authorized step.

## MCP and deployment

- Share the app’s backend between the dashboard and MCP. Start MCP read-only with `list_runs`, `get_run`, `compare_runs`, and `list_model_profiles`.
- Protect the dashboard, worker API, and MCP endpoint with authentication.
- Supply a Docker image, Swarm stack file, and README with setup, persistent storage, import, worker setup, and backup instructions. Validate the stack locally. Leave production deployment for a separate step.

Keep the stack small. A single app container with SQLite on a persistent volume is fine if it runs as one replica on a pinned Swarm node. Reuse an existing stack convention if the repo has one.

## Acceptance test

Import historical attempts twice without duplicates, compare two cohorts, clone a run, have the mock worker claim it and report a result, and retrieve that same result through the dashboard and MCP. Verify that an interrupted import stays marked incomplete and a timed-out attempt with a passing patch shows both outcomes.

Start by inspecting the available artifacts and writing a short implementation plan. Then build and verify the working v1. Keep generated fixtures synthetic and out of any real benchmark history.
