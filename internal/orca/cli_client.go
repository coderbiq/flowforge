package orca

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// RunnerFunc executes a CLI binary and returns stdout, stderr, and error.
// Injectable for unit tests.
type RunnerFunc func(ctx context.Context, bin string, args ...string) (stdout, stderr []byte, err error)

// CLIClient implements Client by invoking the `orca` binary with `--json`.
type CLIClient struct {
	Bin    string
	Runner RunnerFunc
}

// NewCLIClient constructs a CLIClient using ORCA_CLI_COMMAND when set, else `orca` on PATH.
func NewCLIClient() *CLIClient {
	bin := strings.TrimSpace(os.Getenv("ORCA_CLI_COMMAND"))
	if bin == "" {
		bin = "orca"
	}
	return &CLIClient{
		Bin:    bin,
		Runner: defaultRunner,
	}
}

func defaultRunner(ctx context.Context, bin string, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

func (c *CLIClient) exec(ctx context.Context, args ...string) ([]byte, error) {
	bin := c.Bin
	if bin == "" {
		bin = "orca"
	}
	runner := c.Runner
	if runner == nil {
		runner = defaultRunner
	}
	stdout, stderr, err := runner(ctx, bin, args...)
	if err != nil {
		combined := strings.TrimSpace(string(stderr))
		if combined == "" {
			combined = strings.TrimSpace(string(stdout))
		}
		return nil, ClassifyError(strings.Join(args[:min(len(args), 2)], " "), combined, err)
	}
	return stdout, nil
}

type envelope struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result"`
	Error  any             `json:"error,omitempty"`
}

func unwrapEnvelope(cmdName string, raw []byte) (json.RawMessage, error) {
	// Trim any trailing/leading non-JSON lines if present.
	trimmed := bytes.TrimSpace(raw)
	var env envelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return nil, ClassifyError(cmdName, string(trimmed), fmt.Errorf("decode orca JSON envelope: %w", err))
	}
	if !env.OK {
		errText := fmt.Sprintf("%v", env.Error)
		return nil, ClassifyError(cmdName, errText, fmt.Errorf("orca command returned ok=false"))
	}
	return env.Result, nil
}

func isRemoteEnv(env string) bool {
	e := strings.TrimSpace(env)
	return e != "" && !strings.EqualFold(e, "local")
}

func isNewWorktreeMode(wt string) bool {
	s := strings.ToLower(strings.TrimSpace(wt))
	return s == "new-child" || s == "new-top-level"
}

func normalizeWorktreeSelector(wt string) string {
	s := strings.TrimSpace(wt)
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)
	switch low {
	case "current", "active", "new-child", "new-top-level":
		return low
	}
	for _, prefix := range []string{
		"identity:",
		"id:",
		"folder:",
		"name:",
		"branch:",
		"issue:",
		"path:",
		"worktree:",
	} {
		if strings.HasPrefix(low, prefix) {
			return s
		}
	}
	if strings.Contains(s, "::") {
		return "id:" + s
	}
	if strings.HasPrefix(s, "/") || (len(s) >= 3 && s[1] == ':' && (s[2] == '\\' || s[2] == '/')) {
		return "path:" + s
	}
	return s
}

// AgentInstalled queries installed agent CLIs on env (empty or "local" for host).
func (c *CLIClient) AgentInstalled(ctx context.Context, env string) ([]InstalledAgent, error) {
	args := []string{"agent", "installed"}
	if isRemoteEnv(env) {
		args = append(args, "--environment", env)
	} else {
		args = append(args, "--environment", "local")
	}
	args = append(args, "--json")
	raw, err := c.exec(ctx, args...)
	if err != nil {
		return nil, err
	}
	res, err := unwrapEnvelope("agent installed", raw)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Agents []InstalledAgent `json:"agents"`
	}
	if err := json.Unmarshal(res, &payload); err != nil {
		// Also tolerate a flat slice if an older Orca returns one.
		var list []InstalledAgent
		if err2 := json.Unmarshal(res, &list); err2 != nil {
			return nil, fmt.Errorf("decode agent installed result: %w", err)
		}
		return list, nil
	}
	return payload.Agents, nil
}

