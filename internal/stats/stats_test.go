package stats_test

import (
	"context"
	"math"
	"path/filepath"
	"testing"

	"github.com/maestro/runledger/internal/importrun"
	"github.com/maestro/runledger/internal/stats"
	"github.com/maestro/runledger/internal/store"
)

func ip(v int) *int { return &v }

func TestClassify(t *testing.T) {
	cases := []struct {
		a     store.Attempt
		want  stats.Outcome
		judge bool
	}{
		{store.Attempt{AgentExit: ip(124), JudgeExit: ip(0)}, stats.Timeout, true},
		{store.Attempt{AgentExit: ip(0), JudgeExit: ip(0), Clean: true}, stats.Pass, true},
		{store.Attempt{AgentExit: ip(1), JudgeExit: ip(1)}, stats.Fail, false},
		{store.Attempt{}, stats.Fail, false},
		{store.Attempt{AgentExit: ip(0), JudgeExit: ip(0)}, stats.Fail, true},
	}
	for i, c := range cases {
		if got, j := stats.Classify(c.a); got != c.want || j != c.judge {
			t.Errorf("case %d: got %v %v", i, got, j)
		}
	}
}

func imported(t *testing.T) (*store.Store, string) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	out, err := importrun.Import(context.Background(), s, importrun.Options{
		SourceDir: filepath.Join("..", "..", "testdata", "synthetic", "cohort-5m"), Cohort: "5m"})
	if err != nil {
		t.Fatal(err)
	}
	return s, out.RunID
}

func TestBuildAndMatrix(t *testing.T) {
	s, runID := imported(t)
	ctx := context.Background()
	o, err := stats.Build(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	if o.Attempts != 3 || o.Runs != 1 || math.Abs(o.PassRate-1.0/3) > 1e-9 {
		t.Fatalf("%+v", o)
	}
	sum := o.Summaries[0]
	if sum.Pass != 1 || sum.Timeout != 1 || sum.Fail != 1 {
		t.Fatalf("%+v", sum)
	}
	m, err := stats.RunMatrix(ctx, s, runID)
	if err != nil {
		t.Fatal(err)
	}
	if c := m.Cell("dual", "bonsai"); c.Outcome != stats.Timeout || !c.JudgeOK {
		t.Fatalf("%+v", c)
	}
	if c := m.Cell("shared", "bonsai"); c.Outcome != stats.Pass {
		t.Fatalf("%+v", c)
	}
}

func TestEmptyRun(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	_ = s.InsertSnapshot(ctx, store.RunSnapshot{ID: "s", Cohort: "5m", TaskIDsJSON: "not json"})
	_ = s.InsertRun(ctx, store.Run{ID: "r", SnapshotID: "s", Status: store.StatusQueued, Source: "retest"})
	o, err := stats.Build(ctx, s)
	if err != nil || o.Summaries[0].Percent() != 0 {
		t.Fatalf("%v %+v", err, o)
	}
	m, err := stats.RunMatrix(ctx, s, "r")
	if err != nil || len(m.Tasks) != 0 {
		t.Fatalf("%v %+v", err, m)
	}
}

func TestTasksPassRate(t *testing.T) {
	s, _ := imported(t)
	rows, err := stats.Tasks(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Task.ID == "shared" {
			if r.ByModel["bonsai"] != (stats.ModelStat{Pass: 1, Total: 1}) {
				t.Fatalf("%+v", r)
			}
			return
		}
	}
	t.Fatal("shared task missing")
}
