package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFrontierCheckStatusAndBriefV6(t *testing.T) {
	root := t.TempDir()
	pDir := filepath.Join(root, "2026", "12", "feat-a")
	_ = os.MkdirAll(filepath.Join(pDir, "tickets"), 0o755)
	_ = os.WriteFile(filepath.Join(pDir, "README.md"), []byte("---\nid: 2026/12/feat-a\ntitle: Feat A\nstatus: active\nruntime: internal\n---\n"), 0o644)
	_ = os.WriteFile(filepath.Join(pDir, "design.md"), []byte("---\nrevision: 2\n---\n# Design\n"), 0o644)

	t1 := "---\nid: \"01\"\ntitle: Ready\nstatus: open\ncapability: backend\ndesign_rev: 2\nwrite_set: [pkg/a/**]\nverify_cmd: [\"go test ./pkg/a\"]\n---\n## Goal\nDo A.\n"
	t2 := "---\nid: \"02\"\ntitle: Draft\nstatus: draft\nblocked_reason: \"pending spec\"\n---\n"
	t3 := "---\nid: \"03\"\ntitle: Stale\nstatus: open\ndesign_rev: 1\n---\n"
	t4 := "---\nid: \"04\"\ntitle: Phys\nstatus: pending_verify\n---\n"
	_ = os.WriteFile(filepath.Join(pDir, "tickets", "01-ready.md"), []byte(t1), 0o644)
	_ = os.WriteFile(filepath.Join(pDir, "tickets", "02-draft.md"), []byte(t2), 0o644)
	_ = os.WriteFile(filepath.Join(pDir, "tickets", "03-stale.md"), []byte(t3), 0o644)
	_ = os.WriteFile(filepath.Join(pDir, "tickets", "04-phys.md"), []byte(t4), 0o644)

	out, _, err := execCLI(t, "frontier", "--dir", root, "--json")
	if err != nil {
		t.Fatalf("frontier failed: %v", err)
	}
	for _, want := range []string{`"ready"`, `"draft"`, `"upstream_changed"`, `"pending_verify"`, `"01"`, `"02"`, `"03"`, `"04"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("frontier JSON missing %s:\n%s", want, out)
		}
	}

	briefOut, _, err := execCLI(t, "brief", filepath.Join(pDir, "tickets", "01-ready.md"), "--role", "implement", "--base-sha", "abc1234")
	if err != nil {
		t.Fatalf("brief failed: %v", err)
	}
	if !strings.Contains(briefOut, "Do A.") || !strings.Contains(briefOut, "abc1234") {
		t.Fatalf("unexpected brief output:\n%s", briefOut)
	}

	statusOut, _, err := execCLI(t, "status", "--dir", root)
	if err != nil {
		t.Fatalf("status failed: %v", err)
	}
	if !strings.Contains(statusOut, "2026/12/feat-a") {
		t.Fatalf("status output missing proposal:\n%s", statusOut)
	}
}
