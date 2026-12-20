package tracker_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"flowforge/internal/tracker"
)

func TestV6ProposalImmutableLayoutAndIndex(t *testing.T) {
	root := t.TempDir()
	pDir := filepath.Join(root, "2026", "12", "cart-mobile")
	if err := os.MkdirAll(filepath.Join(pDir, "tickets"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := &tracker.Proposal{
		ID:        "2026/12/cart-mobile",
		Slug:      "cart-mobile",
		Title:     "Cart Mobile Capture",
		Status:    tracker.ProposalActive,
		Phase:     tracker.PhaseImplementing,
		Module:    "shopping-cart",
		Owner:     "alice",
		Runtime:   tracker.RuntimeExternal,
		CreatedAt: "2026-12-14",
		UpdatedAt: "2026-12-16",
		DirPath:   pDir,
		RelPath:   "2026/12/cart-mobile",
	}
	if err := tracker.SaveProposalMetadata(p); err != nil {
		t.Fatal(err)
	}

	// Write design.md rev 2 to trigger upstream-changed on ticket rev 1.
	if err := os.WriteFile(filepath.Join(pDir, "design.md"), []byte("---\nrevision: 2\n---\n# Design\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t1 := `---
id: "01"
title: "Capture API"
status: open
capability: backend
verify_env: auto
standards_checked: true
design_rev: 1
write_set:
  - "pkg/api/**"
verify_cmd:
  - "go test ./pkg/api"
---
## Goal
Add API.
`
	t2 := `---
id: "02"
title: "Device Verification"
status: open
capability: frontend
verify_env: local-physical
standards_checked: true
design_rev: 2
blocked_by: ["01"]
write_set:
  - "web/cart/**"
verify_cmd:
  - "pnpm test"
---
## Goal
Verify UI.
`
	if err := os.WriteFile(filepath.Join(pDir, "tickets", "01-api.md"), []byte(t1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "tickets", "02-ui.md"), []byte(t2), 0o644); err != nil {
		t.Fatal(err)
	}

	cat, err := tracker.DiscoverArtifactsWithConfig(root, tracker.Options{
		ValidCapabilities:     map[string]bool{"backend": true, "frontend": true},
		RequireStandardsCheck: true,
	})
	if err != nil {
		t.Fatalf("DiscoverArtifactsWithConfig failed: %v", err)
	}
	if len(cat.Proposals) != 1 || cat.Proposals[0].DesignRevision != 2 {
		t.Fatalf("expected 1 proposal with DesignRevision=2, got %+v", cat.Proposals)
	}
	if len(cat.Tickets) != 2 {
		t.Fatalf("expected 2 tickets, got %d", len(cat.Tickets))
	}

	var sawUpstream bool
	for _, d := range cat.Diagnostics {
		if d.Code == tracker.DiagnosticUpstreamChanged {
			sawUpstream = true
		}
	}
	if !sawUpstream {
		t.Fatalf("expected upstream-changed diagnostic, got %+v", cat.Diagnostics)
	}

	g := tracker.BuildGraph(cat.Tickets)
	fr := g.ComputeFrontier()
	if len(fr.UpstreamChanged) != 1 || fr.UpstreamChanged[0].ID != "01" {
		t.Fatalf("expected ticket 01 in UpstreamChanged, got %+v", fr.UpstreamChanged)
	}
	if len(fr.Blocked) != 1 || fr.Blocked[0].Issue.ID != "02" {
		t.Fatalf("expected ticket 02 in Blocked, got %+v", fr.Blocked)
	}

	idx := tracker.RenderProposalsIndex(cat.Proposals, map[string][]*tracker.Issue{p.ID: cat.Tickets})
	for _, want := range []string{"2026/12/cart-mobile", "shopping-cart", "alice", "0/2"} {
		if !strings.Contains(idx, want) {
			t.Fatalf("INDEX.md missing %q:\n%s", want, idx)
		}
	}
}

func TestWriteSetOverlapAndRepairChecks(t *testing.T) {
	if ok, _, _ := tracker.WriteSetsOverlap([]string{"internal/a/**"}, []string{"internal/b/**"}); ok {
		t.Fatal("disjoint directories must not overlap")
	}
	if ok, _, _ := tracker.WriteSetsOverlap([]string{"internal/a/**"}, []string{"internal/a/foo.go"}); !ok {
		t.Fatal("dir glob and child file must overlap")
	}
	if ok, _, _ := tracker.WriteSetsOverlap([]string{"internal/a/*.go"}, []string{"internal/a/foo.go"}); !ok {
		t.Fatal("glob and matching file must overlap")
	}

	root := t.TempDir()
	pDir := filepath.Join(root, "2026", "12", "demo")
	if err := os.MkdirAll(filepath.Join(pDir, "tickets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "README.md"), []byte("---\nid: 2026/12/demo\nstatus: active\nruntime: internal\n---\n# Demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "tickets", "01-a.md"), []byte("---\nid: \"01\"\ntitle: A\nstatus: needs_repair\nwrite_set: [pkg/a/**]\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cat, err := tracker.DiscoverArtifacts(root)
	if err != nil {
		t.Fatal(err)
	}
	var sawDangling bool
	for _, d := range cat.Diagnostics {
		if d.Code == tracker.DiagnosticDanglingRepairReference {
			sawDangling = true
		}
	}
	if !sawDangling {
		t.Fatalf("expected dangling-repair-reference for needs_repair without repair ticket, got %+v", cat.Diagnostics)
	}
}

func TestMutateTicketFrontmatterPreservesBody(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "01-demo.md")
	orig := `---
id: "01"
title: Demo
status: open
---

# 01: Demo

**Status:** open

## Goal
Keep this body exact.
`
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := tracker.MutateTicketFrontmatter(path, func(fm map[string]any) {
		fm["status"] = "done"
		fm["commit_sha"] = "abc1234"
	}); err != nil {
		t.Fatal(err)
	}
	issue, err := tracker.ParseIssueFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if issue.Status != tracker.StatusDone || issue.CommitSHA != "abc1234" {
		t.Fatalf("unexpected mutated issue: %+v", issue)
	}
	if !strings.Contains(issue.Body, "Keep this body exact.") {
		t.Fatalf("body lost after mutation: %q", issue.Body)
	}
}

func TestDiscoverSkipsCompletedProposalsByDefault(t *testing.T) {
	root := t.TempDir()
	pDir := filepath.Join(root, "2026", "11", "old")
	if err := os.MkdirAll(filepath.Join(pDir, "tickets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "README.md"), []byte("---\nid: 2026/11/old\nstatus: completed\n---\n# Old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "tickets", "01-x.md"), []byte("---\nid: \"01\"\ntitle: X\nstatus: open\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cat, err := tracker.DiscoverArtifacts(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Tickets) != 0 {
		t.Fatalf("expected 0 tickets from completed proposal by default, got %d", len(cat.Tickets))
	}
	catAll, err := tracker.DiscoverArtifactsWithConfig(root, tracker.Options{IncludeAllProposals: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(catAll.Tickets) != 1 {
		t.Fatalf("expected 1 ticket with IncludeAllProposals, got %d", len(catAll.Tickets))
	}
}
