package orchestrator

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"flowforge/internal/brief"
	"flowforge/internal/config"
	"flowforge/internal/orca"
	"flowforge/internal/tracker"
	"flowforge/internal/verify"
)

// VerifyOutcome summarizes one deterministic Gate 1 / Gate 3 verification run.
type VerifyOutcome struct {
	Passed              bool
	ExitCode            int
	BreakerTripped      bool
	OutOfWriteSet       []string
	ProtectedViolations []string
	Summary             string
	LogPath             string
	LogTail             string
}

// VerifyFunc executes deterministic verification for one ticket in workdir.
type VerifyFunc func(ctx context.Context, projectRoot, workdir string, ticket *tracker.Issue, baseSHA string, resetBreaker bool) (VerifyOutcome, error)

// RunOptions configures one invocation of Engine.Run.
type RunOptions struct {
	ProposalsRoot string
	ProposalQuery string
	Concurrency   int
	Resume        bool
	ResetTicket   string
	DryRun        bool
	LocalOnly     bool
	NoReview      bool
}

// RunReport is the concise final summary emitted by Engine.Run.
type RunReport struct {
	ProposalID        string   `json:"proposal_id"`
	Status            string   `json:"status"`
	IntegrationBranch string   `json:"integration_branch"`
	ClosedTickets     []string `json:"closed_tickets,omitempty"`
	PendingVerify     []string `json:"pending_verify,omitempty"`
	BlockedTickets    []string `json:"blocked_tickets,omitempty"`
	DeferredCount     int      `json:"deferred_count"`
	EvidencePath      string   `json:"evidence_path,omitempty"`
	PauseReason       string   `json:"pause_reason,omitempty"`
}

// Engine drives a proposal's DAG deterministically through Orca workers and gates.
type Engine struct {
	ProjectRoot string
	Config      *config.Config
	Orca        orca.Client
	Verify      VerifyFunc
	Out         io.Writer
	WaitPollMS  int // optional override for CheckWait timeout
}

// DefaultVerify runs internal/verify (commands + BaseSHA..HEAD guard + SHA-256 breaker).
func DefaultVerify(ctx context.Context, projectRoot, workdir string, ticket *tracker.Issue, baseSHA string, resetBreaker bool) (VerifyOutcome, error) {
	outcome := VerifyOutcome{Passed: true}
	var cmdList [][]string
	for _, raw := range ticket.VerifyCmd {
		if argv := verify.ParseCommandArgv(raw); len(argv) > 0 {
			cmdList = append(cmdList, argv)
		}
	}
	if len(cmdList) == 0 {
		return outcome, nil
	}
	var joined []string
	for _, argv := range cmdList {
		joined = append(joined, verify.NormalizeCommand(strings.Join(argv, " ")))
	}
	cmdKey := strings.Join(joined, " && ")
	ticketRel := ticket.FilePath
	if rel, err := filepath.Rel(projectRoot, ticket.FilePath); err == nil {
		ticketRel = filepath.ToSlash(rel)
	}

	breaker, err := verify.LoadBreaker(projectRoot)
	if err != nil {
		return outcome, err
	}
	bKey := verify.BreakerKey(ticketRel, cmdKey)
	fp := verify.TreeFingerprint(workdir)
	chk := breaker.Check(bKey, fp, 3, resetBreaker)
	if saveErr := breaker.Save(); saveErr != nil {
		return outcome, saveErr
	}
	if chk.Refused {
		outcome.Passed = false
		outcome.ExitCode = 3
		outcome.BreakerTripped = true
		outcome.Summary = fmt.Sprintf("breaker tripped after %d failures on `%s`", chk.Count, cmdKey)
		return outcome, nil
	}

	rules := verify.GuardRules{
		WriteSet:       ticket.WriteSet,
		ProtectedTests: ticket.ProtectedTests,
		BaseSHA:        baseSHA,
	}
	head, _ := HeadSHA(ctx, workdir)
	var last *verify.Result
	for _, argv := range cmdList {
		res, runErr := verify.RunCommand(ctx, verify.Options{
			ProjectRoot: workdir,
			Feature:     verify.FeatureForTicket(ticket.FilePath),
			TicketStem:  verify.TicketStem(ticket.FilePath),
			Command:     argv,
			GitHead:     shortID(head),
		})
		if runErr != nil {
			return outcome, runErr
		}
		last = res
		if res.ExitCode != 0 {
			break
		}
	}
	outcome.LogPath = last.LogPath
	outcome.LogTail = tailLines(last.Output, 40)
	outcome.Summary = verify.FormatSummaryWithHead(last.Output, last.LogPath, shortID(head), 180)
	outcome.ExitCode = last.ExitCode

	if last.ExitCode != 0 {
		_, tripped := breaker.RecordFailure(bKey, verify.TreeFingerprint(workdir), last.LogPath, last.ExitCode, 3)
		_ = breaker.Save()
		outcome.Passed = false
		outcome.BreakerTripped = tripped
		if tripped {
			outcome.ExitCode = 3
		}
		return outcome, nil
	}

	breaker.RecordSuccess(bKey)
	_ = breaker.Save()

	ws, err := verify.InspectWorkspaceWithRules(workdir, ticket.FilePath, rules)
	if err != nil {
		return outcome, err
	}
	outcome.OutOfWriteSet = ws.OutOfWriteSet
	outcome.ProtectedViolations = ws.ProtectedViolations
	if len(ws.OutOfWriteSet) > 0 || len(ws.ProtectedViolations) > 0 {
		outcome.Passed = false
		outcome.ExitCode = 4
		outcome.Summary = fmt.Sprintf("guard violation (out_of_write_set=%v, protected_violations=%v)", ws.OutOfWriteSet, ws.ProtectedViolations)
	}
	return outcome, nil
}

