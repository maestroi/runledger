# Dashboard Redesign Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Redesign the RunLedger UI around overview metrics, a Tests catalogue with retest, and a per-run task x model matrix.

**Architecture:** New pure-compute package `internal/stats` reads via existing `store` methods (no schema change). `internal/web` gets one shared layout + embedded CSS; pages are server-rendered Go templates with inline-CSS charts.

**Tech Stack:** Go stdlib (`html/template`, `embed`, `net/http/httptest`), SQLite via existing store. No new dependencies, no JS.

**Spec:** `docs/superpowers/specs/2026-12-02-dashboard-redesign-design.md`

## Global Constraints

- No new dependencies, no JS framework, no build step.
- No new DB tables or columns.
- Outcome rules: `timeout` if `AgentExit==124` (checked first, judge result still shown); else `pass` if `JudgeExit==0 && Clean`; else `fail`; absent pair = `missing`.
- Expected attempts for a run = `len(snapshot task_ids) * len(snapshot model_profile_ids)`; progress counts distinct (task, model) pairs present.
- Dark, dense theme, one accent color; all pages use the shared layout.
- Retest = existing `Store.CloneSnapshot` + `InsertRun(Source:"retest", Status:queued)`, same as `POST /api/runs/clone`.

## Review Focus

- Run with zero attempts / snapshot missing: page renders, progress 0%, no divide-by-zero.
- Snapshot `task_ids`/`model_profile_ids` JSON empty or malformed: treated as empty list.
- Attempt with nil `AgentExit`/`JudgeExit` (interrupted run): outcome `fail`, no nil deref.
- Timeout with passing judge (`exit 124, judge 0`): outcome `timeout`, flagged `JudgeOK`.
- No telemetry on any attempt: medians render `—`.
- Retest of unknown run id: 404, no snapshot created.

---

### Task 1: stats package

**Files:**
- Create: `internal/stats/stats.go`
- Test: `internal/stats/stats_test.go`

**Interfaces:**
- Produces:
  - `type Outcome string` consts `Pass, Fail, Timeout, Missing`
  - `func Classify(a store.Attempt) (o Outcome, judgeOK bool)`
  - `type RunSummary struct { Run store.Run; Cohort string; Expected, Done, Pass, Fail, Timeout int }` + method `Percent() int` (0 when Expected==0, capped at 100)
  - `type Overview struct { Runs, Attempts int; PassRate float64; CompletionPct int; MedianDecodeTPS, MedianTTFTMs *float64; Summaries []RunSummary }`
  - `func Build(ctx context.Context, s *store.Store) (Overview, error)` (Summaries newest first, as `ListRuns` returns)
  - `type TaskRow struct { Task store.Task; Runs int; ByModel map[string]ModelStat }`, `type ModelStat struct { Pass, Total int }`
  - `func Tasks(ctx context.Context, s *store.Store) ([]TaskRow, error)`
  - `type Matrix struct { Tasks, Models []string; Cells map[string]Cell; Missing []string }`, `type Cell struct { Outcome Outcome; JudgeOK bool; Seconds *float64 }`; key helper `func CellKey(task, model string) string`
  - `func RunMatrix(ctx context.Context, s *store.Store, runID string) (Matrix, error)`

- [ ] **Step 1: Write failing tests** in `stats_test.go` (package `stats_test`):
  - `TestClassify`: table over (exit,judge,clean) → `(124,0,false)`=Timeout+judgeOK; `(0,0,true)`=Pass; `(1,1,false)`=Fail; `(nil,nil,false)`=Fail; `(0,0,false)`=Fail.
  - `TestBuildAndMatrix`: import `testdata/synthetic/cohort-5m` (same pattern as `importrun_test.go`: `importrun.Import` with `Options{SourceDir, Cohort:"5m"}`); assert `Build` gives `Attempts==3`, `Runs==1`, `PassRate` ≈ 1/3, summary `Pass==1, Timeout==1, Fail==1`; `RunMatrix` cell for (`dual`,`bonsai`) is Timeout with `JudgeOK`, (`shared`,`bonsai`) is Pass.
  - `TestEmptyRun`: insert snapshot with `TaskIDsJSON:"not json"` and a run with no attempts; `Build` succeeds, `Percent()==0`; `RunMatrix` returns empty without error.
  - `TestTasksPassRate`: after import, `Tasks` returns a row for `shared` with `ByModel["bonsai"]=={1,1}`.
