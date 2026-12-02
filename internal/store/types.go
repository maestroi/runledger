package store

type ModelProfile struct {
	ID             string
	Name           string
	FileHash       string
	Runtime        string
	RuntimeVersion string
	Quant          string
	MTP            string
	UnknownJSON    string
	CreatedAt      string
}

type Task struct {
	ID          string
	Prompt      string
	FixtureRev  string
	JudgeRev    string
	Repo        string
	Control     bool
	UnknownJSON string
	CreatedAt   string
}

type RunSnapshot struct {
	ID                  string
	Cohort              string
	OpenCodeVersion     string
	ContextTokens       *int
	ReasoningBudget     *int
	Seed                *int
	Temperature         *float64
	DeadlineSeconds     *int
	TaskPromptSuite     string
	FixtureRevision     string
	JudgeRevision       string
	ModelProfileIDsJSON string
	TaskIDsJSON         string
	ConfigJSON          string
	UnknownJSON         string
	ClonedFromID        string
	CreatedAt           string
}

type Run struct {
	ID            string
	SnapshotID    string
	Status        string
	Source        string
	ImportID      string
	WorkerID      string
	LeasedAt      string
	LastHeartbeat string
	StartedAt     string
	FinishedAt    string
	CreatedAt     string
}

type Telemetry struct {
	InputTokens            *int           `json:"input_tokens,omitempty"`
	OutputTokens           *int           `json:"output_tokens,omitempty"`
	ReasoningTokens        *int           `json:"reasoning_tokens,omitempty"`
	CacheReadTokens        *int           `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens       *int           `json:"cache_write_tokens,omitempty"`
	ModelRequests          *int           `json:"model_requests,omitempty"`
	CompletedModelSteps    *int           `json:"completed_model_steps,omitempty"`
	ToolCalls              map[string]int `json:"tool_calls,omitempty"`
	PrefillTokensPerSecond *float64       `json:"prefill_tokens_per_second,omitempty"`
	DecodeTokensPerSecond  *float64       `json:"decode_tokens_per_second,omitempty"`
	TTFTMillisP50          *float64       `json:"ttft_ms_p50,omitempty"`
	MTPAcceptance          *float64       `json:"mtp_acceptance,omitempty"`
	InferenceSamples       *int           `json:"inference_samples,omitempty"`
}

type Attempt struct {
	ID             string
	RunID          string
	TaskID         string
	ModelProfileID string
	Iteration      int
	AgentExit      *int
	JudgeExit      *int
	Seconds        *float64
	GPUPeakMiB     *float64
	Clean          bool
	ArtifactDir    string
	TranscriptPath string
	Fingerprint    string
	UnknownJSON    string
	Telemetry      *Telemetry `json:"telemetry,omitempty"`
	CreatedAt      string
}

type ImportRecord struct {
	ID         string
	SourcePath string
	Cohort     string
	Status     string
	RunID      string
	Error      string
	CreatedAt  string
	FinishedAt string
}

const (
	StatusQueued           = "queued"
	StatusRunning          = "running"
	StatusComplete         = "complete"
	StatusInterrupted      = "interrupted"
	StatusImportIncomplete = "import_incomplete"
)