// Run executes the deterministic DAG orchestration loop for one proposal.
func (e *Engine) Run(ctx context.Context, opts RunOptions) (*RunReport, error) {
	if e.Out == nil {
		e.Out = io.Discard
	}
	if e.Verify == nil {
		e.Verify = DefaultVerify
	}
	concurrency := opts.Concurrency
	if concurrency <= 0 {
		concurrency = 2
	}
	proposalsRoot := opts.ProposalsRoot
	if proposalsRoot == "" {
		proposalsRoot = e.Config.ProposalsDir(e.ProjectRoot)
	}

	// Step A: Load proposal & tickets, run preflight checks.
	cat, err := tracker.DiscoverArtifactsWithConfig(proposalsRoot, tracker.Options{
		IncludeAllProposals: true,
		MaxActiveTickets:    e.Config.Plan.MaxActiveTickets,
		ValidCapabilities:   e.Config.ValidCapabilities(),
	})
	if err != nil {
		return nil, err
	}
	prop, err := tracker.ResolveProposal(cat.Proposals, opts.ProposalQuery)
	if err != nil {
		return nil, err
	}
	tickets := ticketsForProposal(cat.Tickets, prop.ID)
	graph := tracker.BuildGraph(tickets)
	depCheck := graph.CheckDependencies()
	if depCheck.HasCycles || len(depCheck.SelfBlocked) > 0 || len(depCheck.Dangling) > 0 {
		return nil, fmt.Errorf("preflight DAG check failed (cycles=%v self=%v dangling=%v)", depCheck.HasCycles, depCheck.SelfBlocked, depCheck.Dangling)
	}
	for _, t := range tickets {
		if t.UpstreamChanged {
			return nil, fmt.Errorf("preflight blocked: ticket %s has upstream-changed (design.md rev=%d > ticket design_rev=%d); triage before running", t.ID, prop.DesignRevision, t.DesignRev)
		}
	}

	routing, _, err := config.EffectiveRoutingForProject(e.Config, e.ProjectRoot)
	if err != nil {
		return nil, err
	}

	branch, err := CurrentBranch(ctx, e.ProjectRoot)
	if err != nil {
		return nil, fmt.Errorf("inspecting git branch: %w", err)
	}

	// Step B: Load/initialize state and handle --reset-ticket.
	state, _, err := LoadOrNewState(e.ProjectRoot, prop.ID, branch)
	if err != nil {
		return nil, err
	}
	if opts.ResetTicket != "" {
		ts := state.TicketState(opts.ResetTicket)
		ts.Attempt = 0
		ts.ReviewRound = 0
		ts.IntegrationRetries = 0
		ts.FallbackUsed = false
		ts.BlockReason = ""
		ts.DispatchID = ""
		ts.ReviewerDispatchID = ""
		ts.Phase = PhaseIdle
		if t := findTicket(tickets, opts.ResetTicket); t != nil {
			_ = tracker.MutateTicketFrontmatter(t.FilePath, func(fm map[string]any) {
				fm["status"] = string(tracker.StatusOpen)
				delete(fm, "blocked_reason")
			})
			t.Status = tracker.StatusOpen
			t.BlockedReason = ""
			// Clear verify breaker for this ticket.
			if br, berr := verify.LoadBreaker(e.ProjectRoot); berr == nil {
				for _, raw := range t.VerifyCmd {
					if rel, rerr := filepath.Rel(e.ProjectRoot, t.FilePath); rerr == nil {
						br.RecordSuccess(verify.BreakerKey(filepath.ToSlash(rel), verify.NormalizeCommand(raw)))
					}
				}
				_ = br.Save()
			}
		}
		state.Status = RunRunning
		state.PauseReason = ""
		if err := state.Save(e.ProjectRoot); err != nil {
			return nil, err
		}
	}

	if opts.DryRun {
		fr := tracker.BuildGraph(tickets).ComputeFrontier()
		report := &RunReport{
			ProposalID:        prop.ID,
			Status:            "dry-run",
			IntegrationBranch: state.IntegrationBranch,
		}
		fmt.Fprintf(e.Out, "[dry-run] Proposal %s | branch=%s | ready=%d | blocked=%d\n", prop.ID, state.IntegrationBranch, len(fr.Ready), len(fr.Blocked))
		for _, r := range fr.Ready {
			rt, ok := config.ResolveCapability(routing, r.Capability)
			if !ok {
				rt = config.RouteRule{Agent: "default", Env: "local"}
			}
			fmt.Fprintf(e.Out, "  READY %s (%s) → %s/%s model=%s env=%s\n", r.ID, r.Title, rt.Env, rt.Agent, rt.Model, rt.Env)
		}
		return report, nil
	}

	if e.Orca == nil {
		return nil, fmt.Errorf("orca client is required for non-dry-run execution")
	}

	if state.OrcaRunID != "" {
		if err := e.Orca.RunUse(ctx, state.OrcaRunID); err != nil {
			if orca.IsInfraError(err) {
				state.Status = RunPausedInfra
				state.PauseReason = err.Error()
				_ = state.Save(e.ProjectRoot)
				return e.buildReport(prop, tickets, state), nil
			}
			low := strings.ToLower(err.Error())
			if strings.Contains(low, "not_found") || strings.Contains(low, "not found") || strings.Contains(low, "unknown run") {
				state.OrcaRunID = ""
			} else {
				return nil, err
			}
		}
	}
	if state.OrcaRunID == "" {
		runID, err := e.Orca.RunCreate(ctx, fmt.Sprintf("FlowForge %s", prop.ID))
		if err != nil {
			if orca.IsInfraError(err) {
				state.Status = RunPausedInfra
				state.PauseReason = err.Error()
				_ = state.Save(e.ProjectRoot)
				return e.buildReport(prop, tickets, state), nil
			}
			return nil, err
		}
		state.OrcaRunID = runID
		_ = state.Save(e.ProjectRoot)
	}
	state.Status = RunRunning
	state.PauseReason = ""

	// Step C: Deterministic loop.
	for {
		// Reload tickets so external edits or repair tickets are visible.
		freshCat, err := tracker.DiscoverArtifactsWithConfig(proposalsRoot, tracker.Options{IncludeAllProposals: true, SkipRoadmapCheck: true})
		if err != nil {
			return nil, err
		}
		tickets = ticketsForProposal(freshCat.Tickets, prop.ID)
		e.autoHealRepairedTickets(tickets)

		fr := tracker.BuildGraph(tickets).ComputeFrontier()

		// Collect active in-flight tickets from state.
		var inFlight []*tracker.Issue
		for _, t := range tickets {
			ts := state.Tickets[t.ID]
			if ts != nil && (ts.Phase == PhaseImplementing || ts.Phase == PhaseVerifying || ts.Phase == PhaseReviewing || ts.Phase == PhaseRebasing) && !t.Status.IsTerminal() {
				inFlight = append(inFlight, t)
			}
		}

		// Dispatch non-overlapping Ready tickets up to concurrency.
		dispatchedAny := false
		for _, candidate := range fr.Ready {
			if len(inFlight) >= concurrency {
				break
			}
			if e.overlapsAny(candidate, inFlight) {
				continue
			}
			if err := e.dispatchImplementer(ctx, prop, candidate, state, routing, opts.LocalOnly); err != nil {
				if orca.IsInfraError(err) {
					state.Status = RunPausedInfra
					state.PauseReason = err.Error()
					_ = state.Save(e.ProjectRoot)
					fmt.Fprintf(e.Out, "PAUSED (infra/quota): %v\nResume after switching model-set or restoring host: flowforge run %s --resume\n", err, prop.ID)
					return e.buildReport(prop, tickets, state), nil
				}
				return nil, err
			}
			inFlight = append(inFlight, candidate)
			dispatchedAny = true
		}

		if len(inFlight) == 0 && !dispatchedAny {
			break
		}

		// Advance each in-flight ticket deterministically.
		progressed := false
		for _, t := range inFlight {
			ts := state.TicketState(t.ID)
			switch ts.Phase {
			case PhaseImplementing:
				paused, err := e.pollAndAdvanceImplement(ctx, prop, t, ts, state, routing, opts)
				if err != nil {
					if orca.IsInfraError(err) {
						state.Status = RunPausedInfra
						state.PauseReason = err.Error()
						_ = state.Save(e.ProjectRoot)
						return e.buildReport(prop, tickets, state), nil
					}
					return nil, err
				}
				if !paused {
					progressed = true
				}
			case PhaseVerifying:
				if err := e.runVerifyGate(ctx, prop, t, ts, state, routing, opts); err != nil {
					return nil, err
				}
				progressed = true
			case PhaseReviewing:
				paused, err := e.runReviewGate(ctx, prop, t, ts, state, routing, opts)
				if err != nil {
					if orca.IsInfraError(err) {
						state.Status = RunPausedInfra
						state.PauseReason = err.Error()
						_ = state.Save(e.ProjectRoot)
						return e.buildReport(prop, tickets, state), nil
					}
					return nil, err
				}
				if !paused {
					progressed = true
				}
			case PhaseRebasing:
				if err := e.runRebaseAndIntegrate(ctx, prop, t, ts, state, tickets); err != nil {
					return nil, err
				}
				progressed = true
			}
			_ = state.Save(e.ProjectRoot)
		}

		if !progressed {
			waitMS := e.WaitPollMS
			if waitMS <= 0 {
				waitMS = 5000
			}
			_, err := e.Orca.CheckWait(ctx, orca.CheckWaitRequest{
				RunID:     state.OrcaRunID,
				Types:     []string{"worker_done", "question", "escalation"},
				TimeoutMS: waitMS,
			})
			if err != nil {
				if orca.IsInfraError(err) {
					state.Status = RunPausedInfra
					state.PauseReason = err.Error()
					_ = state.Save(e.ProjectRoot)
					return e.buildReport(prop, tickets, state), nil
				}
				// Back off briefly on non-infra check errors to avoid tight CPU spin.
				backoffMS := min(waitMS, 1000)
				if backoffMS > 0 {
					timer := time.NewTimer(time.Duration(backoffMS) * time.Millisecond)
					select {
					case <-ctx.Done():
						timer.Stop()
						return e.buildReport(prop, tickets, state), ctx.Err()
					case <-timer.C:
					}
				}
			}
		}
	}

	// Finalize status & durable EVIDENCE.md.
	allTerminal := true
	anyBlocked := false
	for _, t := range tickets {
		st := tracker.NormalizeStatus(t.Status)
		if !st.IsTerminal() {
			allTerminal = false
		}
		if st == tracker.StatusBlocked {
			anyBlocked = true
		}
	}
	switch {
	case allTerminal:
		state.Status = RunCompleted
	case anyBlocked:
		state.Status = RunBlocked
	default:
		state.Status = RunBlocked
	}
	_ = state.Save(e.ProjectRoot)
	evPath, _ := WriteProposalEvidence(prop, tickets, state)
	rep := e.buildReport(prop, tickets, state)
	rep.EvidencePath = evPath
	return rep, nil
}

