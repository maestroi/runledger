package importrun

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/maestro/runledger/internal/store"
)

type ResultRow struct {
	Task       string         `json:"task"`
	Model      string         `json:"model"`
	Iteration  int            `json:"iteration"`
	Exit       *int           `json:"exit"`
	Judge      *int           `json:"judge"`
	Seconds    *float64       `json:"seconds"`
	Clean      bool           `json:"clean"`
	GPUPeakMiB *float64       `json:"gpu_peak_mib"`
	Unknown    map[string]any `json:"-"`
}

type Options struct {
	SourceDir string
	Cohort    string // 5m, 15m, 30m
	FailAfter int    // if >0, stop after N attempts (for incomplete-import tests)
}

type Outcome struct {
	ImportID         string
	RunID            string
	SnapshotID       string
	AttemptsInserted int
	Status           string
}

func Import(ctx context.Context, s *store.Store, opt Options) (*Outcome, error) {
	if opt.Cohort == "" {
		opt.Cohort = detectCohort(opt.SourceDir)
	}
	impID := uuid.NewString()
	runID := uuid.NewString()
	snapID := uuid.NewString()

	imp := store.ImportRecord{
		ID: impID, SourcePath: opt.SourceDir, Cohort: opt.Cohort,
		Status: "running", RunID: runID,
	}
	if err := s.InsertImport(ctx, imp); err != nil {
		return nil, err
	}

	out := &Outcome{ImportID: impID, RunID: runID, SnapshotID: snapID, Status: store.StatusImportIncomplete}

	runCreated := false
	finish := func(status, errMsg string) (*Outcome, error) {
		out.Status = status
		if runCreated {
			_ = s.UpdateRunStatus(ctx, runID, status)
		}
		_ = s.FinishImport(ctx, impID, mapImportStatus(status), errMsg)
		if errMsg != "" {
			return out, fmt.Errorf("%s", errMsg)
		}
		return out, nil
	}

	resultsPath := filepath.Join(opt.SourceDir, "results.json")
	rawResults, err := os.ReadFile(resultsPath)
	if err != nil {
		return finish(store.StatusImportIncomplete, fmt.Sprintf("read results.json: %v", err))
	}
	var rawRows []json.RawMessage
	if err := json.Unmarshal(rawResults, &rawRows); err != nil {
		return finish(store.StatusImportIncomplete, fmt.Sprintf("parse results.json: %v", err))
	}
	type rowWithUnknown struct {
		ResultRow
		Unknown map[string]any
	}
	rows := make([]rowWithUnknown, 0, len(rawRows))
	knownKeys := map[string]struct{}{
		"task": {}, "model": {}, "iteration": {}, "exit": {}, "judge": {},
		"seconds": {}, "clean": {}, "gpu_peak_mib": {},
	}
	for _, raw := range rawRows {
		var row ResultRow
		if err := json.Unmarshal(raw, &row); err != nil {
			return finish(store.StatusImportIncomplete, fmt.Sprintf("parse result row: %v", err))
		}
		var all map[string]any
		_ = json.Unmarshal(raw, &all)
		unk := map[string]any{}
		for k, v := range all {
			if _, ok := knownKeys[k]; !ok {
				unk[k] = v
			}
		}
		rows = append(rows, rowWithUnknown{ResultRow: row, Unknown: unk})
	}

	tasksPath := filepath.Join(opt.SourceDir, "tasks.json")
	taskMap := map[string]map[string]any{}
	if b, err := os.ReadFile(tasksPath); err == nil {
		_ = json.Unmarshal(b, &taskMap)
	}

	config := map[string]any{"tasks": taskMap}
	opencodePath := filepath.Join(opt.SourceDir, "opencode.json")
	if b, err := os.ReadFile(opencodePath); err == nil && json.Valid(b) {
		config["opencode"] = json.RawMessage(b)
	}

	// Optional metadata sidecar
	metaPath := filepath.Join(opt.SourceDir, "runledger-meta.json")
	meta := map[string]any{}
	if b, err := os.ReadFile(metaPath); err == nil {
		_ = json.Unmarshal(b, &meta)
	}

	for _, key := range []string{"models", "execution"} {
		if value, ok := meta[key]; ok {
			config[key] = value
		}
	}
	encodedConfig, err := json.Marshal(config)
	if err != nil {
		return finish(store.StatusImportIncomplete, err.Error())
	}
	configJSON := string(encodedConfig)

	deadline := cohortDeadline(opt.Cohort)
	modelIDs := map[string]struct{}{}
	taskIDs := map[string]struct{}{}

	for name, raw := range taskMap {
		taskIDs[name] = struct{}{}
		t := store.Task{ID: name, UnknownJSON: "{}"}
		if prompt, ok := raw["prompt"].(string); ok {
			t.Prompt = prompt
		}
		if rev, ok := raw["rev"].(string); ok {
			t.FixtureRev = rev
		}
		if repo, ok := raw["repo"].(string); ok {
			t.Repo = repo
		}
		if judge, ok := raw["judge_sha256"].(string); ok {
			t.JudgeRev = judge
		}
		if c, ok := raw["control"].(bool); ok && c {
			t.Control = true
		}
		// Preserve unknown task fields
		known := map[string]struct{}{"prompt": {}, "rev": {}, "repo": {}, "control": {}}
		unk := map[string]any{}
		for k, v := range raw {
			if _, ok := known[k]; !ok {
				unk[k] = v
			}
		}
		if len(unk) > 0 {
			b, _ := json.Marshal(unk)
			t.UnknownJSON = string(b)
		}
		if err := s.UpsertTask(ctx, t); err != nil {
			return finish(store.StatusImportIncomplete, err.Error())
		}
	}

	for _, row := range rows {
		modelIDs[row.Model] = struct{}{}
		taskIDs[row.Task] = struct{}{}
	}
	for m := range modelIDs {
		p := store.ModelProfile{ID: m, Name: m, UnknownJSON: "{}"}
		if profiles, ok := meta["models"].(map[string]any); ok {
			if pm, ok := profiles[m].(map[string]any); ok {
				if h, ok := pm["file_hash"].(string); ok {
					p.FileHash = h
				}
				if r, ok := pm["runtime"].(string); ok {
					p.Runtime = r
				}
				if rv, ok := pm["runtime_version"].(string); ok {
					p.RuntimeVersion = rv
				}
				if q, ok := pm["quant"].(string); ok {
					p.Quant = q
				}
				if mtp, ok := pm["mtp"].(string); ok {
					p.MTP = mtp
				}
			}
		}
		if err := s.UpsertModelProfile(ctx, p); err != nil {
			return finish(store.StatusImportIncomplete, err.Error())
		}
	}
	for t := range taskIDs {
		if _, ok := taskMap[t]; ok {
			continue
		}
		if err := s.UpsertTask(ctx, store.Task{ID: t}); err != nil {
			return finish(store.StatusImportIncomplete, err.Error())
		}
	}

	modelJSON, _ := json.Marshal(sorted(modelIDs))
	taskJSON, _ := json.Marshal(sorted(taskIDs))
	unknownJSON, _ := json.Marshal(map[string]any{"source_meta": meta})

	ocVer, _ := meta["opencode_version"].(string)
	snap := store.RunSnapshot{
		ID: snapID, Cohort: opt.Cohort, OpenCodeVersion: ocVer,
		DeadlineSeconds: &deadline, ModelProfileIDsJSON: string(modelJSON),
		TaskIDsJSON: string(taskJSON), ConfigJSON: configJSON, UnknownJSON: string(unknownJSON),
	}
	if v, ok := meta["context_tokens"].(float64); ok {
		i := int(v)
		snap.ContextTokens = &i
	}
	if v, ok := meta["reasoning_budget"].(float64); ok {
		i := int(v)
		snap.ReasoningBudget = &i
	}
	if v, ok := meta["seed"].(float64); ok {
		i := int(v)
		snap.Seed = &i
	}
	if v, ok := meta["temperature"].(float64); ok {
		snap.Temperature = &v
	}
	if err := s.InsertSnapshot(ctx, snap); err != nil {
		return finish(store.StatusImportIncomplete, err.Error())
	}
	if err := s.InsertRun(ctx, store.Run{
		ID: runID, SnapshotID: snapID, Status: store.StatusImportIncomplete,
		Source: "import", ImportID: impID,
	}); err != nil {
		return finish(store.StatusImportIncomplete, err.Error())
	}
	runCreated = true

	inserted := 0
	for i, wrapped := range rows {
		row := wrapped.ResultRow
		if opt.FailAfter > 0 && i >= opt.FailAfter {
			out.AttemptsInserted = inserted
			return finish(store.StatusImportIncomplete, "import interrupted")
		}
		if row.Iteration == 0 {
			row.Iteration = 1
		}
		fp := fingerprint(opt.Cohort, row.Task, row.Model, row.Iteration, row)
		artRel, err := copyArtifacts(s.Artifacts, runID, opt.SourceDir, row)
		if err != nil {
			out.AttemptsInserted = inserted
			return finish(store.StatusImportIncomplete, err.Error())
		}
		unkJSON := "{}"
		if len(wrapped.Unknown) > 0 {
			b, _ := json.Marshal(wrapped.Unknown)
			unkJSON = string(b)
		}
		a := store.Attempt{
			ID: uuid.NewString(), RunID: runID, TaskID: row.Task, ModelProfileID: row.Model,
			Iteration: row.Iteration, AgentExit: row.Exit, JudgeExit: row.Judge,
			Seconds: row.Seconds, GPUPeakMiB: row.GPUPeakMiB, Clean: row.Clean,
			ArtifactDir: artRel, Fingerprint: fp, UnknownJSON: unkJSON,
		}
		ok, err := s.InsertAttemptIdempotent(ctx, a)
		if err != nil {
			out.AttemptsInserted = inserted
			return finish(store.StatusImportIncomplete, err.Error())
		}
		if ok {
			inserted++
		}
	}
	out.AttemptsInserted = inserted
	return finish(store.StatusComplete, "")
}

