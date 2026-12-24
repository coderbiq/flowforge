package orca

// InstalledAgent describes one CLI agent available on an Orca host.
type InstalledAgent struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// AgentModelEntry describes one model available for an agent.
type AgentModelEntry struct {
	ID            string `json:"id"`
	ResolvedModel string `json:"resolvedModel,omitempty"`
	Label         string `json:"label,omitempty"`
	IsDefault     bool   `json:"isDefault,omitempty"`
}

// AgentModelInfo groups available models under one agent ID.
type AgentModelInfo struct {
	Agent  string            `json:"agent"`
	Origin string            `json:"origin,omitempty"`
	Models []AgentModelEntry `json:"models"`
}

// WorkerStartRequest configures launching one supervised Orca worker.
type WorkerStartRequest struct {
	RunID      string
	On         string // "" or "local" runs locally; otherwise saved remote env name
	Repo       string
	Worktree   string // selector | "new-child" | "new-top-level" | "current"
	BaseBranch string
	Name       string
	Setup      string // "run" | "skip" | "inherit"
	Agent      string
	Model      string // ALWAYS forwarded explicitly when non-empty
	Effort     string // forwarded when non-empty and != "inherit"
	SpecFile   string
	TimeoutMS  int
	TaskTitle  string
}

// WorkerStartReceipt summarizes the started worker dispatch.
type WorkerStartReceipt struct {
	DispatchID   string `json:"dispatchId"`
	RunID        string `json:"runId,omitempty"`
	Worktree     string `json:"worktree,omitempty"`
	WorktreePath string `json:"worktreePath,omitempty"`
	Branch       string `json:"branch,omitempty"`
	Terminal     string `json:"terminal,omitempty"`
	Raw          string `json:"-"`
}

// WorktreeInfo summarizes `orca worktree show`.
type WorktreeInfo struct {
	ID          string `json:"id"`
	RepoID      string `json:"repoId,omitempty"`
	Path        string `json:"path"`
	Branch      string `json:"branch,omitempty"`
	Head        string `json:"head,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
}

// CheckWaitRequest configures waiting on an Orca orchestration inbox.
type CheckWaitRequest struct {
	RunID     string
	Types     []string
	TimeoutMS int
}

// InboxMessage is one message returned by `orca orchestration check`.
type InboxMessage struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	From    string `json:"from,omitempty"`
	Subject string `json:"subject,omitempty"`
	Body    string `json:"body,omitempty"`
}

// CheckDelivery wraps a batch returned by `orca orchestration check`.
type CheckDelivery struct {
	DeliveryID string         `json:"deliveryId,omitempty"`
	Messages   []InboxMessage `json:"messages"`
	TimedOut   bool           `json:"timedOut,omitempty"`
}

// AgentWaitInfo reports a worker parked on a human prompt.
type AgentWaitInfo struct {
	Kind     string `json:"kind,omitempty"`
	Evidence string `json:"evidence,omitempty"`
	Prompt   string `json:"prompt,omitempty"`
}

// WorkerStatus summarizes `orca orchestration worker-show`.
type WorkerStatus struct {
	DispatchID string         `json:"dispatchId"`
	State      string         `json:"state"`
	Settled    bool           `json:"settled"`
	Failed     bool           `json:"failed"`
	AgentWait  *AgentWaitInfo `json:"agentWait,omitempty"`
	Worktree   string         `json:"worktree,omitempty"`
	Summary    string         `json:"summary,omitempty"`
}
