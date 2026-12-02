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
