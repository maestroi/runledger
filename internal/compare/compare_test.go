package compare_test

import (
	"testing"

	"github.com/maestro/runledger/internal/compare"
	"github.com/maestro/runledger/internal/store"
)

func TestCompareSharedTasksOnly(t *testing.T) {
	exit0 := 0
	exit124 := 124
	judge0 := 0
	judge1 := 1
	sec := 100.0
	snapA := &store.RunSnapshot{ID: "a", Cohort: "5m", OpenCodeVersion: "2.4.3"}
	snapB := &store.RunSnapshot{ID: "b", Cohort: "15m", OpenCodeVersion: "2.4.3"}
	attemptsA := []store.Attempt{
		{TaskID: "t1", ModelProfileID: "bonsai", Iteration: 1, AgentExit: &exit124, JudgeExit: &judge0, Seconds: &sec, Clean: false},
		{TaskID: "t2", ModelProfileID: "bonsai", Iteration: 1, AgentExit: &exit0, JudgeExit: &judge1, Seconds: &sec, Clean: false},
	}
	attemptsB := []store.Attempt{
		{TaskID: "t1", ModelProfileID: "bonsai", Iteration: 1, AgentExit: &exit0, JudgeExit: &judge0, Seconds: &sec, Clean: true},
		{TaskID: "t3", ModelProfileID: "bonsai", Iteration: 1, AgentExit: &exit0, JudgeExit: &judge0, Seconds: &sec, Clean: true},
	}
	res := compare.Compare(snapA, snapB, attemptsA, attemptsB)
	if len(res.SharedTaskIDs) != 1 || res.SharedTaskIDs[0] != "t1" {
		t.Fatalf("shared=%v", res.SharedTaskIDs)
	}
	if len(res.OnlyInA) != 1 || res.OnlyInA[0] != "t2" {
		t.Fatalf("onlyA=%v", res.OnlyInA)
	}
	if len(res.OnlyInB) != 1 || res.OnlyInB[0] != "t3" {
		t.Fatalf("onlyB=%v", res.OnlyInB)
	}
	if _, ok := res.ConfigDiff["cohort"]; !ok {
		t.Fatalf("expected cohort diff: %#v", res.ConfigDiff)
	}
	// Dual outcome visible on A
	if res.Paired[0].A == nil || res.Paired[0].A.AgentExit == nil || *res.Paired[0].A.AgentExit != 124 {
		t.Fatalf("paired A=%#v", res.Paired[0].A)
	}
	if res.Paired[0].A.JudgeExit == nil || *res.Paired[0].A.JudgeExit != 0 {
		t.Fatal("expected judge pass with agent timeout")
	}
}