func (e *Engine) dispatchImplementer(ctx context.Context, prop *tracker.Proposal, t *tracker.Issue, state *RunState, routing map[string]config.RouteRule, localOnly bool) error {
	ts := state.TicketState(t.ID)
	capName := t.Capability
	if capName == "" {
		capName = "backend"
	}
	route, ok := config.ResolveCapability(routing, capName)
	if !ok {
		route = config.RouteRule{Agent: "codex", Env: "local", Worktree: "isolated", MaxAttempts: config.DefaultRouteMaxAttempts, MaxRounds: config.DefaultRouteMaxRounds, TimeoutSec: config.DefaultRouteTimeoutSec}
	} else {
		route = route.Normalize(e.Config.Orca.DefaultEnv)
	}
	if localOnly {
		route.Env = "local"
	}

	// If ticket already has a live dispatch on resume, re-attach instead of re-spending.
	if ts.DispatchID != "" && ts.Phase == PhaseImplementing {
		return nil
	}

	// Prepare local isolated worktree when running locally unless policy is shared/current.
	if ts.WorktreePath == "" {
		baseSHA, err := HeadSHA(ctx, e.ProjectRoot)
		if err != nil {
			return err
		}
		ts.BaseSHA = baseSHA
		if strings.EqualFold(route.Env, "local") {
			if isSharedWorktreePolicy(route.Worktree) {
				ts.WorktreePath = e.ProjectRoot
				ts.BranchName = ""
			} else {
				wtDir := filepath.Join(RunDir(e.ProjectRoot, prop.ID), "worktrees", t.ID)
				branchName := fmt.Sprintf("ff/%s/%s", prop.Slug, t.ID)
				_ = os.MkdirAll(filepath.Dir(wtDir), 0o755)
				if err := CreateWorktree(ctx, e.ProjectRoot, wtDir, branchName, state.IntegrationBranch); err != nil {
					return fmt.Errorf("create local worktree for %s: %w", t.ID, err)
				}
				ts.WorktreePath = wtDir
				ts.BranchName = branchName
			}
		} else {
			ts.WorktreePath = e.ProjectRoot
			ts.BranchName = fmt.Sprintf("ff/%s/%s", prop.Slug, t.ID)
		}
	}

	ts.Attempt++
	ts.Env = route.Env
	ts.Agent = route.Agent
	ts.Model = route.Model
	ts.Effort = route.Effort

	briefText, err := brief.CompileImplementBrief(brief.ImplementBriefOptions{
		Ticket:        t,
		Branch:        ts.BranchName,
		BaseSHA:       ts.BaseSHA,
		Attempt:       ts.Attempt,
		PriorFailures: ts.PriorFailures,
	})
	if err != nil {
		return err
	}
	briefPath := filepath.Join(RunDir(e.ProjectRoot, prop.ID), "briefs", fmt.Sprintf("%s-attempt-%d.md", t.ID, ts.Attempt))
	if err := os.MkdirAll(filepath.Dir(briefPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(briefPath, []byte(briefText), 0o644); err != nil {
		return err
	}

	startReq := e.buildImplementStartReq(route.Env, route.Worktree, ts.WorktreePath, state.IntegrationBranch, prop.Slug, t.ID, fmt.Sprintf("%s: %s", t.ID, t.Title), route.Agent, route.Model, route.Effort, briefPath, route.TimeoutSec, state.OrcaRunID, "")
	receipt, err := e.Orca.WorkerStart(ctx, startReq)
	if err != nil {
		if orca.IsInfraError(err) {
			// NEVER penalize Attempt on infra/429 error!
			ts.Attempt--
			if route.Fallback != nil && !ts.FallbackUsed {
				ts.FallbackUsed = true
				fb := *route.Fallback
				if fb.Env == "" {
					fb.Env = route.Env
				}
				fbWorktreePath := ts.WorktreePath
				fbBranchName := ts.BranchName
				if strings.EqualFold(fb.Env, "local") && !isSharedWorktreePolicy(route.Worktree) && fbWorktreePath == e.ProjectRoot {
					wtDir := filepath.Join(RunDir(e.ProjectRoot, prop.ID), "worktrees", t.ID)
					branchName := fmt.Sprintf("ff/%s/%s", prop.Slug, t.ID)
					_ = os.MkdirAll(filepath.Dir(wtDir), 0o755)
					if wtErr := CreateWorktree(ctx, e.ProjectRoot, wtDir, branchName, state.IntegrationBranch); wtErr == nil {
						fbWorktreePath = wtDir
						fbBranchName = branchName
					} else {
						return fmt.Errorf("create local fallback worktree for %s: %w", t.ID, wtErr)
					}
				}
				fbReq := e.buildImplementStartReq(fb.Env, route.Worktree, fbWorktreePath, state.IntegrationBranch, prop.Slug, t.ID, fmt.Sprintf("%s: %s (fallback)", t.ID, t.Title), fb.Agent, fb.Model, fb.Effort, briefPath, route.TimeoutSec, state.OrcaRunID, "-fb")
				fbReceipt, fbErr := e.Orca.WorkerStart(ctx, fbReq)
				if fbErr == nil {
					ts.Attempt++
					ts.Env = fb.Env
					ts.Agent = fb.Agent
					ts.Model = fb.Model
					ts.Effort = fb.Effort
					ts.WorktreePath = fbWorktreePath
					ts.BranchName = fbBranchName
					receipt = fbReceipt
					err = nil
				} else {
					err = fbErr
				}
			}
			if err != nil {
				return err
			}
		} else {
			return err
		}
	}

	ts.DispatchID = receipt.DispatchID
	if receipt.Worktree != "" && !strings.EqualFold(route.Env, "local") {
		ts.WorktreePath = receipt.Worktree
	}
	ts.Phase = PhaseImplementing
	_ = tracker.MutateTicketFrontmatter(t.FilePath, func(fm map[string]any) {
		fm["status"] = string(tracker.StatusInProgress)
	})
	t.Status = tracker.StatusInProgress
	return state.Save(e.ProjectRoot)
}

func (e *Engine) pollAndAdvanceImplement(ctx context.Context, prop *tracker.Proposal, t *tracker.Issue, ts *TicketRunState, state *RunState, routing map[string]config.RouteRule, opts RunOptions) (bool, error) {
	st, err := e.Orca.WorkerShow(ctx, ts.Env, ts.DispatchID)
	if err != nil {
		return false, err
	}
	if st.AgentWait != nil {
		e.markBlocked(t, ts, "needs-human-input: "+nonEmpty(st.AgentWait.Prompt, st.AgentWait.Kind))
		return false, nil
	}
	if !st.Settled {
		return true, nil
	}
	if st.Failed {
		ts.PriorFailures = append(ts.PriorFailures, brief.FailureRecord{
			Attempt: ts.Attempt,
			Kind:    "worker",
			Summary: nonEmpty(st.Summary, "worker reported failure"),
		})
		_ = e.Orca.WorkerRelease(ctx, ts.Env, ts.DispatchID)
		ts.DispatchID = ""
		route, _ := config.ResolveCapability(routing, nonEmpty(t.Capability, "backend"))
		route = route.Normalize(e.Config.Orca.DefaultEnv)
		if ts.Attempt >= route.MaxAttempts {
			e.markBlocked(t, ts, fmt.Sprintf("max attempts (%d) reached after worker failure", route.MaxAttempts))
			return false, nil
		}
		return false, e.dispatchImplementer(ctx, prop, t, state, routing, opts.LocalOnly)
	}
	_ = e.Orca.WorkerRelease(ctx, ts.Env, ts.DispatchID)
	ts.DispatchID = ""
	ts.Phase = PhaseVerifying
	if head, herr := HeadSHA(ctx, ts.WorktreePath); herr == nil {
		ts.HeadSHA = head
	}
	return false, nil
}

func (e *Engine) runVerifyGate(ctx context.Context, prop *tracker.Proposal, t *tracker.Issue, ts *TicketRunState, state *RunState, routing map[string]config.RouteRule, opts RunOptions) error {
	out, err := e.Verify(ctx, e.ProjectRoot, ts.WorktreePath, t, ts.BaseSHA, false)
	if err != nil {
		e.markBlocked(t, ts, "verify error: "+err.Error())
		return nil
	}
	ts.LastVerifyLog = out.LogPath
	ts.LastVerifySummary = out.Summary
	if out.Passed {
		if opts.NoReview || e.Config.ShouldSkipReview(t.Capability) {
			ts.Phase = PhaseRebasing
		} else {
			ts.Phase = PhaseReviewing
		}
		return nil
	}

	details := append([]string(nil), out.OutOfWriteSet...)
	for _, pv := range out.ProtectedViolations {
		details = append(details, "protected_tests violated: "+pv)
	}
	ts.PriorFailures = append(ts.PriorFailures, brief.FailureRecord{
		Attempt:  ts.Attempt,
		Kind:     "verify",
		ExitCode: out.ExitCode,
		Summary:  out.Summary,
		Details:  details,
		LogTail:  out.LogTail,
	})
	route, _ := config.ResolveCapability(routing, nonEmpty(t.Capability, "backend"))
	route = route.Normalize(e.Config.Orca.DefaultEnv)
	if out.BreakerTripped || ts.Attempt >= route.MaxAttempts {
		reason := out.Summary
		if out.BreakerTripped {
			reason = "verify-breaker: " + reason
		} else {
			reason = fmt.Sprintf("max attempts (%d): %s", route.MaxAttempts, reason)
		}
		e.markBlocked(t, ts, reason)
		return nil
	}
	ts.Phase = PhaseIdle
	return e.dispatchImplementer(ctx, prop, t, state, routing, opts.LocalOnly)
}

func (e *Engine) runReviewGate(ctx context.Context, prop *tracker.Proposal, t *tracker.Issue, ts *TicketRunState, state *RunState, routing map[string]config.RouteRule, opts RunOptions) (bool, error) {
	revCap := "reviewer"
	if strings.EqualFold(t.Capability, "frontend") {
		if _, ok := routing["frontend_reviewer"]; ok {
			revCap = "frontend_reviewer"
		}
	}
	route, ok := config.ResolveCapability(routing, revCap)
	if !ok {
		route = config.RouteRule{Agent: "codex", Env: "local", TimeoutSec: 900, MaxRounds: config.DefaultRouteMaxRounds}
	} else {
		route = route.Normalize(e.Config.Orca.DefaultEnv)
	}
	if opts.LocalOnly {
		route.Env = "local"
	}

	if ts.ReviewerDispatchID == "" {
		ts.ReviewRound++
		revBrief, err := brief.CompileReviewBrief(brief.ReviewBriefOptions{
			Ticket:  t,
			BaseSHA: ts.BaseSHA,
			HeadSHA: ts.HeadSHA,
			Round:   ts.ReviewRound,
		})
		if err != nil {
			return false, err
		}
		briefPath := filepath.Join(RunDir(e.ProjectRoot, prop.ID), "briefs", fmt.Sprintf("%s-review-%d.md", t.ID, ts.ReviewRound))
		_ = os.MkdirAll(filepath.Dir(briefPath), 0o755)
		if err := os.WriteFile(briefPath, []byte(revBrief), 0o644); err != nil {
			return false, err
		}
		revWorktree := ts.WorktreePath
		if strings.EqualFold(route.Env, "local") && (revWorktree == "" || revWorktree == e.ProjectRoot) {
			revWorktree = "current"
		}
		receipt, err := e.Orca.WorkerStart(ctx, orca.WorkerStartRequest{
			RunID:     state.OrcaRunID,
			On:        route.Env,
			Worktree:  revWorktree,
			Agent:     route.Agent,
			Model:     route.Model,
			Effort:    route.Effort,
			SpecFile:  briefPath,
			TimeoutMS: route.TimeoutSec * 1000,
			TaskTitle: fmt.Sprintf("Review %s R%d", t.ID, ts.ReviewRound),
		})
		if err != nil {
			if orca.IsInfraError(err) {
				ts.ReviewRound--
			}
			return false, err
		}
		ts.ReviewerDispatchID = receipt.DispatchID
	}

	st, err := e.Orca.WorkerShow(ctx, route.Env, ts.ReviewerDispatchID)
	if err != nil {
		return false, err
	}
	if !st.Settled {
		return true, nil
	}
	raw, readErr := e.Orca.WorkerRead(ctx, route.Env, ts.ReviewerDispatchID)
	_ = e.Orca.WorkerRelease(ctx, route.Env, ts.ReviewerDispatchID)
	ts.ReviewerDispatchID = ""

	var verdict *ReviewVerdict
	var parseErr error
	if readErr == nil {
		verdict, parseErr = ParseReviewVerdict(raw, ts.ReviewRound)
	}
	if (readErr != nil || parseErr != nil) && strings.TrimSpace(st.Summary) != "" {
		if fbVerdict, fbErr := ParseReviewVerdict(st.Summary, ts.ReviewRound); fbErr == nil {
			verdict = fbVerdict
			parseErr = nil
			readErr = nil
		} else if parseErr == nil {
			parseErr = fbErr
		}
	}
	if readErr != nil {
		if verdict == nil && parseErr == nil {
			return false, readErr
		}
	}
	if parseErr != nil {
		e.markBlocked(t, ts, "invalid review verdict: "+parseErr.Error())
		return false, nil
	}
	ts.Deferred = append(ts.Deferred, verdict.Deferred...)
	if verdict.DesignReturn {
		e.markBlocked(t, ts, "design-return: "+nonEmpty(verdict.Summary, strings.Join(verdict.AllBlockers(), "; ")))
		return false, nil
	}
	if verdict.Verdict == "block" {
		maxRounds := route.MaxRounds
		if e.Config.Review.MaxRounds > 0 {
			maxRounds = e.Config.Review.MaxRounds
		}
		if maxRounds <= 0 {
			maxRounds = config.DefaultRouteMaxRounds
		}
		if ts.ReviewRound >= maxRounds {
			e.markBlocked(t, ts, fmt.Sprintf("review-cap (%d rounds): %s", maxRounds, strings.Join(verdict.AllBlockers(), "; ")))
			return false, nil
		}
		ts.PriorFailures = append(ts.PriorFailures, brief.FailureRecord{
			Attempt: ts.Attempt,
			Kind:    "review",
			Summary: nonEmpty(verdict.Summary, "reviewer requested fixes"),
			Details: verdict.AllBlockers(),
		})
		ts.Phase = PhaseIdle
		return false, e.dispatchImplementer(ctx, prop, t, state, routing, opts.LocalOnly)
	}
	ts.Phase = PhaseRebasing
	return false, nil
}

func (e *Engine) runRebaseAndIntegrate(ctx context.Context, prop *tracker.Proposal, t *tracker.Issue, ts *TicketRunState, state *RunState, allTickets []*tracker.Issue) error {
	intHead, err := HeadSHA(ctx, e.ProjectRoot)
	if err != nil {
		return err
	}
	// If integration branch moved past BaseSHA, rebase and re-verify before merging!
	if ts.WorktreePath != "" && ts.WorktreePath != e.ProjectRoot && intHead != ts.BaseSHA {
		if err := RebaseOnto(ctx, ts.WorktreePath, state.IntegrationBranch); err != nil {
			AbortRebase(ctx, ts.WorktreePath)
			ts.PriorFailures = append(ts.PriorFailures, brief.FailureRecord{
				Attempt: ts.Attempt,
				Kind:    "integration",
				Summary: "rebase conflict onto " + state.IntegrationBranch + ": " + err.Error(),
			})
			ts.IntegrationRetries++
			e.markBlocked(t, ts, "integration-conflict: "+err.Error())
			return nil
		}
		newHead, _ := HeadSHA(ctx, ts.WorktreePath)
		ts.HeadSHA = newHead
		out, verr := e.Verify(ctx, e.ProjectRoot, ts.WorktreePath, t, intHead, true)
		if verr != nil || !out.Passed {
			reason := "post-rebase verify failed"
			if verr != nil {
				reason = verr.Error()
			} else if out.Summary != "" {
				reason = out.Summary
			}
			ts.PriorFailures = append(ts.PriorFailures, brief.FailureRecord{
				Attempt: ts.Attempt,
				Kind:    "integration",
				Summary: "post-rebase failure: " + reason,
				LogTail: out.LogTail,
			})
			ts.IntegrationRetries++
			e.markBlocked(t, ts, "integration-conflict: "+reason)
			return nil
		}
		ts.LastVerifySummary = out.Summary
		ts.LastVerifyLog = out.LogPath
	}

	if ts.BranchName != "" && ts.WorktreePath != e.ProjectRoot {
		if err := FastForwardMerge(ctx, e.ProjectRoot, ts.BranchName); err != nil {
			e.markBlocked(t, ts, "integration-conflict: fast-forward failed: "+err.Error())
			return nil
		}
		_ = RemoveWorktree(ctx, e.ProjectRoot, ts.WorktreePath)
	}

	mergedHead, _ := HeadSHA(ctx, e.ProjectRoot)
	if mergedHead != "" {
		ts.HeadSHA = mergedHead
	}

	now := time.Now().UTC().Format(time.RFC3339)
	finalStatus := tracker.StatusDone
	ts.Phase = PhaseDone
	if t.EffectiveVerifyEnv() == "local-physical" {
		finalStatus = tracker.StatusPendingVerify
		ts.Phase = PhasePendingVerify
	}
	_ = tracker.MutateTicketFrontmatter(t.FilePath, func(fm map[string]any) {
		fm["status"] = string(finalStatus)
		fm["verified_at"] = now
		if ts.HeadSHA != "" {
			fm["commit_sha"] = ts.HeadSHA
		}
		delete(fm, "blocked_reason")
	})
	t.Status = finalStatus
	t.CommitSHA = ts.HeadSHA
	t.VerifiedAt = now

	if evPath, err := WriteProposalEvidence(prop, allTickets, state); err == nil {
		_ = CommitFiles(ctx, e.ProjectRoot, fmt.Sprintf("flowforge(%s): close ticket %s", prop.Slug, t.ID), t.FilePath, evPath)
	}
	return nil
}

func (e *Engine) autoHealRepairedTickets(tickets []*tracker.Issue) {
	byID := map[string]*tracker.Issue{}
	for _, t := range tickets {
		byID[t.ID] = t
	}
	for _, t := range tickets {
		if tracker.NormalizeStatus(t.Status) != tracker.StatusNeedsRepair || len(t.RepairedBy) == 0 {
			continue
		}
		allDone := true
		for _, rid := range t.RepairedBy {
			rt, ok := byID[rid]
			if !ok || !rt.Status.IsTerminal() {
				allDone = false
				break
			}
		}
		if allDone {
			_ = tracker.MutateTicketFrontmatter(t.FilePath, func(fm map[string]any) {
				fm["status"] = string(tracker.StatusDone)
			})
			t.Status = tracker.StatusDone
		}
	}
}

func (e *Engine) markBlocked(t *tracker.Issue, ts *TicketRunState, reason string) {
	ts.Phase = PhaseBlocked
	ts.BlockReason = reason
	_ = tracker.MutateTicketFrontmatter(t.FilePath, func(fm map[string]any) {
		fm["status"] = string(tracker.StatusBlocked)
		fm["blocked_reason"] = reason
	})
	t.Status = tracker.StatusBlocked
	t.BlockedReason = reason
	fmt.Fprintf(e.Out, "BLOCKED %s: %s\n", t.ID, reason)
}

func (e *Engine) overlapsAny(candidate *tracker.Issue, active []*tracker.Issue) bool {
	if len(candidate.WriteSet) == 0 {
		return false
	}
	for _, act := range active {
		if ok, _, _ := tracker.WriteSetsOverlap(candidate.WriteSet, act.WriteSet); ok {
			return true
		}
	}
	return false
}

func (e *Engine) buildReport(prop *tracker.Proposal, tickets []*tracker.Issue, state *RunState) *RunReport {
	rep := &RunReport{
		ProposalID:        prop.ID,
		Status:            string(state.Status),
		IntegrationBranch: state.IntegrationBranch,
		PauseReason:       state.PauseReason,
	}
	for _, t := range tickets {
		switch tracker.NormalizeStatus(t.Status) {
		case tracker.StatusDone:
			rep.ClosedTickets = append(rep.ClosedTickets, t.ID)
		case tracker.StatusPendingVerify:
			rep.PendingVerify = append(rep.PendingVerify, t.ID)
		case tracker.StatusBlocked, tracker.StatusNeedsRepair:
			rep.BlockedTickets = append(rep.BlockedTickets, t.ID)
		}
		if ts := state.Tickets[t.ID]; ts != nil {
			rep.DeferredCount += len(ts.Deferred)
		}
	}
	return rep
}

func ticketsForProposal(all []*tracker.Issue, proposalID string) []*tracker.Issue {
	var out []*tracker.Issue
	for _, t := range all {
		if t.Feature == proposalID {
			out = append(out, t)
		}
	}
	return out
}

func findTicket(tickets []*tracker.Issue, id string) *tracker.Issue {
	for _, t := range tickets {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func tailLines(s string, max int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) <= max {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines[len(lines)-max:], "\n")
}

func shortID(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

func isSharedWorktreePolicy(policy string) bool {
	switch strings.ToLower(strings.TrimSpace(policy)) {
	case "current", "shared", "none":
		return true
	}
	return false
}

func (e *Engine) buildImplementStartReq(routeEnv, worktreePolicy, worktreePath, integrationBranch, slug, ticketID, title, agent, model, effort, briefPath string, timeoutSec int, runID, nameSuffix string) orca.WorkerStartRequest {
	req := orca.WorkerStartRequest{
		RunID:     runID,
		Agent:     agent,
		Model:     model,
		Effort:    effort,
		SpecFile:  briefPath,
		TimeoutMS: timeoutSec * 1000,
		TaskTitle: title,
	}
	if !strings.EqualFold(routeEnv, "local") {
		req.On = routeEnv
		req.Repo = e.Config.EnvRepo(routeEnv)
		req.Worktree = "new-top-level"
		req.BaseBranch = integrationBranch
		req.Name = fmt.Sprintf("%s-%s%s", slug, ticketID, nameSuffix)
		req.Setup = "run"
		return req
	}
	req.On = "local"
	if isSharedWorktreePolicy(worktreePolicy) || worktreePath == "" || worktreePath == e.ProjectRoot {
		req.Worktree = "current"
	} else {
		req.Worktree = worktreePath
	}
	return req
}

func nonEmpty(s, fb string) string {
	if strings.TrimSpace(s) == "" {
		return fb
	}
	return s
}
