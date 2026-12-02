package compare

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/maestro/runledger/internal/store"
)

type AttemptKey struct {
	TaskID    string
	ModelID   string
	Iteration int
}

type AttemptView struct {
	Key        AttemptKey
	AgentExit  *int
	JudgeExit  *int
	Seconds    *float64
	GPUPeakMiB *float64
	Clean      bool
}

type ModelSummary struct {
	ModelID             string
	SharedTasks         int
	JudgePasses         int
	CleanPasses         int
	TotalSeconds        float64
	SecondsPerCleanPass *float64
	PeakGPUMiB          *float64
	MissingTaskIDs      []string
}

type Result struct {
	SharedTaskIDs   []string
	OnlyInA         []string
	OnlyInB         []string
	ConfigDiff      map[string][2]any
	ModelSummariesA []ModelSummary
	ModelSummariesB []ModelSummary
	Paired          []PairedAttempt
}

type PairedAttempt struct {
	TaskID    string
	ModelID   string
	Iteration int
	A         *AttemptView
	B         *AttemptView
}

func Compare(snapA, snapB *store.RunSnapshot, attemptsA, attemptsB []store.Attempt) Result {
	tasksA := taskSet(attemptsA)
	tasksB := taskSet(attemptsB)
	shared, onlyA, onlyB := intersect(tasksA, tasksB)

	cfgA := storeSnapshotMap(snapA)
	cfgB := storeSnapshotMap(snapB)
	diff := map[string][2]any{}
	keys := map[string]struct{}{}
	for k := range cfgA {
		keys[k] = struct{}{}
	}
	for k := range cfgB {
		keys[k] = struct{}{}
	}
	for k := range keys {
		va, oka := cfgA[k]
		vb, okb := cfgB[k]
		if !oka || !okb || fmt.Sprint(va) != fmt.Sprint(vb) {
			diff[k] = [2]any{va, vb}
		}
	}

	idxA := indexAttempts(attemptsA)
	idxB := indexAttempts(attemptsB)

	var paired []PairedAttempt
	models := map[string]struct{}{}
	for _, a := range attemptsA {
		models[a.ModelProfileID] = struct{}{}
	}
	for _, a := range attemptsB {
		models[a.ModelProfileID] = struct{}{}
	}
	modelList := sortedKeys(models)

	for _, task := range shared {
		for _, model := range modelList {
			for iter := 1; iter <= 3; iter++ {
				ka := AttemptKey{TaskID: task, ModelID: model, Iteration: iter}
				va, oka := idxA[ka]
				vb, okb := idxB[ka]
				if !oka && !okb {
					continue
				}
				p := PairedAttempt{TaskID: task, ModelID: model, Iteration: iter}
				if oka {
					v := va
					p.A = &v
				}
				if okb {
					v := vb
					p.B = &v
				}
				paired = append(paired, p)
			}
		}
	}

	return Result{
		SharedTaskIDs:   shared,
		OnlyInA:         onlyA,
		OnlyInB:         onlyB,
		ConfigDiff:      diff,
		ModelSummariesA: summarize(modelList, shared, attemptsA, tasksA, tasksB),
		ModelSummariesB: summarize(modelList, shared, attemptsB, tasksB, tasksA),
		Paired:          paired,
	}
}

func storeSnapshotMap(snap *store.RunSnapshot) map[string]any {
	if snap == nil {
		return map[string]any{}
	}
	// Use a temporary store-less projection matching Store.SnapshotConfigMap fields.
	m := map[string]any{
		"cohort":           snap.Cohort,
		"opencode_version": snap.OpenCodeVersion,
	}
	if snap.ContextTokens != nil {
		m["context_tokens"] = *snap.ContextTokens
	}
	if snap.ReasoningBudget != nil {
		m["reasoning_budget"] = *snap.ReasoningBudget
	}
	if snap.Seed != nil {
		m["seed"] = *snap.Seed
	}
	if snap.Temperature != nil {
		m["temperature"] = *snap.Temperature
	}
	if snap.DeadlineSeconds != nil {
		m["deadline_seconds"] = *snap.DeadlineSeconds
	}
	var cfg map[string]json.RawMessage
	if json.Unmarshal([]byte(snap.ConfigJSON), &cfg) == nil {
		for _, key := range []string{"tasks", "models", "execution", "opencode"} {
			if value, ok := cfg[key]; ok {
				m[key] = value
			}
		}
	}

	return m
}

func summarize(models, shared []string, attempts []store.Attempt, have, other map[string]struct{}) []ModelSummary {
	out := make([]ModelSummary, 0, len(models))
	for _, model := range models {
		var ms ModelSummary
		ms.ModelID = model
		var peak float64
		hasPeak := false
		cleanPasses := 0
		totalSec := 0.0
		sharedCount := 0
		judgePasses := 0
		for _, task := range shared {
			found := false
			for _, a := range attempts {
				if a.ModelProfileID != model || a.TaskID != task {
					continue
				}
				found = true
				sharedCount++
				if a.Seconds != nil {
					totalSec += *a.Seconds
				}
				if a.JudgeExit != nil && *a.JudgeExit == 0 {
					judgePasses++
				}
				if a.Clean {
					cleanPasses++
				}
				if a.GPUPeakMiB != nil {
					if !hasPeak || *a.GPUPeakMiB > peak {
						peak = *a.GPUPeakMiB
						hasPeak = true
					}
				}
			}
			if !found {
				if _, ok := other[task]; ok {
					ms.MissingTaskIDs = append(ms.MissingTaskIDs, task)
				}
			}
		}
		ms.SharedTasks = sharedCount
		ms.JudgePasses = judgePasses
		ms.CleanPasses = cleanPasses
		ms.TotalSeconds = totalSec
		if cleanPasses > 0 {
			v := totalSec / float64(cleanPasses)
			ms.SecondsPerCleanPass = &v
		}
		if hasPeak {
			ms.PeakGPUMiB = &peak
		}
		out = append(out, ms)
	}
	return out
}

func taskSet(attempts []store.Attempt) map[string]struct{} {
	m := map[string]struct{}{}
	for _, a := range attempts {
		m[a.TaskID] = struct{}{}
	}
	return m
}

func intersect(a, b map[string]struct{}) (shared, onlyA, onlyB []string) {
	for k := range a {
		if _, ok := b[k]; ok {
			shared = append(shared, k)
		} else {
			onlyA = append(onlyA, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			onlyB = append(onlyB, k)
		}
	}
	sort.Strings(shared)
	sort.Strings(onlyA)
	sort.Strings(onlyB)
	return
}

func indexAttempts(attempts []store.Attempt) map[AttemptKey]AttemptView {
	m := map[AttemptKey]AttemptView{}
	for _, a := range attempts {
		k := AttemptKey{TaskID: a.TaskID, ModelID: a.ModelProfileID, Iteration: a.Iteration}
		m[k] = AttemptView{
			Key: k, AgentExit: a.AgentExit, JudgeExit: a.JudgeExit,
			Seconds: a.Seconds, GPUPeakMiB: a.GPUPeakMiB, Clean: a.Clean,
		}
	}
	return m
}

func sortedKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