- [ ] **Step 2:** Run `go test ./internal/stats/ -v`. Expected: FAIL (package does not compile).
- [ ] **Step 3:** Implement the interfaces above in `stats.go`. Use `ListRuns`, `GetSnapshot`, `ListAttemptsForRun`; list tasks with a new `Store.ListTasks(ctx) ([]Task, error)` added to `internal/store/store.go` (plain SELECT ordered by id, same style as `ListModelProfiles`). Medians: sort slice of non-nil telemetry values, take middle; nil when empty. Parse snapshot ID lists with `json.Unmarshal`, ignoring errors.
- [ ] **Step 4:** Run `go test ./internal/stats/ ./internal/store/ -v`. Expected: PASS.
- [ ] **Step 5:** Commit: `git add internal/stats internal/store/store.go && git commit -m "Add stats package for run and task metrics"`

### Task 2: shared layout and stylesheet

**Files:**
- Create: `internal/web/templates/layout.html`, `internal/web/static/app.css`
- Modify: `internal/web/web.go` (embed `static/*`, route `GET /static/app.css`, register template funcs `pct`, `dur`, `short`)
- Test: `internal/web/web_test.go`

**Interfaces:**
- Produces: templates `head` (expects `.Title`, `.Nav` in {runs,tests,compare,models}) and `foot`; CSS classes: `.kpis .kpi`, `.card`, `.bar > span` (width via inline `style="width:N%"`), `.badge.pass|fail|timeout|queued|running|complete|interrupted`, `.heat td.pass|fail|timeout|missing`, `.btn`.
- Template funcs: `pct(float64) string` ("33%"), `dur(*float64) string` ("1m40s"/"—"), `short(string) string` (first 8 chars).
- Test helper `newTestServer(t) (*web.UI, *store.Store, http.Handler)` builds store in `t.TempDir()`, imports the cohort-5m fixture, registers UI on a mux.

- [ ] **Step 1:** Write `TestStaticCSS`: GET `/static/app.css` returns 200, `Content-Type` contains `text/css`, body contains `.kpi`.
- [ ] **Step 2:** Run `go test ./internal/web/ -run TestStaticCSS`. Expected: FAIL.
- [ ] **Step 3:** Implement layout (sticky top nav with RunLedger brand + 4 links, active state from `.Nav`; link `/static/app.css`), CSS (dark `#0e1116` bg, one teal accent, monospace for ids, badges, bars, heatmap cells), embed and route. Static route must be reachable by the existing auth middleware (it is under `/`).
- [ ] **Step 4:** Run the test. Expected: PASS.
- [ ] **Step 5:** Commit: `git commit -am "Add shared layout and stylesheet"`

### Task 3: overview page

**Files:**
- Modify: `internal/web/web.go` (`home` uses `stats.Build`), rewrite `internal/web/templates/home.html`
- Test: `internal/web/web_test.go`

**Interfaces:** Consumes `stats.Build`, `stats.Overview`. Template data: `{"Title":"Overview","Nav":"runs","O":Overview}`.

- [ ] **Step 1:** `TestOverview`: GET `/` → 200; body contains `Pass rate`, `33%`, the run id prefix link `/runs/`, and `badge`. Empty store variant (`store.Open` only, no import): 200 and contains `No runs yet`.
- [ ] **Step 2:** Run `go test ./internal/web/ -run TestOverview`. Expected: FAIL.
- [ ] **Step 3:** KPI strip (Runs, Attempts, Pass rate, Completion, Decode tok/s median, TTFT median), then one card per run: id link, cohort + source + status badge, progress bar (`Percent()`), pass/fail/timeout counts, created date. Show Compare link per card.
- [ ] **Step 4:** Run the tests. Expected: PASS.
- [ ] **Step 5:** Commit: `git commit -am "Redesign overview with KPIs and run cards"`