// AgentModels queries available models for installed agents on env.
func (c *CLIClient) AgentModels(ctx context.Context, env string) ([]AgentModelInfo, error) {
	args := []string{"agent", "models"}
	if isRemoteEnv(env) {
		args = append(args, "--environment", env)
	} else {
		args = append(args, "--environment", "local")
	}
	args = append(args, "--json")
	raw, err := c.exec(ctx, args...)
	if err != nil {
		return nil, err
	}
	res, err := unwrapEnvelope("agent models", raw)
	if err != nil {
		return nil, err
	}
	var list []AgentModelInfo
	if err := json.Unmarshal(res, &list); err != nil {
		var wrapped struct {
			Agents []AgentModelInfo `json:"agents"`
		}
		if err2 := json.Unmarshal(res, &wrapped); err2 != nil {
			return nil, fmt.Errorf("decode agent models result: %w", err)
		}
		return wrapped.Agents, nil
	}
	return list, nil
}

// RunCreate creates and binds a lightweight Orca orchestration Run.
func (c *CLIClient) RunCreate(ctx context.Context, objective string) (string, error) {
	args := []string{"orchestration", "run-create", "--environment", "local", "--objective", objective, "--json"}
	raw, err := c.exec(ctx, args...)
	if err != nil {
		return "", err
	}
	res, err := unwrapEnvelope("orchestration run-create", raw)
	if err != nil {
		return "", err
	}
	var payload map[string]any
	if err := json.Unmarshal(res, &payload); err != nil {
		return "", fmt.Errorf("decode run-create result: %w", err)
	}
	for _, k := range []string{"runId", "id"} {
		if s, ok := payload[k].(string); ok && s != "" {
			return s, nil
		}
	}
	if runObj, ok := payload["run"].(map[string]any); ok {
		if s, ok := runObj["id"].(string); ok && s != "" {
			return s, nil
		}
	}
	return "", fmt.Errorf("run-create response missing runId: %s", string(res))
}

// RunUse binds an existing local Orca orchestration Run to the current caller.
func (c *CLIClient) RunUse(ctx context.Context, runID string) error {
	args := []string{"orchestration", "run-use", "--environment", "local", "--id", runID, "--json"}
	raw, err := c.exec(ctx, args...)
	if err != nil {
		return err
	}
	_, err = unwrapEnvelope("orchestration run-use", raw)
	return err
}

// BuildWorkerStartArgs builds the deterministic argv slice for `orca orchestration worker-start`.
// Exposed for unit testing explicit --model and --effort forwarding.
func BuildWorkerStartArgs(req WorkerStartRequest) []string {
	args := []string{"orchestration", "worker-start"}
	if isRemoteEnv(req.On) {
		args = append(args, "--on", req.On)
	} else {
		args = append(args, "--environment", "local")
	}
	if req.SpecFile != "" {
		args = append(args, "--spec-file", req.SpecFile)
	}
	if req.RunID != "" {
		args = append(args, "--run", req.RunID)
	}
	wt := normalizeWorktreeSelector(req.Worktree)
	if wt != "" {
		args = append(args, "--worktree", wt)
	}
	// Orca 1.4.320 rejects creation/setup flags for current/existing worktrees.
	if isNewWorktreeMode(wt) {
		if req.Repo != "" {
			args = append(args, "--repo", req.Repo)
		}
		if req.BaseBranch != "" {
			args = append(args, "--base-branch", req.BaseBranch)
		}
		if req.Name != "" {
			args = append(args, "--name", req.Name)
		}
		if req.Setup != "" {
			args = append(args, "--setup", req.Setup)
		}
	}
	if req.TaskTitle != "" {
		args = append(args, "--task-title", req.TaskTitle)
	}
	if req.Agent != "" {
		args = append(args, "--agent", req.Agent)
	}
	// CRITICAL: always pass explicit --model (and --effort when set and != inherit)
	// so PI/Codex workers never silently drift to an expensive default model.
	if req.Model != "" {
		args = append(args, "--model", req.Model)
		if req.Effort != "" && !strings.EqualFold(req.Effort, "inherit") {
			args = append(args, "--effort", req.Effort)
		}
	}
	if req.TimeoutMS > 0 {
		args = append(args, "--timeout-ms", strconv.Itoa(req.TimeoutMS))
	}
	args = append(args, "--json")
	return args
}

