package tracker

import "time"

// Status represents the lifecycle status of a v6 ticket.
type Status string

const (
	StatusDraft         Status = "draft"
	StatusOpen          Status = "open"
	StatusInProgress    Status = "in_progress"
	StatusVerifying     Status = "verifying"
	StatusBlocked       Status = "blocked"
	StatusPendingVerify Status = "pending_verify"
	StatusNeedsRepair   Status = "needs_repair"
	StatusDone          Status = "done"
	StatusSuperseded    Status = "superseded"
	StatusCancelled     Status = "cancelled"

	// Legacy status aliases kept solely for normalizing older ticket headers.
	StatusNeedsTriage   Status = "needs-triage"
	StatusNeedsInfo     Status = "needs-info"
	StatusReadyForAgent Status = "ready-for-agent"
	StatusReadyForHuman Status = "ready-for-human"
	StatusClaimed       Status = "claimed"
	StatusResolved      Status = "resolved"
	StatusClosed        Status = "closed"
	StatusWontfix       Status = "wontfix"
)

// NormalizeStatus maps legacy hyphenated/synonym status strings to canonical v6 values.
func NormalizeStatus(s Status) Status {
	switch s {
	case "pending-verify":
		return StatusPendingVerify
	case "needs-repair":
		return StatusNeedsRepair
	case "in-progress":
		return StatusInProgress
	case StatusClosed, StatusResolved:
		return StatusDone
	case StatusWontfix:
		return StatusCancelled
	case StatusReadyForAgent:
		return StatusOpen
	case StatusClaimed:
		return StatusInProgress
	case StatusNeedsTriage, StatusNeedsInfo, StatusReadyForHuman:
		return StatusDraft
	case "":
		return StatusOpen
	default:
		return s
	}
}

// IsTerminal returns true if the status represents a finished ticket.
func (s Status) IsTerminal() bool {
	switch NormalizeStatus(s) {
	case StatusDone, StatusSuperseded, StatusCancelled:
		return true
	default:
		return false
	}
}

// IsExecutable returns true if the ticket is eligible for dispatch when DAG blockers clear.
func (s Status) IsExecutable() bool {
	return NormalizeStatus(s) == StatusOpen
}

// Issue represents a v6 ticket parsed from Markdown + YAML frontmatter.
type Issue struct {
	ID               string    `json:"id"`
	Slug             string    `json:"slug"`
	FilePath         string    `json:"file_path"`
	ProposalDir      string    `json:"proposal_dir,omitempty"`
	Feature          string    `json:"feature"` // proposal ID (e.g. 2026/12/slug or flat slug)
	Title            string    `json:"title"`
	Status           Status    `json:"status"`
	Type             string    `json:"type"`
	BlockedBy        []string  `json:"blocked_by"`
	Assignee         string    `json:"assignee,omitempty"`
	Labels           []string  `json:"labels,omitempty"`
	Capability       string    `json:"capability,omitempty"`
	Mode             string    `json:"mode,omitempty"`       // guided (default) | autonomous
	VerifyEnv        string    `json:"verify_env,omitempty"` // auto (default) | real-auto | local-physical
	StandardsChecked bool      `json:"standards_checked,omitempty"`
	DesignRev        int       `json:"design_rev,omitempty"`
	TicketRev        int       `json:"ticket_rev,omitempty"`
	RepairOf         string    `json:"repair_of,omitempty"`
	RepairedBy       []string  `json:"repaired_by,omitempty"`
	SupersededBy     string    `json:"superseded_by,omitempty"`
	BlockedReason    string    `json:"blocked_reason,omitempty"`
	WriteSet         []string  `json:"write_set,omitempty"`
	ProtectedTests   []string  `json:"protected_tests,omitempty"`
	VerifyCmd        []string  `json:"verify_cmd,omitempty"`
	CommitSHA        string    `json:"commit_sha,omitempty"`
	VerifiedAt       string    `json:"verified_at,omitempty"`
	UpstreamChanged  bool      `json:"upstream_changed,omitempty"`
	Body             string    `json:"body,omitempty"`
	ModTime          time.Time `json:"mod_time"`
}

// EffectiveMode returns the ticket execution mode ("guided" by default).
func (i *Issue) EffectiveMode() string {
	if i.Mode == "autonomous" {
		return "autonomous"
	}
	return "guided"
}

// EffectiveVerifyEnv returns the verification environment ("auto" by default).
func (i *Issue) EffectiveVerifyEnv() string {
	switch i.VerifyEnv {
	case "real-auto", "local-physical":
		return i.VerifyEnv
	default:
		return "auto"
	}
}

// IssueGraph represents the DAG of tickets across or within proposals.
type IssueGraph struct {
	Issues map[string]*Issue
	Edges  map[string]map[string]bool
}

// CheckResult represents the diagnostic result of dependency validation.
type CheckResult struct {
	HasCycles   bool       `json:"has_cycles"`
	Cycles      [][]string `json:"cycles"`
	Dangling    []Dangling `json:"dangling"`
	SelfBlocked []string   `json:"self_blocked"`
}

// Dangling represents a reference to a non-existent blocker.
type Dangling struct {
	IssueID   string `json:"issue_id"`
	BlockerID string `json:"blocker_id"`
}

// FrontierResult classifies non-terminal tickets by scheduling eligibility.
type FrontierResult struct {
	Ready           []*Issue      `json:"ready"`
	InProgress      []*Issue      `json:"in_progress"`
	PendingVerify   []*Issue      `json:"pending_verify"`
	NeedsRepair     []*Issue      `json:"needs_repair"`
	Draft           []*Issue      `json:"draft"`
	UpstreamChanged []*Issue      `json:"upstream_changed"`
	Blocked         []BlockedInfo `json:"blocked"`
}

// BlockedInfo details why an executable ticket is waiting on blockers.
type BlockedInfo struct {
	Issue     *Issue   `json:"issue"`
	WaitingOn []string `json:"waiting_on"`
}
