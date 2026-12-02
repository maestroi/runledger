package worker

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/maestro/runledger/internal/store"
)

type API struct {
	Store      *store.Store
	StaleAfter time.Duration
}

func (a *API) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/worker/claim", a.claim)
	mux.HandleFunc("POST /api/worker/heartbeat", a.heartbeat)
	mux.HandleFunc("POST /api/worker/submit", a.submit)
	mux.HandleFunc("POST /api/worker/complete", a.complete)
	mux.HandleFunc("POST /api/runs/clone", a.clone)
	mux.HandleFunc("POST /api/runs/compare-with-changes", a.compareWithChanges)
	mux.HandleFunc("GET /api/runs", a.listRuns)
	mux.HandleFunc("GET /api/runs/{id}", a.getRun)
	mux.HandleFunc("GET /api/compare", a.compare)
	mux.HandleFunc("GET /api/model-profiles", a.listProfiles)
	mux.HandleFunc("POST /api/import", a.doImport)
}

type claimReq struct {
	WorkerID string `json:"worker_id"`
}

func (a *API) claim(w http.ResponseWriter, r *http.Request) {
	_, _ = a.Store.InterruptStaleRuns(r.Context(), a.stale())
	var req claimReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.WorkerID == "" {
		http.Error(w, "worker_id required", http.StatusBadRequest)
		return
	}
	run, err := a.Store.ClaimQueuedRun(r.Context(), req.WorkerID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if run == nil {
		writeJSON(w, map[string]any{"run": nil})
		return
	}
	snap, _ := a.Store.GetSnapshot(r.Context(), run.SnapshotID)
	writeJSON(w, map[string]any{"run": run, "snapshot": snap})
}

type hbReq struct {
	WorkerID string `json:"worker_id"`
	RunID    string `json:"run_id"`
}

func (a *API) heartbeat(w http.ResponseWriter, r *http.Request) {
	var req hbReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	if err := a.Store.Heartbeat(r.Context(), req.WorkerID, req.RunID); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

type submitReq struct {
	WorkerID       string           `json:"worker_id"`
	RunID          string           `json:"run_id"`
	TaskID         string           `json:"task_id"`
	ModelProfileID string           `json:"model_profile_id"`
	Iteration      int              `json:"iteration"`
	AgentExit      *int             `json:"agent_exit"`
	JudgeExit      *int             `json:"judge_exit"`
	Seconds        *float64         `json:"seconds"`
	GPUPeakMiB     *float64         `json:"gpu_peak_mib"`
	Clean          bool             `json:"clean"`
	Fingerprint    string           `json:"fingerprint"`
	Telemetry      *store.Telemetry `json:"telemetry"`
}

func (a *API) submit(w http.ResponseWriter, r *http.Request) {
	var req submitReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	run, err := a.Store.GetRun(r.Context(), req.RunID)
	if err != nil || run.WorkerID != req.WorkerID || run.Status != store.StatusRunning {
		http.Error(w, "no active lease", http.StatusConflict)
		return
	}
	if req.Iteration == 0 {
		req.Iteration = 1
	}
	if req.Fingerprint == "" {
		req.Fingerprint = uuid.NewString()
	}
	_ = a.Store.UpsertTask(r.Context(), store.Task{ID: req.TaskID})
	_ = a.Store.UpsertModelProfile(r.Context(), store.ModelProfile{ID: req.ModelProfileID, Name: req.ModelProfileID})
	extensions, _ := json.Marshal(struct {
		Telemetry *store.Telemetry `json:"telemetry,omitempty"`
	}{req.Telemetry})
	aAttempt := store.Attempt{
		ID: uuid.NewString(), RunID: req.RunID, TaskID: req.TaskID, ModelProfileID: req.ModelProfileID,
		Iteration: req.Iteration, AgentExit: req.AgentExit, JudgeExit: req.JudgeExit,
		Seconds: req.Seconds, GPUPeakMiB: req.GPUPeakMiB, Clean: req.Clean, Fingerprint: req.Fingerprint, UnknownJSON: string(extensions),
	}
	if err := a.Store.SubmitAttempt(r.Context(), aAttempt); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = a.Store.Heartbeat(r.Context(), req.WorkerID, req.RunID)
	writeJSON(w, map[string]any{"attempt": aAttempt})
}

func (a *API) complete(w http.ResponseWriter, r *http.Request) {
	var req hbReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	if err := a.Store.CompleteRun(r.Context(), req.WorkerID, req.RunID); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	writeJSON(w, map[string]string{"status": "complete"})
}

type cloneReq struct {
	RunID string `json:"run_id"`
}

func (a *API) clone(w http.ResponseWriter, r *http.Request) {
	var req cloneReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RunID == "" {
		http.Error(w, "run_id required", http.StatusBadRequest)
		return
	}
	run, err := a.Store.GetRun(r.Context(), req.RunID)
	if err != nil {
		http.Error(w, "run not found", http.StatusNotFound)
		return
	}
	newSnapID := uuid.NewString()
	snap, err := a.Store.CloneSnapshot(r.Context(), run.SnapshotID, newSnapID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	newRun := store.Run{ID: uuid.NewString(), SnapshotID: snap.ID, Status: store.StatusQueued, Source: "retest"}
	if err := a.Store.InsertRun(r.Context(), newRun); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"run": newRun, "snapshot": snap})
}

type changeReq struct {
	RunID   string         `json:"run_id"`
	Changes map[string]any `json:"changes"`
}

func (a *API) compareWithChanges(w http.ResponseWriter, r *http.Request) {
	var req changeReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RunID == "" {
		http.Error(w, "run_id required", http.StatusBadRequest)
		return
	}
	run, err := a.Store.GetRun(r.Context(), req.RunID)
	if err != nil {
		http.Error(w, "run not found", http.StatusNotFound)
		return
	}
	src, err := a.Store.GetSnapshot(r.Context(), run.SnapshotID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	newSnap := *src
	newSnap.ID = uuid.NewString()
	newSnap.ClonedFromID = src.ID
	newSnap.CreatedAt = ""
	before := a.Store.SnapshotConfigMap(src)
	applySnapshotChanges(&newSnap, req.Changes)
	if err := a.Store.InsertSnapshot(r.Context(), newSnap); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	after := a.Store.SnapshotConfigMap(&newSnap)
	diff := map[string][2]any{}
	for k, v := range before {
		if fmtSprint(after[k]) != fmtSprint(v) {
			diff[k] = [2]any{v, after[k]}
		}
	}
	for k, v := range after {
		if _, ok := before[k]; !ok {
			diff[k] = [2]any{nil, v}
		}
	}
	newRun := store.Run{ID: uuid.NewString(), SnapshotID: newSnap.ID, Status: store.StatusQueued, Source: "compare_with_changes"}
	if err := a.Store.InsertRun(r.Context(), newRun); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"run": newRun, "snapshot": newSnap, "config_diff": diff})
}