// WorkerStart launches one supervised worker via Orca.
func (c *CLIClient) WorkerStart(ctx context.Context, req WorkerStartRequest) (*WorkerStartReceipt, error) {
	args := BuildWorkerStartArgs(req)
	raw, err := c.exec(ctx, args...)
	if err != nil {
		return nil, err
	}
	res, err := unwrapEnvelope("orchestration worker-start", raw)
	if err != nil {
		return nil, err
	}
	receipt := &WorkerStartReceipt{Raw: string(res)}
	var payload map[string]any
	if err := json.Unmarshal(res, &payload); err == nil {
		receipt.DispatchID = firstString(payload, "dispatchId", "dispatch_id", "id")
		receipt.RunID = firstString(payload, "runId", "run_id")
		receipt.Worktree = firstString(payload, "workspace", "worktree", "worktreeId", "worktreePath")
		receipt.WorktreePath = firstString(payload, "worktreePath", "path")
		receipt.Branch = firstString(payload, "branch")
		receipt.Terminal = firstString(payload, "terminal", "terminalHandle", "agentTerminalHandle")
		if dObj, ok := payload["dispatch"].(map[string]any); ok {
			if receipt.DispatchID == "" {
				receipt.DispatchID = firstString(dObj, "id", "dispatchId")
			}
			if receipt.RunID == "" {
				receipt.RunID = firstString(dObj, "runId")
			}
			if receipt.Worktree == "" {
				receipt.Worktree = firstString(dObj, "worktree", "worktreePath")
			}
			if receipt.WorktreePath == "" {
				receipt.WorktreePath = firstString(dObj, "worktreePath")
			}
		}
		if wObj, ok := payload["worker"].(map[string]any); ok {
			if receipt.DispatchID == "" {
				receipt.DispatchID = firstString(wObj, "dispatchId")
			}
			if receipt.Worktree == "" {
				receipt.Worktree = firstString(wObj, "worktreeId")
			}
			if receipt.Worktree == "" {
				if so, ok := wObj["startOptions"].(map[string]any); ok {
					receipt.Worktree = firstString(so, "resolvedWorktreeId")
				}
			}
			if receipt.WorktreePath == "" {
				receipt.WorktreePath = firstString(wObj, "worktreePath", "path")
			}
			if receipt.Branch == "" {
				receipt.Branch = firstString(wObj, "branch")
			}
			if receipt.Terminal == "" {
				receipt.Terminal = firstString(wObj, "agentTerminalHandle")
			}
		}
		if receipt.Worktree == "" || receipt.WorktreePath == "" {
			if pObj, ok := payload["projection"].(map[string]any); ok {
				if wsObj, ok := pObj["workspace"].(map[string]any); ok {
					if receipt.Worktree == "" {
						receipt.Worktree = firstString(wsObj, "id")
					}
					if receipt.WorktreePath == "" {
						receipt.WorktreePath = firstString(wsObj, "path")
					}
				}
			}
		}
	}
	return receipt, nil
}

// CheckWait blocks until a matching orchestration message arrives or timeout expires.
func (c *CLIClient) CheckWait(ctx context.Context, req CheckWaitRequest) (*CheckDelivery, error) {
	args := []string{"orchestration", "check", "--wait", "--environment", "local"}
	if req.RunID != "" {
		args = append(args, "--run", req.RunID)
	}
	if len(req.Types) > 0 {
		args = append(args, "--types", strings.Join(req.Types, ","))
	}
	if req.TimeoutMS > 0 {
		args = append(args, "--timeout-ms", strconv.Itoa(req.TimeoutMS))
	}
	args = append(args, "--json")
	raw, err := c.exec(ctx, args...)
	if err != nil {
		return nil, err
	}
	res, err := unwrapEnvelope("orchestration check", raw)
	if err != nil {
		return nil, err
	}
	delivery := &CheckDelivery{}
	var payload struct {
		DeliveryID string         `json:"deliveryId"`
		Messages   []InboxMessage `json:"messages"`
		TimedOut   bool           `json:"timedOut"`
	}
	if err := json.Unmarshal(res, &payload); err == nil {
		delivery.DeliveryID = payload.DeliveryID
		delivery.Messages = payload.Messages
		delivery.TimedOut = payload.TimedOut
	}
	return delivery, nil
}