func mapImportStatus(runStatus string) string {
	if runStatus == store.StatusComplete {
		return "complete"
	}
	return "incomplete"
}

func detectCohort(dir string) string {
	base := filepath.Base(dir)
	switch {
	case strings.Contains(base, "15m"):
		return "15m"
	case strings.Contains(base, "30m"):
		return "30m"
	case strings.Contains(base, "5m"):
		return "5m"
	default:
		return "5m"
	}
}

func cohortDeadline(c string) int {
	switch c {
	case "15m":
		return 900
	case "30m":
		return 1800
	default:
		return 300
	}
}

func fingerprint(cohort, task, model string, iter int, row ResultRow) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%s|%s|%d|%s|%s|%s|%t",
		cohort, task, model, iter,
		fmtInt(row.Exit), fmtInt(row.Judge), fmtFloat(row.Seconds), row.Clean)
	return hex.EncodeToString(h.Sum(nil))
}

func fmtInt(p *int) string {
	if p == nil {
		return ""
	}
	return fmt.Sprintf("%d", *p)
}

func fmtFloat(p *float64) string {
	if p == nil {
		return ""
	}
	return fmt.Sprintf("%.6f", *p)
}

func copyArtifacts(artifactsRoot, runID, sourceDir string, row ResultRow) (string, error) {
	src := filepath.Join(sourceDir, "results", fmt.Sprintf("%s.%d", row.Task, row.Iteration), row.Model)
	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		return "", nil
	}
	dstRel := filepath.Join(runID, row.Task, fmt.Sprintf("%d", row.Iteration), row.Model)
	dst := filepath.Join(artifactsRoot, dstRel)
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			// copy grade/ and similar dirs, but skip work/ (large) and never copy transcripts
			if name == "work" {
				continue
			}
			if err := copyDirFiltered(filepath.Join(src, name), filepath.Join(dst, name)); err != nil {
				return "", err
			}
			continue
		}
		lower := strings.ToLower(name)
		if strings.Contains(lower, "transcript") {
			continue
		}
		if err := copyFile(filepath.Join(src, name), filepath.Join(dst, name)); err != nil {
			return "", err
		}
	}
	return dstRel, nil
}

func copyDirFiltered(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if strings.Contains(strings.ToLower(name), "transcript") {
			continue
		}
		sp := filepath.Join(src, name)
		dp := filepath.Join(dst, name)
		if e.IsDir() {
			if err := copyDirFiltered(sp, dp); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(sp, dp); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func sorted(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	// keep stable-ish via simple insertion
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}
