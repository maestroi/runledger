# Dashboard redesign: design (approved 2026-12-02)

## Intent
Make RunLedger answer: what are our tests, how have they done over time, can we re-run them, did a run finish everything. Less boring than plain tables.

## Goals
- Overview: KPI strip (runs, pass rate, completion %, median decode tok/s, median TTFT) + run cards with progress bars.
- Tests page: one row per task (prompt, fixture/judge rev, pass rate per model across runs, Retest button using existing snapshot clone).
- Run page: task x model heatmap (pass / timeout / fail / missing) + missing-attempts list.
- Compare + Models restyled on the shared layout.
- One shared layout + stylesheet (replaces ~5 inline copies).

## Non-goals
Defining new tasks in the UI; new DB tables; JS framework/build step; new dependencies.

## Approaches
1. Server-rendered Go templates + shared CSS + inline SVG/CSS charts (chosen: no deps, fits single-binary image).
2. JS frontend / chart lib (rejected: build step, bigger image, more to maintain).

## Calls (mine)
- Dark, dense dashboard, one accent color.
- Metrics computed from attempts/runs/snapshots at request time (SQLite, small data).
- "Pass" = judge_exit==0 && clean; "timeout" = agent timeout with judge shown separately (per existing design); expected attempts = task_ids x model_profile_ids x iterations in snapshot.
