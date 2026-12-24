package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"flowforge/internal/config"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func tempDirResolved(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if r, err := filepath.EvalSymlinks(d); err == nil {
		return r
	}
	return d
}

func setupMultiGitWorkspace(t *testing.T) (root, svcSrc, svcWT, b2bWT string) {
	t.Helper()
	root = tempDirResolved(t)
	runGit(t, root, "init", "-b", "main")
	_ = os.WriteFile(filepath.Join(root, ".gitignore"), []byte("/src/*\n!/src/.gitkeep\n/worktrees/\n/local/*\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(root, "src"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "src", ".gitkeep"), nil, 0o644)
	_ = os.MkdirAll(filepath.Join(root, "local", "flowforge"), 0o755)
	runGit(t, root, "add", "-A")
	runGit(t, root, "commit", "-m", "shell init")

	// Subrepo 1: svc + linked feature worktree
	svcSrc = filepath.Join(root, "src", "svc")
	_ = os.MkdirAll(filepath.Join(svcSrc, "pkg"), 0o755)
	runGit(t, svcSrc, "init", "-b", "main")
	_ = os.WriteFile(filepath.Join(svcSrc, "pkg", "main.go"), []byte("package pkg\n"), 0o644)
	runGit(t, svcSrc, "add", "-A")
	runGit(t, svcSrc, "commit", "-m", "svc init")
	svcWT = filepath.Join(root, "worktrees", "svc", "feat-a")
	_ = os.MkdirAll(filepath.Dir(svcWT), 0o755)
	runGit(t, svcSrc, "worktree", "add", "-b", "feat/a", svcWT, "main")

	// Subrepo 2: b2b + linked feature worktree
	b2bSrc := filepath.Join(root, "src", "b2b")
	_ = os.MkdirAll(filepath.Join(b2bSrc, "web"), 0o755)
	runGit(t, b2bSrc, "init", "-b", "main")
	_ = os.WriteFile(filepath.Join(b2bSrc, "web", "app.ts"), []byte("export {}\n"), 0o644)
	runGit(t, b2bSrc, "add", "-A")
	runGit(t, b2bSrc, "commit", "-m", "b2b init")
	b2bWT = filepath.Join(root, "worktrees", "b2b", "feat-a")
	_ = os.MkdirAll(filepath.Dir(b2bWT), 0o755)
	runGit(t, b2bSrc, "worktree", "add", "-b", "feat/a", b2bWT, "main")

	return root, svcSrc, svcWT, b2bWT
}

func TestSingleGitAndStandardMonorepo(t *testing.T) {
	root := tempDirResolved(t)
	runGit(t, root, "init", "-b", "main")
	_ = os.MkdirAll(filepath.Join(root, "packages", "a"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "packages", "b"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "packages", "a", "index.ts"), []byte(""), 0o644)
	runGit(t, root, "add", "-A")
	runGit(t, root, "commit", "-m", "init")

	target, err := ResolveTicketTarget(root, nil, []string{"packages/a/**", "packages/b/new/file.ts"}, nil)
	if err != nil {
		t.Fatalf("ResolveTicketTarget failed: %v", err)
	}
	if !target.InGitRepo || target.Key != "." || target.RepoRoot != root || target.RelPrefix != "" || target.Branch != "main" {
		t.Fatalf("unexpected target: %+v", target)
	}
	topo := DetectTopology(root, nil, "", []GitTarget{target})
	if topo != TopologySingleGit {
		t.Fatalf("topology = %q, want single-git", topo)
	}
	dec, err := ResolveWorktreePolicy("", "", "", topo, target, "", "")
	if err != nil || dec.Mode != "isolated" {
		t.Fatalf("expected isolated auto decision, got %+v err=%v", dec, err)
	}
}

func TestMultiGitMetaRepoResolutionAndGuards(t *testing.T) {
	root, _, svcWT, _ := setupMultiGitWorkspace(t)
	cfg := &config.Config{
		Projects: []config.ProjectConfig{
			{ID: "svc", SrcDirs: []string{"src/svc"}},
			{ID: "missing", SrcDirs: []string{"src/missing"}},
		},
	}

	// Non-existent nested directory inside EXISTING subrepo worktree resolves to that subrepo.
	target, err := ResolveTicketTarget(root, cfg, []string{
		"worktrees/svc/feat-a/new/deep/dir/Foo.go",
		"worktrees/svc/feat-a/pkg/main.go",
	}, nil)
	if err != nil {
		t.Fatalf("ResolveTicketTarget nested new dir failed: %v", err)
	}
	if target.Key != "worktrees/svc/feat-a" || target.RepoRoot != svcWT || target.RelPrefix != "worktrees/svc/feat-a/" || target.Branch != "feat/a" {
		t.Fatalf("unexpected subrepo target: %+v", target)
	}

	// Topology auto-detected as multi-git.
	topo := DetectTopology(root, cfg, "", []GitTarget{target})
	if topo != TopologyMultiGit {
		t.Fatalf("topology = %q, want multi-git", topo)
	}

	// Missing gitignored worktree fails fast.
	if _, err := ResolveTicketTarget(root, cfg, []string{"worktrees/svc/nonexistent/a.go"}, nil); err == nil || !strings.Contains(err.Error(), "missing git checkout") {
		t.Fatalf("expected missing git checkout error, got %v", err)
	}

	// Missing configured project srcDir fails fast.
	if _, err := ResolveTicketTarget(root, cfg, []string{"src/missing/a.go"}, nil); err == nil || !strings.Contains(err.Error(), "missing git checkout") {
		t.Fatalf("expected missing configured srcDir error, got %v", err)
	}

	// Ticket spanning two subrepos fails fast.
	if _, err := ResolveTicketTarget(root, cfg, []string{
		"worktrees/svc/feat-a/pkg/main.go",
		"worktrees/b2b/feat-a/web/app.ts",
	}, nil); err == nil || !strings.Contains(err.Error(), "multiple git repositories") {
		t.Fatalf("expected cross-repo error, got %v", err)
	}

	// Ticket spanning outer shell repo + subrepo fails fast.
	if _, err := ResolveTicketTarget(root, cfg, []string{
		"README.md",
		"worktrees/svc/feat-a/pkg/main.go",
	}, nil); err == nil || !strings.Contains(err.Error(), "multiple git repositories") {
		t.Fatalf("expected outer+subrepo cross-repo error, got %v", err)
	}

	// Docs commit repo skips gitignored local/flowforge.
	evPath := filepath.Join(root, "local", "flowforge", "EVIDENCE.md")
	_ = os.WriteFile(evPath, []byte("# ev\n"), 0o644)
	if repo, paths := ResolveDocsCommitRepo(root, evPath); repo != "" || len(paths) != 0 {
		t.Fatalf("expected gitignored docs skipped, got repo=%q paths=%v", repo, paths)
	}

	// Worktree policy auto-selects current + folder:<id>, rejects isolated on nested target.
	dec, err := ResolveWorktreePolicy("", "", "", topo, target, "folder:abc-123", "")
	if err != nil || dec.Mode != "current" || dec.Selector != "folder:abc-123" {
		t.Fatalf("unexpected folder decision: %+v err=%v", dec, err)
	}
	if _, err := ResolveWorktreePolicy("isolated", "", "", topo, target, "", ""); err == nil || !strings.Contains(err.Error(), "nested git repository") {
		t.Fatalf("expected isolated rejection on nested target, got %v", err)
	}
	// Precedence: CLI > routing > default_worktree
	dec2, err := ResolveWorktreePolicy("folder:cli", "folder:rt", "folder:def", topo, target, "folder:env", "")
	if err != nil || dec2.Selector != "folder:cli" || dec2.Source != "cli" {
		t.Fatalf("expected CLI override precedence, got %+v err=%v", dec2, err)
	}
	dec3, err := ResolveWorktreePolicy("", "folder:rt", "folder:def", topo, target, "folder:env", "")
	if err != nil || dec3.Selector != "folder:rt" || dec3.Source != "routing" {
		t.Fatalf("expected routing override precedence, got %+v err=%v", dec3, err)
	}
	dec4, err := ResolveWorktreePolicy("", "", "folder:def", topo, target, "folder:env", "")
	if err != nil || dec4.Selector != "folder:def" || dec4.Source != "orca.default_worktree" {
		t.Fatalf("expected default_worktree precedence, got %+v err=%v", dec4, err)
	}
}

func TestPureFolderWorkspace(t *testing.T) {
	root := tempDirResolved(t)
	sub := filepath.Join(root, "api")
	_ = os.MkdirAll(sub, 0o755)
	runGit(t, sub, "init", "-b", "main")
	_ = os.WriteFile(filepath.Join(sub, "main.go"), []byte("package main\n"), 0o644)
	runGit(t, sub, "add", "-A")
	runGit(t, sub, "commit", "-m", "init")

	target, err := ResolveTicketTarget(root, nil, []string{"api/main.go"}, nil)
	if err != nil {
		t.Fatalf("ResolveTicketTarget failed: %v", err)
	}
	if !target.InGitRepo || target.Key != "api" || target.RepoRoot != sub {
		t.Fatalf("unexpected folder subrepo target: %+v", target)
	}
	topo := DetectTopology(root, nil, "", []GitTarget{target})
	if topo != TopologyFolder {
		t.Fatalf("topology = %q, want folder", topo)
	}
	dec, err := ResolveWorktreePolicy("", "", "", topo, target, "folder:fld-1", "")
	if err != nil || dec.Mode != "current" || dec.Selector != "folder:fld-1" {
		t.Fatalf("unexpected folder policy: %+v err=%v", dec, err)
	}
	if _, err := ResolveWorktreePolicy("isolated", "", "", topo, target, "", ""); err == nil {
		t.Fatalf("expected isolated rejected in folder workspace")
	}
}

func TestResolveDocsCommitRepoTracksNormalDocs(t *testing.T) {
	root := tempDirResolved(t)
	runGit(t, root, "init", "-b", "main")
	ev := filepath.Join(root, "ff-wiki", "proposals", "demo", "EVIDENCE.md")
	_ = os.MkdirAll(filepath.Dir(ev), 0o755)
	_ = os.WriteFile(ev, []byte("# ev\n"), 0o644)

	repo, paths := ResolveDocsCommitRepo(root, ev)
	if repo != root || len(paths) != 1 || paths[0] != ev {
		t.Fatalf("unexpected tracked docs result: repo=%q paths=%v", repo, paths)
	}
}

func TestNewChildPolicyWorkspaceMatchingAndIsolatedBackend(t *testing.T) {
	root := tempDirResolved(t)
	runGit(t, root, "init", "-b", "main")
	target := GitTarget{InGitRepo: true, Key: ".", RepoRoot: root, Branch: "main"}

	// Explicit new-child selects isolated + orca backend on single-git.
	dec, err := ResolveWorktreePolicy("new-child", "", "", TopologySingleGit, target, "", "")
	if err != nil || dec.Mode != "isolated" || dec.IsolatedBackend != "orca" || dec.Selector != "" {
		t.Fatalf("unexpected new-child decision: %+v err=%v", dec, err)
	}
	// Explicit new-child rejected on nested multi-git target and folder workspace.
	nested := GitTarget{InGitRepo: true, Key: "worktrees/svc/feat", RepoRoot: filepath.Join(root, "worktrees", "svc", "feat")}
	if _, err := ResolveWorktreePolicy("new-child", "", "", TopologyMultiGit, nested, "", ""); err == nil {
		t.Fatalf("expected new-child rejected on nested target")
	}
	if _, err := ResolveWorktreePolicy("new-child", "", "", TopologyFolder, GitTarget{InGitRepo: false, Key: "."}, "", ""); err == nil {
		t.Fatalf("expected new-child rejected on folder workspace")
	}

	// OrcaWorkspaceMatchesRoot
	if !OrcaWorkspaceMatchesRoot("repo-1::"+root, root) {
		t.Fatalf("expected bare repo-id::root to match")
	}
	if !OrcaWorkspaceMatchesRoot("id:repo-1::"+root, root) {
		t.Fatalf("expected id:repo-id::root to match")
	}
	if !OrcaWorkspaceMatchesRoot("path:"+root, root) {
		t.Fatalf("expected path:root to match")
	}
	if OrcaWorkspaceMatchesRoot("folder:abc", root) {
		t.Fatalf("folder workspace must NOT match single-git root")
	}
	if OrcaWorkspaceMatchesRoot("repo-1::/some/other/repo", root) {
		t.Fatalf("different repo path must NOT match")
	}
	if OrcaWorkspaceMatchesRoot("", root) {
		t.Fatalf("empty workspace id must NOT match")
	}

	// ResolveIsolatedBackend
	autoDec := WorktreeDecision{Mode: "isolated", Source: "auto:single-git"}
	if got := ResolveIsolatedBackend("", autoDec, "repo-1::"+root, root); got != "orca" {
		t.Fatalf("auto matching workspace = %q, want orca", got)
	}
	if got := ResolveIsolatedBackend("", autoDec, "repo-1::/other", root); got != "git" {
		t.Fatalf("auto non-matching workspace = %q, want git", got)
	}
	if got := ResolveIsolatedBackend("git", autoDec, "repo-1::"+root, root); got != "git" {
		t.Fatalf("forced git = %q, want git", got)
	}
	if got := ResolveIsolatedBackend("orca", autoDec, "", root); got != "orca" {
		t.Fatalf("forced orca = %q, want orca", got)
	}
	if got := ResolveIsolatedBackend("git", dec, "", root); got != "orca" {
		t.Fatalf("explicit --worktree new-child must override configured git backend, got %q", got)
	}
}
