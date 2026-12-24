package orchestrator

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"flowforge/internal/brief"
	"flowforge/internal/config"
)

// RunStatus captures the overall orchestrator run state.
type RunStatus string

const (
	RunRunning     RunStatus = "running"
	RunPausedInfra RunStatus = "paused_infra"
	RunBlocked     RunStatus = "blocked"
	RunCompleted   RunStatus = "completed"
)

// TicketPhase tracks the exact deterministic state of one ticket inside a run.
type TicketPhase string

const (
	PhaseIdle          TicketPhase = "idle"
	PhaseImplementing  TicketPhase = "implementing"
	PhaseVerifying     TicketPhase = "verifying"
	PhaseReviewing     TicketPhase = "reviewing"
	PhaseRebasing      TicketPhase = "rebasing"
	PhaseDone          TicketPhase = "done"
	PhasePendingVerify TicketPhase = "pending_verify"
	PhaseBlocked       TicketPhase = "blocked"
)

// TicketRunState persists per-ticket execution progress in .flowforge/runs/.
type TicketRunState struct {
	ID                 string                `json:"id"`
	Phase              TicketPhase           `json:"phase"`
	Attempt            int                   `json:"attempt"`
	ReviewRound        int                   `json:"review_round"`
	IntegrationRetries int                   `json:"integration_retries,omitempty"`
	FallbackUsed       bool                  `json:"fallback_used,omitempty"`
	DispatchID         string                `json:"dispatch_id,omitempty"`
	ReviewerDispatchID string                `json:"reviewer_dispatch_id,omitempty"`
	Env                string                `json:"env,omitempty"`
	Agent              string                `json:"agent,omitempty"`
	Model              string                `json:"model,omitempty"`
	Effort             string                `json:"effort,omitempty"`
	WorktreePath       string                `json:"worktree_path,omitempty"`
	WorktreeMode       string                `json:"worktree_mode,omitempty"`
	WorktreeBackend    string                `json:"worktree_backend,omitempty"`
	WorktreeSelector   string                `json:"worktree_selector,omitempty"`
	BranchName         string                `json:"branch_name,omitempty"`
	TargetKey          string                `json:"target_key,omitempty"`
	TargetRepoRoot     string                `json:"target_repo_root,omitempty"`
	TargetBranch       string                `json:"target_branch,omitempty"`
	BaselineDirty      []string              `json:"baseline_dirty,omitempty"`
	BaseSHA            string                `json:"base_sha,omitempty"`
	HeadSHA            string                `json:"head_sha,omitempty"`
	LastVerifyLog      string                `json:"last_verify_log,omitempty"`
	LastVerifySummary  string                `json:"last_verify_summary,omitempty"`
	PriorFailures      []brief.FailureRecord `json:"prior_failures,omitempty"`
	Deferred           []string              `json:"deferred,omitempty"`
	BlockReason        string                `json:"block_reason,omitempty"`
}

// RunState is the transient JSON ledger stored at .flowforge/runs/<id>/state.json.
type RunState struct {
	ProposalID        string                     `json:"proposal_id"`
	OrcaRunID         string                     `json:"orca_run_id,omitempty"`
	Topology          string                     `json:"topology,omitempty"`
	OriginWorkspaceID string                     `json:"origin_workspace_id,omitempty"`
	IntegrationBranch string                     `json:"integration_branch"`
	Status            RunStatus                  `json:"status"`
	UpdatedAt         string                     `json:"updated_at"`
	Tickets           map[string]*TicketRunState `json:"tickets"`
	PauseReason       string                     `json:"pause_reason,omitempty"`
}

// SanitizeProposalID turns a proposal ID like "2026/12/cart" into a flat directory name.
func SanitizeProposalID(proposalID string) string {
	s := strings.ReplaceAll(proposalID, "/", "--")
	s = strings.ReplaceAll(s, "\\", "--")
	return strings.TrimSpace(s)
}

// RunDir returns .flowforge/runs/<sanitized-id>/.
func RunDir(projectRoot, proposalID string) string {
	return filepath.Join(projectRoot, config.ConfigDirName, "runs", SanitizeProposalID(proposalID))
}

// StatePath returns .flowforge/runs/<sanitized-id>/state.json.
func StatePath(projectRoot, proposalID string) string {
	return filepath.Join(RunDir(projectRoot, proposalID), "state.json")
}

// LoadOrNewState reads an existing run state or creates a fresh one.
func LoadOrNewState(projectRoot, proposalID, integrationBranch string) (*RunState, bool, error) {
	p := StatePath(projectRoot, proposalID)
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &RunState{
				ProposalID:        proposalID,
				IntegrationBranch: integrationBranch,
				Status:            RunRunning,
				UpdatedAt:         time.Now().UTC().Format(time.RFC3339),
				Tickets:           map[string]*TicketRunState{},
			}, false, nil
		}
		return nil, false, fmt.Errorf("read run state %s: %w", p, err)
	}
	var st RunState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, false, fmt.Errorf("parse run state %s: %w", p, err)
	}
	if st.Tickets == nil {
		st.Tickets = map[string]*TicketRunState{}
	}
	if st.IntegrationBranch == "" {
		st.IntegrationBranch = integrationBranch
	}
	return &st, true, nil
}

// TicketState returns (initializing if absent) the TicketRunState for ticketID.
func (s *RunState) TicketState(ticketID string) *TicketRunState {
	if s.Tickets == nil {
		s.Tickets = map[string]*TicketRunState{}
	}
	ts, ok := s.Tickets[ticketID]
	if !ok {
		ts = &TicketRunState{
			ID:    ticketID,
			Phase: PhaseIdle,
		}
		s.Tickets[ticketID] = ts
	}
	return ts
}

// Save writes state.json atomically.
func (s *RunState) Save(projectRoot string) error {
	s.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	p := StatePath(projectRoot, s.ProposalID)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
