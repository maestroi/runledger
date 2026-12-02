package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/maestro/runledger/internal/store"
)

func openTest(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestInsertAttemptIdempotent(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	must(t, s.UpsertModelProfile(ctx, store.ModelProfile{ID: "bonsai", Name: "bonsai"}))
	must(t, s.UpsertTask(ctx, store.Task{ID: "exact-cents", Prompt: "x"}))
	must(t, s.InsertSnapshot(ctx, store.RunSnapshot{ID: "snap1", Cohort: "5m"}))
	must(t, s.InsertRun(ctx, store.Run{ID: "run1", SnapshotID: "snap1", Status: store.StatusComplete, Source: "import"}))

	exit0 := 0
	judge1 := 1
	a := store.Attempt{
		ID: "a1", RunID: "run1", TaskID: "exact-cents", ModelProfileID: "bonsai",
		Iteration: 1, AgentExit: &exit0, JudgeExit: &judge1, Fingerprint: "fp-1",
	}
	ok, err := s.InsertAttemptIdempotent(ctx, a)
	if err != nil || !ok {
		t.Fatalf("first insert: ok=%v err=%v", ok, err)
	}
	a.ID = "a2"
	ok, err = s.InsertAttemptIdempotent(ctx, a)
	if err != nil || ok {
		t.Fatalf("second insert should be no-op: ok=%v err=%v", ok, err)
	}
	n, err := s.CountAttempts(ctx)
	if err != nil || n != 1 {
		t.Fatalf("count=%d err=%v", n, err)
	}
}

func TestClaimHeartbeatComplete(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	must(t, s.InsertSnapshot(ctx, store.RunSnapshot{ID: "snap1", Cohort: "15m"}))
	must(t, s.InsertRun(ctx, store.Run{ID: "run1", SnapshotID: "snap1", Status: store.StatusQueued, Source: "manual"}))

	run, err := s.ClaimQueuedRun(ctx, "worker-1")
	if err != nil || run == nil || run.Status != store.StatusRunning {
		t.Fatalf("claim: %#v err=%v", run, err)
	}
	_, err = s.ClaimQueuedRun(ctx, "worker-1")
	if err == nil {
		t.Fatal("expected error when worker already busy")
	}
	if err := s.Heartbeat(ctx, "worker-1", "run1"); err != nil {
		t.Fatal(err)
	}
	must(t, s.UpsertModelProfile(ctx, store.ModelProfile{ID: "m1", Name: "m1"}))
	must(t, s.UpsertTask(ctx, store.Task{ID: "t1", Prompt: "p"}))
	exit := 0
	judge := 0
	must(t, s.SubmitAttempt(ctx, store.Attempt{
		ID: "a1", RunID: "run1", TaskID: "t1", ModelProfileID: "m1", Iteration: 1,
		AgentExit: &exit, JudgeExit: &judge, Fingerprint: "fp", Clean: true,
	}))
	if err := s.CompleteRun(ctx, "worker-1", "run1"); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetRun(ctx, "run1")
	if err != nil || got.Status != store.StatusComplete {
		t.Fatalf("got %#v err=%v", got, err)
	}
}

func TestInterruptStaleRuns(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	must(t, s.InsertSnapshot(ctx, store.RunSnapshot{ID: "snap1", Cohort: "30m"}))
	must(t, s.InsertRun(ctx, store.Run{ID: "run1", SnapshotID: "snap1", Status: store.StatusQueued, Source: "manual"}))
	run, err := s.ClaimQueuedRun(ctx, "w1")
	if err != nil || run == nil {
		t.Fatal(err)
	}
	// Force old heartbeat
	_, err = s.DB.Exec(`UPDATE runs SET last_heartbeat=? WHERE id=?`, time.Now().UTC().Add(-2*time.Hour).Format(time.RFC3339Nano), "run1")
	if err != nil {
		t.Fatal(err)
	}
	n, err := s.InterruptStaleRuns(ctx, time.Minute)
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	got, _ := s.GetRun(ctx, "run1")
	if got.Status != store.StatusInterrupted {
		t.Fatalf("status=%s", got.Status)
	}
}

func TestCloneSnapshot(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	seed := 42
	must(t, s.InsertSnapshot(ctx, store.RunSnapshot{ID: "snap1", Cohort: "5m", Seed: &seed, OpenCodeVersion: "2.4.3"}))
	cloned, err := s.CloneSnapshot(ctx, "snap1", "snap2")
	if err != nil {
		t.Fatal(err)
	}
	if cloned.ClonedFromID != "snap1" || cloned.OpenCodeVersion != "2.4.3" || cloned.Seed == nil || *cloned.Seed != 42 {
		t.Fatalf("%#v", cloned)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