func applySnapshotChanges(snap *store.RunSnapshot, changes map[string]any) {
	if v, ok := changes["cohort"].(string); ok {
		snap.Cohort = v
	}
	if v, ok := changes["opencode_version"].(string); ok {
		snap.OpenCodeVersion = v
	}
	if v, ok := changes["deadline_seconds"].(float64); ok {
		i := int(v)
		snap.DeadlineSeconds = &i
	}
	if v, ok := changes["seed"].(float64); ok {
		i := int(v)
		snap.Seed = &i
	}
	if v, ok := changes["temperature"].(float64); ok {
		snap.Temperature = &v
	}
	if v, ok := changes["context_tokens"].(float64); ok {
		i := int(v)
		snap.ContextTokens = &i
	}
	if v, ok := changes["reasoning_budget"].(float64); ok {
		i := int(v)
		snap.ReasoningBudget = &i
	}
}

func (a *API) listRuns(w http.ResponseWriter, r *http.Request) {
	runs, err := a.Store.ListRuns(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"runs": runs})
}

func (a *API) getRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	run, err := a.Store.GetRun(r.Context(), id)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	snap, _ := a.Store.GetSnapshot(r.Context(), run.SnapshotID)
	attempts, _ := a.Store.ListAttemptsForRun(r.Context(), id)
	writeJSON(w, map[string]any{"run": run, "snapshot": snap, "attempts": attempts})
}

func (a *API) compare(w http.ResponseWriter, r *http.Request) {
	aID := r.URL.Query().Get("a")
	bID := r.URL.Query().Get("b")
	res, err := CompareRuns(r.Context(), a.Store, aID, bID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, res)
}

func (a *API) listProfiles(w http.ResponseWriter, r *http.Request) {
	profiles, err := a.Store.ListModelProfiles(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"model_profiles": profiles})
}

type importReq struct {
	SourceDir string `json:"source_dir"`
	Cohort    string `json:"cohort"`
}

func (a *API) doImport(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "use CLI import or POST body via server import hook", http.StatusNotImplemented)
}

func (a *API) stale() time.Duration {
	if a.StaleAfter <= 0 {
		return 2 * time.Minute
	}
	return a.StaleAfter
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func fmtSprint(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