// WorkerShow inspects one supervised worker dispatch at the local Run home.
func (c *CLIClient) WorkerShow(ctx context.Context, _ string, dispatchID string) (*WorkerStatus, error) {
	args := []string{"orchestration", "worker-show", "--environment", "local", "--dispatch", dispatchID, "--json"}
	raw, err := c.exec(ctx, args...)
	if err != nil {
		return nil, err
	}
	res, err := unwrapEnvelope("orchestration worker-show", raw)
	if err != nil {
		return nil, err
	}
	st := &WorkerStatus{DispatchID: dispatchID}
	var payload struct {
		State          string          `json:"state"`
		Status         string          `json:"status"`
		Stage          string          `json:"stage"`
		Workspace      string          `json:"workspace"`
		Worktree       string          `json:"worktree"`
		LastReport     string          `json:"lastReport"`
		Summary        string          `json:"summary"`
		WaitingOnHuman json.RawMessage `json:"waitingOnHuman"`
		Worker         struct {
			State      string `json:"state"`
			Stage      string `json:"stage"`
			WorktreeID string `json:"worktreeId"`
		} `json:"worker"`
		Projection struct {
			Stage struct {
				Worker string `json:"worker"`
			} `json:"stage"`
			Workspace struct {
				ID string `json:"id"`
			} `json:"workspace"`
		} `json:"projection"`
		Observation struct {
			AgentWait *AgentWaitInfo `json:"agentWait"`
		} `json:"observation"`
	}
	if err := json.Unmarshal(res, &payload); err == nil {
		st.State = firstNonEmpty(payload.State, payload.Status, payload.Worker.State, payload.Projection.Stage.Worker)
		stage := firstNonEmpty(payload.Stage, payload.Worker.Stage)
		st.Worktree = firstNonEmpty(payload.Workspace, payload.Worktree, payload.Worker.WorktreeID, payload.Projection.Workspace.ID)
		st.Summary = firstNonEmpty(payload.LastReport, payload.Summary)
		st.AgentWait = payload.Observation.AgentWait
		if st.AgentWait == nil {
			st.AgentWait = parseWaitingOnHuman(payload.WaitingOnHuman)
		}
		low := strings.ToLower(st.State)
		st.Settled = strings.EqualFold(stage, "settled") || isSettledWorkerState(low)
		st.Failed = isFailedWorkerState(low)
	}
	return st, nil
}

func isSettledWorkerState(low string) bool {
	switch low {
	case "completed", "done", "settled", "succeeded", "stopped", "failed", "error", "timed_out", "abandoned", "canceled", "cancelled", "lost":
		return true
	}
	return false
}

func isFailedWorkerState(low string) bool {
	switch low {
	case "failed", "error", "timed_out", "stopped", "abandoned", "canceled", "cancelled", "lost":
		return true
	}
	return false
}

func parseWaitingOnHuman(raw json.RawMessage) *AgentWaitInfo {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		if b {
			return &AgentWaitInfo{Kind: "human-input", Prompt: "worker waiting on human input"}
		}
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		s = strings.TrimSpace(s)
		if s == "" {
			return nil
		}
		switch strings.ToLower(s) {
		case "false", "no", "none", "unknown":
			return nil
		default:
			return &AgentWaitInfo{Kind: "human-input", Prompt: s}
		}
	}
	var info AgentWaitInfo
	if err := json.Unmarshal(raw, &info); err == nil {
		if info.Kind == "" && info.Prompt == "" && info.Evidence == "" {
			info.Kind = "human-input"
		}
		return &info
	}
	return nil
}

// WorkerRead returns bounded output from one supervised worker dispatch.
func (c *CLIClient) WorkerRead(ctx context.Context, env, dispatchID string) (string, error) {
	raw, err := c.exec(ctx, "orchestration", "worker-read", "--environment", "local", "--dispatch", dispatchID, "--source", "auto", "--json")
	if err != nil && isRemoteEnv(env) {
		raw, err = c.exec(ctx, "orchestration", "worker-read", "--environment", env, "--dispatch", dispatchID, "--source", "auto", "--json")
	}
	if err != nil {
		return "", err
	}
	res, err := unwrapEnvelope("orchestration worker-read", raw)
	if err != nil {
		return "", err
	}
	return extractWorkerReadText(res), nil
}

