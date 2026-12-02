# RunLedger Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Ship a working v1 RunLedger (import, dashboard, worker API, mock worker, MCP) that passes the acceptance test.

**Architecture:** Single Go binary + SQLite volume; one Swarm replica; shared bearer auth.

**Tech Stack:** Go 1.22+, modernc.org/sqlite, stdlib net/http, html/template, Docker Swarm stack.

---

### Task 1: Module + store schema
Create Go module, SQLite schema/migrations, store CRUD for profiles/tasks/runs/attempts/workers/imports. TDD core upserts and idempotency keys.

### Task 2: Importer
Parse threeway/pilot dirs; copy non-transcript artifacts; mark incomplete on failure; dual-outcome fixtures.

### Task 3: Worker API + mock worker
Claim/heartbeat/submit with leases; interrupt on stale heartbeat; mock worker CLI.

### Task 4: Compare + clone
Intersection compare; retest clone; compare-with-changes.

### Task 5: Dashboard HTML
Run list/detail, compare, profiles, clone forms; bearer auth.

### Task 6: MCP read-only
`list_runs`, `get_run`, `compare_runs`, `list_model_profiles`.

### Task 7: Docker + README + acceptance
Dockerfile, stack file, README; script covering double-import, compare, clone, mock worker, MCP, incomplete import, dual outcome.
