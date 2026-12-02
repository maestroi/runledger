// Package stats derives dashboard metrics from the store at request time.
package stats

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/maestro/runledger/internal/store"
)

type Outcome string

const (
	Pass    Outcome = "pass"
	Fail    Outcome = "fail"
	Timeout Outcome = "timeout"
	Missing Outcome = "missing"
)

// Classify: timeout (agent exit 124) wins but still reports whether the judge passed.
func Classify(a store.Attempt) (Outcome, bool) {
	judgeOK := a.JudgeExit != nil && *a.JudgeExit == 0
	switch {
	case a.AgentExit != nil && *a.AgentExit == 124:
		return Timeout, judgeOK
	case judgeOK && a.Clean:
		return Pass, true
	}
	return Fail, judgeOK
}

type RunSummary struct {
	Run                                 store.Run
	Cohort                              string
	Expected, Done, Pass, Fail, Timeout int
}

func (r RunSummary) Percent() int {
	if r.Expected <= 0 {
		return 0
	}
	if p := r.Done * 100 / r.Expected; p < 100 {
		return p
	}
	return 100
}

type Overview struct {
	Runs, Attempts                int
	PassRate                      float64
	CompletionPct                 int
	MedianDecodeTPS, MedianTTFTMs *float64
	Summaries                     []RunSummary
}

func idList(raw string) []string {
	var l []string
	_ = json.Unmarshal([]byte(raw), &l) // malformed → empty
	return l
}

func median(v []float64) *float64 {
	if len(v) == 0 {
		return nil
	}
	sort.Float64s(v)
	m := v[len(v)/2]
	if len(v)%2 == 0 {
		m = (v[len(v)/2-1] + v[len(v)/2]) / 2
	}
	return &m
}

func Build(ctx context.Context, s *store.Store) (Overview, error) {
	var o Overview
	runs, err := s.ListRuns(ctx)
	if err != nil {
		return o, err
	}
	var tps, ttft []float64
	var pass, exp, done int
	for _, run := range runs {
		sum := RunSummary{Run: run}
		if snap, err := s.GetSnapshot(ctx, run.SnapshotID); err == nil && snap != nil {
			sum.Cohort = snap.Cohort
			sum.Expected = len(idList(snap.TaskIDsJSON)) * len(idList(snap.ModelProfileIDsJSON))
		}
		atts, err := s.ListAttemptsForRun(ctx, run.ID)
		if err != nil {
			return o, err
		}
		pairs := map[string]bool{}
		for _, a := range atts {
			pairs[CellKey(a.TaskID, a.ModelProfileID)] = true
			switch oc, _ := Classify(a); oc {
			case Pass:
				sum.Pass++
			case Timeout:
				sum.Timeout++
			default:
				sum.Fail++
			}
			if t := a.Telemetry; t != nil {
				if t.DecodeTokensPerSecond != nil {
					tps = append(tps, *t.DecodeTokensPerSecond)
				}
				if t.TTFTMillisP50 != nil {
					ttft = append(ttft, *t.TTFTMillisP50)
				}
			}
		}
		sum.Done = len(pairs)
		o.Attempts += len(atts)
		pass += sum.Pass
		exp += sum.Expected
		done += sum.Done
		o.Summaries = append(o.Summaries, sum)
	}
	o.Runs = len(runs)
	if o.Attempts > 0 {
		o.PassRate = float64(pass) / float64(o.Attempts)
	}
	if exp > 0 {
		o.CompletionPct = min(done*100/exp, 100)
	}
	o.MedianDecodeTPS, o.MedianTTFTMs = median(tps), median(ttft)
	return o, nil
}

type ModelStat struct{ Pass, Total int }

type TaskRow struct {
	Task      store.Task
	Runs      int
	LastRunID string
	ByModel   map[string]ModelStat
}

func Tasks(ctx context.Context, s *store.Store) ([]TaskRow, error) {
	tasks, err := s.ListTasks(ctx)
	if err != nil {
		return nil, err
	}
	rows := make([]TaskRow, len(tasks))
	idx := map[string]int{}
	for i, t := range tasks {
		rows[i] = TaskRow{Task: t, ByModel: map[string]ModelStat{}}
		idx[t.ID] = i
	}
	runs, err := s.ListRuns(ctx) // newest first
	if err != nil {
		return nil, err
	}
	for _, run := range runs {
		atts, err := s.ListAttemptsForRun(ctx, run.ID)
		if err != nil {
			return nil, err
		}
		seen := map[string]bool{}
		for _, a := range atts {
			i, ok := idx[a.TaskID]
			if !ok {
				continue
			}
			if !seen[a.TaskID] {
				seen[a.TaskID] = true
				rows[i].Runs++
				if rows[i].LastRunID == "" {
					rows[i].LastRunID = run.ID
				}
			}
			st := rows[i].ByModel[a.ModelProfileID]
			st.Total++
			if oc, _ := Classify(a); oc == Pass {
				st.Pass++
			}
			rows[i].ByModel[a.ModelProfileID] = st
		}
	}
	return rows, nil
}

type Cell struct {
	Outcome Outcome
	JudgeOK bool
	Seconds *float64
	Agent   *int
	Judge   *int
}

type Matrix struct {
	Tasks, Models []string
	Cells         map[string]Cell
	Missing       []string
}

func CellKey(task, model string) string { return task + "\x00" + model }

func (m Matrix) Cell(task, model string) Cell {
	if c, ok := m.Cells[CellKey(task, model)]; ok {
		return c
	}
	return Cell{Outcome: Missing}
}

func union(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range append(a, b...) {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func RunMatrix(ctx context.Context, s *store.Store, runID string) (Matrix, error) {
	m := Matrix{Cells: map[string]Cell{}}
	run, err := s.GetRun(ctx, runID)
	if err != nil {
		return m, err
	}
	var tasks, models []string
	if snap, err := s.GetSnapshot(ctx, run.SnapshotID); err == nil && snap != nil {
		tasks, models = idList(snap.TaskIDsJSON), idList(snap.ModelProfileIDsJSON)
	}
	atts, err := s.ListAttemptsForRun(ctx, runID)
	if err != nil {
		return m, err
	}
	var at, am []string
	for _, a := range atts {
		oc, jok := Classify(a)
		m.Cells[CellKey(a.TaskID, a.ModelProfileID)] = Cell{oc, jok, a.Seconds, a.AgentExit, a.JudgeExit}
		at, am = append(at, a.TaskID), append(am, a.ModelProfileID)
	}
	m.Tasks, m.Models = union(tasks, at), union(models, am)
	sort.Strings(m.Tasks)
	sort.Strings(m.Models)
	for _, t := range m.Tasks {
		for _, mo := range m.Models {
			if _, ok := m.Cells[CellKey(t, mo)]; !ok {
				m.Missing = append(m.Missing, t+" × "+mo)
			}
		}
	}
	return m, nil
}