func extractWorkerReadText(res json.RawMessage) string {
	var payload struct {
		Output     string   `json:"output"`
		Text       string   `json:"text"`
		Content    string   `json:"content"`
		Tail       []string `json:"tail"`
		Transcript struct {
			Messages []struct {
				Role   string `json:"role"`
				Blocks []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"blocks"`
			} `json:"messages"`
		} `json:"transcript"`
		Terminal struct {
			Tail []string `json:"tail"`
		} `json:"terminal"`
	}
	if err := json.Unmarshal(res, &payload); err == nil {
		if out := firstNonEmpty(payload.Output, payload.Text, payload.Content); out != "" {
			return out
		}
		var assistantTexts []string
		var anyTexts []string
		for _, msg := range payload.Transcript.Messages {
			for _, blk := range msg.Blocks {
				if blk.Type == "text" && strings.TrimSpace(blk.Text) != "" {
					anyTexts = append(anyTexts, blk.Text)
					if strings.EqualFold(msg.Role, "assistant") {
						assistantTexts = append(assistantTexts, blk.Text)
					}
				}
			}
		}
		if len(assistantTexts) > 0 {
			return strings.Join(assistantTexts, "\n\n")
		}
		if len(anyTexts) > 0 {
			return strings.Join(anyTexts, "\n\n")
		}
		if len(payload.Terminal.Tail) > 0 {
			return strings.Join(payload.Terminal.Tail, "\n")
		}
		if len(payload.Tail) > 0 {
			return strings.Join(payload.Tail, "\n")
		}
	}
	return string(res)
}

// WorkerStop stops a supervised worker dispatch via the local Run home.
func (c *CLIClient) WorkerStop(ctx context.Context, _ string, dispatchID string) error {
	args := []string{"orchestration", "worker-stop", "--environment", "local", "--dispatch", dispatchID, "--json"}
	_, err := c.exec(ctx, args...)
	return err
}

// WorkerRelease releases the terminal of a settled supervised worker via the local Run home.
func (c *CLIClient) WorkerRelease(ctx context.Context, _ string, dispatchID string) error {
	args := []string{"orchestration", "worker-release", "--environment", "local", "--dispatch", dispatchID, "--json"}
	_, err := c.exec(ctx, args...)
	return err
}

// BuildWorktreeShowArgs builds argv for `orca worktree show`.
func BuildWorktreeShowArgs(env, selector string) []string {
	args := []string{"worktree", "show"}
	if isRemoteEnv(env) {
		args = append(args, "--environment", env)
	} else {
		args = append(args, "--environment", "local")
	}
	args = append(args, "--worktree", normalizeWorktreeSelector(selector), "--json")
	return args
}

// WorktreeShow inspects one Orca-managed worktree and returns normalized metadata.
func (c *CLIClient) WorktreeShow(ctx context.Context, env, selector string) (*WorktreeInfo, error) {
	if strings.TrimSpace(selector) == "" {
		return nil, fmt.Errorf("worktree show: selector is required")
	}
	args := BuildWorktreeShowArgs(env, selector)
	raw, err := c.exec(ctx, args...)
	if err != nil {
		return nil, err
	}
	res, err := unwrapEnvelope("worktree show", raw)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Worktree *struct {
			ID          string `json:"id"`
			RepoID      string `json:"repoId"`
			Path        string `json:"path"`
			Branch      string `json:"branch"`
			Head        string `json:"head"`
			DisplayName string `json:"displayName"`
			Git         struct {
				Path   string `json:"path"`
				Branch string `json:"branch"`
				Head   string `json:"head"`
			} `json:"git"`
		} `json:"worktree"`
		ID          string `json:"id"`
		RepoID      string `json:"repoId"`
		Path        string `json:"path"`
		Branch      string `json:"branch"`
		Head        string `json:"head"`
		DisplayName string `json:"displayName"`
		Git         struct {
			Path   string `json:"path"`
			Branch string `json:"branch"`
			Head   string `json:"head"`
		} `json:"git"`
	}
	if err := json.Unmarshal(res, &payload); err != nil {
		return nil, fmt.Errorf("decode worktree show result: %w", err)
	}
	info := &WorktreeInfo{}
	if payload.Worktree != nil {
		info.ID = payload.Worktree.ID
		info.RepoID = payload.Worktree.RepoID
		info.Path = firstNonEmpty(payload.Worktree.Path, payload.Worktree.Git.Path)
		info.Branch = strings.TrimPrefix(firstNonEmpty(payload.Worktree.Branch, payload.Worktree.Git.Branch), "refs/heads/")
		info.Head = firstNonEmpty(payload.Worktree.Head, payload.Worktree.Git.Head)
		info.DisplayName = payload.Worktree.DisplayName
	} else {
		info.ID = payload.ID
		info.RepoID = payload.RepoID
		info.Path = firstNonEmpty(payload.Path, payload.Git.Path)
		info.Branch = strings.TrimPrefix(firstNonEmpty(payload.Branch, payload.Git.Branch), "refs/heads/")
		info.Head = firstNonEmpty(payload.Head, payload.Git.Head)
		info.DisplayName = payload.DisplayName
	}
	return info, nil
}

// BuildWorktreeRemoveArgs builds argv for `orca worktree rm`.
func BuildWorktreeRemoveArgs(env, selector string, force, deleteBranch bool) []string {
	args := []string{"worktree", "rm"}
	if isRemoteEnv(env) {
		args = append(args, "--environment", env)
	} else {
		args = append(args, "--environment", "local")
	}
	args = append(args, "--worktree", normalizeWorktreeSelector(selector))
	if force {
		args = append(args, "--force")
	}
	if deleteBranch {
		args = append(args, "--delete-branch")
	}
	args = append(args, "--json")
	return args
}

// WorktreeRemove removes an explicit Orca-managed worktree (never "current"/"active").
func (c *CLIClient) WorktreeRemove(ctx context.Context, env, selector string, force, deleteBranch bool) error {
	trimmed := strings.TrimSpace(selector)
	low := strings.ToLower(trimmed)
	if trimmed == "" || low == "current" || low == "active" {
		return fmt.Errorf("worktree rm: refusing implicit selector %q; pass an explicit child worktree selector", selector)
	}
	args := BuildWorktreeRemoveArgs(env, trimmed, force, deleteBranch)
	raw, err := c.exec(ctx, args...)
	if err != nil {
		return err
	}
	_, err = unwrapEnvelope("worktree rm", raw)
	return err
}

// WorktreeCreateArgs builds argv for `orca worktree create` full handoff.
func WorktreeCreateArgs(env, repo, name, branch, agent, model, effort, prompt string) []string {
	args := []string{"worktree", "create"}
	if isRemoteEnv(env) {
		args = append(args, "--environment", env)
	}
	if repo != "" {
		args = append(args, "--repo", repo)
	}
	args = append(args, "--name", name)
	if branch != "" {
		args = append(args, "--branch", branch)
	}
	args = append(args, "--no-parent", "--setup", "run")
	if agent != "" {
		args = append(args, "--agent", agent)
	}
	if model != "" {
		args = append(args, "--model", model)
		if effort != "" && !strings.EqualFold(effort, "inherit") {
			args = append(args, "--effort", effort)
		}
	}
	if prompt != "" {
		args = append(args, "--prompt", prompt)
	}
	args = append(args, "--json")
	return args
}

// AgentLaunchArgs builds argv for `orca agent launch` in an existing worktree.
func AgentLaunchArgs(env, worktree, agent, model, effort, prompt string) []string {
	args := []string{"agent", "launch"}
	if isRemoteEnv(env) {
		args = append(args, "--environment", env)
	}
	if worktree != "" {
		args = append(args, "--worktree", worktree)
	}
	if agent != "" {
		args = append(args, "--agent", agent)
	}
	if model != "" {
		args = append(args, "--model", model)
		if effort != "" && !strings.EqualFold(effort, "inherit") {
			args = append(args, "--effort", effort)
		}
	}
	if prompt != "" {
		args = append(args, "--prompt", prompt)
	}
	args = append(args, "--json")
	return args
}

// LaunchRaw executes a prebuilt Orca CLI command and unwraps the JSON envelope.
func (c *CLIClient) LaunchRaw(ctx context.Context, args []string) (string, error) {
	raw, err := c.exec(ctx, args...)
	if err != nil {
		return "", err
	}
	res, err := unwrapEnvelope(strings.Join(args[:min(len(args), 2)], " "), raw)
	if err != nil {
		return "", err
	}
	return string(res), nil
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
