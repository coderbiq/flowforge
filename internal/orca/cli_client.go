package orca

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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

// NewCLIClient constructs a CLIClient using the `orca` binary on PATH.
func NewCLIClient() *CLIClient {
	return &CLIClient{
		Bin:    "orca",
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

// AgentInstalled queries installed agent CLIs on env (empty or "local" for host).
func (c *CLIClient) AgentInstalled(ctx context.Context, env string) ([]InstalledAgent, error) {
	args := []string{"agent", "installed"}
	if isRemoteEnv(env) {
		args = append(args, "--environment", env)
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
	args := []string{"orchestration", "run-create", "--objective", objective, "--json"}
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

// BuildWorkerStartArgs builds the deterministic argv slice for `orca orchestration worker-start`.
// Exposed for unit testing explicit --model and --effort forwarding.
func BuildWorkerStartArgs(req WorkerStartRequest) []string {
	args := []string{"orchestration", "worker-start"}
	if req.SpecFile != "" {
		args = append(args, "--spec-file", req.SpecFile)
	}
	if req.RunID != "" {
		args = append(args, "--run", req.RunID)
	}
	if isRemoteEnv(req.On) {
		args = append(args, "--on", req.On)
	}
	if req.Repo != "" {
		args = append(args, "--repo", req.Repo)
	}
	if req.Worktree != "" {
		args = append(args, "--worktree", req.Worktree)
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
		receipt.Worktree = firstString(payload, "worktree", "worktreePath")
		receipt.Branch = firstString(payload, "branch")
		receipt.Terminal = firstString(payload, "terminal", "terminalHandle")
		if dObj, ok := payload["dispatch"].(map[string]any); ok {
			if receipt.DispatchID == "" {
				receipt.DispatchID = firstString(dObj, "id", "dispatchId")
			}
			if receipt.Worktree == "" {
				receipt.Worktree = firstString(dObj, "worktree", "worktreePath")
			}
		}
	}
	return receipt, nil
}

// CheckWait blocks until a matching orchestration message arrives or timeout expires.
func (c *CLIClient) CheckWait(ctx context.Context, req CheckWaitRequest) (*CheckDelivery, error) {
	args := []string{"orchestration", "check", "--wait"}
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

// WorkerShow inspects one supervised worker dispatch.
func (c *CLIClient) WorkerShow(ctx context.Context, env, dispatchID string) (*WorkerStatus, error) {
	args := []string{"orchestration", "worker-show", "--dispatch", dispatchID}
	if isRemoteEnv(env) {
		args = append(args, "--environment", env)
	}
	args = append(args, "--json")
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
		State       string `json:"state"`
		Status      string `json:"status"`
		Worktree    string `json:"worktree"`
		Summary     string `json:"summary"`
		Observation struct {
			AgentWait *AgentWaitInfo `json:"agentWait"`
		} `json:"observation"`
	}
	if err := json.Unmarshal(res, &payload); err == nil {
		if payload.State != "" {
			st.State = payload.State
		} else {
			st.State = payload.Status
		}
		st.Worktree = payload.Worktree
		st.Summary = payload.Summary
		st.AgentWait = payload.Observation.AgentWait
		low := strings.ToLower(st.State)
		st.Settled = low == "completed" || low == "done" || low == "settled" || low == "succeeded" || low == "stopped" || low == "failed"
		st.Failed = low == "failed" || low == "error" || low == "timed_out"
	}
	return st, nil
}

// WorkerRead returns bounded output from one supervised worker dispatch.
func (c *CLIClient) WorkerRead(ctx context.Context, env, dispatchID string) (string, error) {
	args := []string{"orchestration", "worker-read", "--dispatch", dispatchID}
	if isRemoteEnv(env) {
		args = append(args, "--environment", env)
	}
	args = append(args, "--json")
	raw, err := c.exec(ctx, args...)
	if err != nil {
		return "", err
	}
	res, err := unwrapEnvelope("orchestration worker-read", raw)
	if err != nil {
		return "", err
	}
	var payload map[string]any
	if err := json.Unmarshal(res, &payload); err == nil {
		if out := firstString(payload, "output", "text", "content"); out != "" {
			return out, nil
		}
	}
	return string(res), nil
}

// WorkerStop stops a supervised worker dispatch.
func (c *CLIClient) WorkerStop(ctx context.Context, env, dispatchID string) error {
	args := []string{"orchestration", "worker-stop", "--dispatch", dispatchID}
	if isRemoteEnv(env) {
		args = append(args, "--environment", env)
	}
	args = append(args, "--json")
	_, err := c.exec(ctx, args...)
	return err
}

// WorkerRelease releases the terminal of a settled supervised worker.
func (c *CLIClient) WorkerRelease(ctx context.Context, env, dispatchID string) error {
	args := []string{"orchestration", "worker-release", "--dispatch", dispatchID}
	if isRemoteEnv(env) {
		args = append(args, "--environment", env)
	}
	args = append(args, "--json")
	_, err := c.exec(ctx, args...)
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