### Task 4: tests page and retest

**Files:**
- Modify: `internal/web/web.go` (routes `GET /tests`, `POST /runs/{id}/retest`)
- Create: `internal/web/templates/tests.html`
- Test: `internal/web/web_test.go`

**Interfaces:** Consumes `stats.Tasks`. `POST /runs/{id}/retest`: `GetRun` → 404 if missing; else `CloneSnapshot(newUUID)` + `InsertRun{Source:"retest",Status:StatusQueued}`, then 303 redirect to `/runs/<newRunID>`. UUID via `github.com/google/uuid` (already used by worker).

- [ ] **Step 1:** Tests: `TestTestsPage` (GET `/tests` 200, contains `shared`, `dual`, a pass-rate bar). `TestRetest`: POST `/runs/<imported id>/retest` → 303, `Location` starts `/runs/`, `ListRuns` now has 2 runs and the new one is `queued` with `Source=="retest"` and snapshot `ClonedFromID` set. `TestRetestUnknown`: POST `/runs/nope/retest` → 404 and run count unchanged.
- [ ] **Step 2:** Run `go test ./internal/web/ -run 'TestTestsPage|TestRetest'`. Expected: FAIL.
- [ ] **Step 3:** Cards per task: id, control badge, prompt (clamped, `<details>` for full), fixture/judge rev, per-model pass-rate bars (`Pass/Total`), runs count. Retest control: each run card on overview and the run page gets a `<form method="post" action="/runs/{id}/retest"><button class="btn">Retest</button></form>`; Tests page lists the most recent run per task with the same button.
- [ ] **Step 4:** Run tests. Expected: PASS.
- [ ] **Step 5:** Commit: `git commit -am "Add Tests page and retest action"`

### Task 5: run detail matrix

**Files:**
- Modify: `internal/web/web.go` (`runDetail` adds `stats.RunMatrix`), rewrite `internal/web/templates/run.html`
- Test: `internal/web/web_test.go`

- [ ] **Step 1:** `TestRunDetail`: GET `/runs/<id>` 200; contains heatmap classes `timeout` and `pass`, text `judge ok`; `TestRunDetailNotFound` 404; empty-run (no attempts) renders 200 with `Missing`.
- [ ] **Step 2:** Run. Expected: FAIL.
- [ ] **Step 3:** Header with badges and config `<details>`; heat table rows=tasks, cols=models, cell shows outcome label + seconds, title attr with exit codes; "Missing attempts" list from `Matrix.Missing`; keep a compact attempts table below with the existing telemetry `<details>`.
- [ ] **Step 4:** Run tests. Expected: PASS.
- [ ] **Step 5:** Commit: `git commit -am "Redesign run page with task x model matrix"`

### Task 6: compare and models restyle, docs, full check

**Files:**
- Modify: `internal/web/templates/compare.html`, `models.html`, `login.html` (use `head`/`foot`; compare cells use outcome badges via `Classify` exposed as template func `outcome(*store.Attempt)`), `README.md` (one line on Tests page)
- Test: `internal/web/web_test.go`

- [ ] **Step 1:** `TestComparePage` (`/compare?a=<id>&b=<id>` same run → 200 contains `Paired`), `TestModelsPage` (200 contains `bonsai`).
- [ ] **Step 2:** Run. Expected: FAIL only if templates reference removed blocks; otherwise adjust assertions to new markup.
- [ ] **Step 3:** Convert the three templates; no inline `<style>` remains (`grep -l "<style>" internal/web/templates` returns nothing).
- [ ] **Step 4:** Run `go vet ./... && go test ./...`. Expected: all PASS. Then start `go run ./cmd/runledger serve --data /tmp-scratch --token dev` with the cohort-5m fixture imported and fetch `/`, `/tests`, `/runs/<id>` with `curl -H "Authorization: Bearer dev"`; expected 200 each.
- [ ] **Step 5:** Commit: `git add -A internal README.md && git commit -m "Restyle compare/models/login; document Tests page"` (README already has an unrelated uncommitted edit; `git add -p` that file instead).
