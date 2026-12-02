package importrun_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/maestro/runledger/internal/importrun"
	"github.com/maestro/runledger/internal/store"
)

func TestImportIdempotentAndDualOutcome(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "synthetic", "cohort-5m")
	if _, err := os.Stat(root); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()

	out1, err := importrun.Import(ctx, s, importrun.Options{SourceDir: root, Cohort: "5m"})
	if err != nil {
		t.Fatal(err)
	}
	if out1.Status != store.StatusComplete || out1.AttemptsInserted != 3 {
		t.Fatalf("%#v", out1)
	}
	n1, _ := s.CountAttempts(ctx)
	out2, err := importrun.Import(ctx, s, importrun.Options{SourceDir: root, Cohort: "5m"})
	if err != nil {
		t.Fatal(err)
	}
	n2, _ := s.CountAttempts(ctx)
	if n2 != n1 {
		t.Fatalf("duplicates: %d -> %d (second inserted %d)", n1, n2, out2.AttemptsInserted)
	}

	atts, err := s.ListAttemptsForRun(ctx, out1.RunID)
	if err != nil {
		t.Fatal(err)
	}
	var dual *store.Attempt
	for i := range atts {
		if atts[i].TaskID == "dual" {
			dual = &atts[i]
			break
		}
	}
	if dual == nil || dual.AgentExit == nil || *dual.AgentExit != 124 || dual.JudgeExit == nil || *dual.JudgeExit != 0 || dual.Clean {
		t.Fatalf("dual outcome %#v", dual)
	}
	if dual.ArtifactDir == "" {
		t.Fatal("expected artifact copy")
	}
	if _, err := os.Stat(filepath.Join(s.Artifacts, dual.ArtifactDir, "judge.log")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Artifacts, dual.ArtifactDir, "transcript.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("transcript should not be copied: %v", err)
	}
	if dual.UnknownJSON == "{}" || dual.UnknownJSON == "" {
		t.Fatalf("expected unknown field preserved: %s", dual.UnknownJSON)
	}
}

func TestImportIncomplete(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "synthetic", "cohort-5m")
	s, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	out, err := importrun.Import(context.Background(), s, importrun.Options{SourceDir: root, Cohort: "5m", FailAfter: 1})
	if err == nil {
		t.Fatal("expected error")
	}
	if out.Status != store.StatusImportIncomplete {
		t.Fatalf("%#v", out)
	}
	imp, err := s.GetImport(context.Background(), out.ImportID)
	if err != nil || imp.Status != "incomplete" {
		t.Fatalf("%#v err=%v", imp, err)
	}
}
