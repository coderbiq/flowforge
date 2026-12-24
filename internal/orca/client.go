package orca

import "context"

// Client defines the narrow Orca CLI surface used by routing, handoff, and
// the zero-token deterministic orchestrator.
type Client interface {
	AgentInstalled(ctx context.Context, env string) ([]InstalledAgent, error)
	AgentModels(ctx context.Context, env string) ([]AgentModelInfo, error)
	RunCreate(ctx context.Context, title string) (string, error)
	RunUse(ctx context.Context, runID string) error
	WorkerStart(ctx context.Context, req WorkerStartRequest) (*WorkerStartReceipt, error)
	CheckWait(ctx context.Context, req CheckWaitRequest) (*CheckDelivery, error)
	WorkerShow(ctx context.Context, env, dispatchID string) (*WorkerStatus, error)
	WorkerRead(ctx context.Context, env, dispatchID string) (string, error)
	WorkerStop(ctx context.Context, env, dispatchID string) error
	WorkerRelease(ctx context.Context, env, dispatchID string) error
	WorktreeShow(ctx context.Context, env, selector string) (*WorktreeInfo, error)
	WorktreeRemove(ctx context.Context, env, selector string, force, deleteBranch bool) error
}
