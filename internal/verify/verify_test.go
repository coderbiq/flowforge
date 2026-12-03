package verify

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestParseWriteSetVariants(t *testing.T) {
	cases := []struct {
		name, constraints string
		want              []string
	}{
		{"backtick comma", "- Write set: `internal/tracker/`, `internal/command/verify.go`", []string{"internal/tracker/", "internal/command/verify.go"}},
		{"Chinese separator and comment", "- Write set: `assets/AGENTS.md`、`internal/command/assets_deploy_test.go`（外加同步目录）", []string{"assets/AGENTS.md", "internal/command/assets_deploy_test.go"}},
		{"braces and Chinese semicolon", "- Write set: `internal/config/{config.go,config_test.go}`；`internal/verify/`。不新增依赖", []string{"internal/config/config.go", "internal/config/config_test.go", "internal/verify/"}},
		{"unquoted braces and comma", "- Write set: internal/config/{a.go,b.go}, internal/other.go", []string{"internal/config/a.go", "internal/config/b.go", "internal/other.go"}},
		{"plain paths", "- Write set: internal/foo/, internal/bar.go; ./internal/baz.go", []string{"internal/foo/", "internal/bar.go", "internal/baz.go"}},
		{"English comment and case", "- write set: `internal/foo/` (extra synchronized directory)", []string{"internal/foo/"}},
		{"multiline Constraints", "- must retain this contract\n- Write set: `internal/foo/`\n- must keep this behavior\n- Write set: `internal/bar.go`", []string{"internal/foo/", "internal/bar.go"}},
		{"outside Constraints ignored", "## Changes\n- Write set: `bad.go`\n\n## Constraints\n- Write set: `good.go`\n\n## Done and verify\n- Write set: `also-bad.go`", []string{"good.go"}},
		{"no Write set", "- must keep existing behavior", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := tc.constraints
			if !strings.Contains(input, "## Constraints") {
				input = "## Constraints\n\n" + input + "\n\n## Done and verify\n"
			}
			if got := ParseWriteSet(input); !reflect.DeepEqual(got, tc.want) && !(len(got) == 0 && len(tc.want) == 0) {
				t.Fatalf("ParseWriteSet() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestInspectWorkspaceGitWriteSetGuard(t *testing.T) {
	requireGit(t)
	root := t.TempDir()
	ticket := writeTicket(t, root, sampleTicket())
	writeFile(t, filepath.Join(root, "internal/foo/foo.go"), "package foo\n")
	writeFile(t, filepath.Join(root, "README.md"), "original\n")
	writeFile(t, filepath.Join(root, "internal/旧 name.go"), "package internal\n")
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=verify@example.com", "-c", "user.name=verify", "commit", "-q", "-m", "init")

	clean, err := InspectWorkspace(root, ticket)
	if err != nil {
		t.Fatalf("inspecting clean Git workspace: %v", err)
	}
	if !clean.InGitRepo || clean.HeadSHA == "" || len(clean.DirtyFiles) != 0 || len(clean.OutOfWriteSet) != 0 {
		t.Fatalf("clean Git workspace = %+v", clean)
	}
	if !reflect.DeepEqual(clean.WriteSet, []string{"internal/foo/"}) {
		t.Fatalf("WriteSet = %q, want [internal/foo/]", clean.WriteSet)
	}

	writeFile(t, filepath.Join(root, "internal/foo/foo.go"), "package foo\n// changed\n")
	writeFile(t, filepath.Join(root, "ff-wiki/proposals/demo/journal.md"), "journal\n")
	writeFile(t, filepath.Join(root, ".flowforge/verify-logs/demo/run.log"), "log\n")
	allowed, err := InspectWorkspace(root, ticket)
	if err != nil {
		t.Fatalf("inspecting allowed changes: %v", err)
	}
	if !allowed.InGitRepo || allowed.HeadSHA != clean.HeadSHA || len(allowed.OutOfWriteSet) != 0 {
		t.Fatalf("allowed changes must not violate the Write set: %+v", allowed)
	}

	writeFile(t, filepath.Join(root, "internal/other/leak.go"), "package other\n")
	writeFile(t, filepath.Join(root, "README.md"), "edited\n")
	git(t, root, "mv", "internal/旧 name.go", "internal/新 name.go")
	renameCmd := exec.Command("git", "-c", "commit.gpgsign=false", "status", "--porcelain", "-z", "-uall")
	renameCmd.Dir = root
	renameBytes, err := renameCmd.Output()
	if err != nil {
		t.Fatalf("reading staged rename status: %v", err)
	}
	if !strings.Contains(string(renameBytes), "R  internal/新 name.go\x00internal/旧 name.go\x00") {
		t.Fatalf("Git must emit an R -z record for this fixture, got %q", renameBytes)
	}
	violating, err := InspectWorkspace(root, ticket)
	if err != nil {
		t.Fatalf("inspecting violating changes: %v", err)
	}
	for _, path := range []string{"README.md", "internal/other/leak.go", "internal/旧 name.go", "internal/新 name.go"} {
		if !containsPath(violating.DirtyFiles, path) || !containsPath(violating.OutOfWriteSet, path) {
			t.Fatalf("R -z and untracked file %q must be inspected, got %+v", path, violating)
		}
	}
	if !sortIsAscending(violating.OutOfWriteSet) {
		t.Fatalf("OutOfWriteSet must be sorted: %q", violating.OutOfWriteSet)
	}
	if violating.HeadSHA != clean.HeadSHA {
		t.Fatalf("working tree changes must not change HEAD: %q vs %q", violating.HeadSHA, clean.HeadSHA)
	}

	writeFile(t, ticket, strings.Replace(sampleTicket(), "`internal/foo/`", "`internal/foo/`, `README.md`, `internal/other/*.go`", 1))
	matched, err := InspectWorkspace(root, ticket)
	if err != nil {
		t.Fatalf("inspecting matched changes: %v", err)
	}
	if containsPath(matched.OutOfWriteSet, "README.md") || containsPath(matched.OutOfWriteSet, "internal/other/leak.go") ||
		!containsPath(matched.OutOfWriteSet, "internal/旧 name.go") || !containsPath(matched.OutOfWriteSet, "internal/新 name.go") {
		t.Fatalf("exact path, directory and glob patterns must match their dirty files: %+v", matched)
	}

	withoutWriteSet := strings.Replace(sampleTicket(), "- Write set: `internal/foo/`", "- must preserve behavior", 1)
	writeFile(t, ticket, withoutWriteSet)
	without, err := InspectWorkspace(root, ticket)
	if err != nil {
		t.Fatalf("inspecting ticket without Write set: %v", err)
	}
	if !without.InGitRepo || len(without.OutOfWriteSet) != 0 {
		t.Fatalf("ticket without Write set must not block: %+v", without)
	}
	outside, err := InspectWorkspace(t.TempDir(), ticket)
	if err != nil {
		t.Fatalf("inspecting non-Git workspace: %v", err)
	}
	if outside.InGitRepo || len(outside.OutOfWriteSet) != 0 {
		t.Fatalf("non-Git workspace must not block: %+v", outside)
	}

	// Make Git report a staged copy. The source is in the Write set, while
	// the copy target is outside it; the C -z record has two NUL paths.
	copyRoot := t.TempDir()
	copyTicket := writeTicket(t, copyRoot, sampleTicket())
	original := "package foo\n// " + strings.Repeat("original content ", 10) + "\n"
	writeFile(t, filepath.Join(copyRoot, "internal/foo/source.go"), original)
	git(t, copyRoot, "init", "-q")
	git(t, copyRoot, "add", "-A")
	git(t, copyRoot, "-c", "user.email=verify@example.com", "-c", "user.name=verify", "commit", "-q", "-m", "init")
	git(t, copyRoot, "config", "status.renames", "copies")
	writeFile(t, filepath.Join(copyRoot, "internal/foo/source.go"), original+"// changed source\n")
	writeFile(t, filepath.Join(copyRoot, "internal/copied.go"), original)
	git(t, copyRoot, "add", "internal/foo/source.go", "internal/copied.go")
	statusCmd := exec.Command("git", "-c", "commit.gpgsign=false", "status", "--porcelain", "-z", "-uall")
	statusCmd.Dir = copyRoot
	statusBytes, err := statusCmd.Output()
	if err != nil {
		t.Fatalf("reading staged copy status: %v", err)
	}
	if !strings.Contains(string(statusBytes), "C  internal/copied.go\x00internal/foo/source.go\x00") {
		t.Fatalf("Git must emit a C -z record for this fixture, got %q", statusBytes)
	}
	copyStatus, err := InspectWorkspace(copyRoot, copyTicket)
	if err != nil {
		t.Fatalf("inspecting staged copy: %v", err)
	}
	if !containsPath(copyStatus.DirtyFiles, "internal/foo/source.go") || !containsPath(copyStatus.DirtyFiles, "internal/copied.go") ||
		!containsPath(copyStatus.OutOfWriteSet, "internal/copied.go") || containsPath(copyStatus.OutOfWriteSet, "internal/foo/source.go") {
		t.Fatalf("C -z must inspect source and target with the Write set: %+v", copyStatus)
	}
}

func TestInspectWorkspaceTransientIdentityProbe(t *testing.T) {
	requireShell(t)
	requireGit(t)
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	gitPath, err = filepath.Abs(gitPath)
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	ticket := writeTicket(t, root, sampleTicket())
	writeFile(t, filepath.Join(root, "internal/foo/foo.go"), "package foo\n")
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=verify@example.com", "-c", "user.name=verify", "commit", "-q", "-m", "init")
	writeFile(t, filepath.Join(root, "README.md"), "untracked outside Write set\n")

	wrapperDir := t.TempDir()
	probeMarker := filepath.Join(wrapperDir, "first-probe-failed")
	probeLog := filepath.Join(wrapperDir, "probes")
	wrapper := `#!/bin/sh
if [ "$1" = "rev-parse" ] && [ "$2" = "--is-inside-work-tree" ]; then
  if [ ! -e "$FLOWFORGE_TEST_GIT_MARKER" ]; then
    : > "$FLOWFORGE_TEST_GIT_MARKER"
    printf 'failed\n' >> "$FLOWFORGE_TEST_GIT_PROBES"
    printf 'transient git identity failure\n' >&2
    exit 128
  fi
  case "$FLOWFORGE_TEST_GIT_RETRY" in
    empty)
      printf 'empty\n' >> "$FLOWFORGE_TEST_GIT_PROBES"
      exit 0
      ;;
    unrecognized)
      printf 'unrecognized\n' >> "$FLOWFORGE_TEST_GIT_PROBES"
      printf 'unexpected identity\n'
      exit 0
      ;;
  esac
  printf 'forwarded\n' >> "$FLOWFORGE_TEST_GIT_PROBES"
fi
exec "$FLOWFORGE_TEST_REAL_GIT" "$@"
`
	if err := os.WriteFile(filepath.Join(wrapperDir, "git"), []byte(wrapper), 0o755); err != nil {
		t.Fatalf("creating Git wrapper: %v", err)
	}
	t.Setenv("FLOWFORGE_TEST_REAL_GIT", gitPath)
	t.Setenv("FLOWFORGE_TEST_GIT_MARKER", probeMarker)
	t.Setenv("FLOWFORGE_TEST_GIT_PROBES", probeLog)
	t.Setenv("FLOWFORGE_TEST_GIT_RETRY", "")
	t.Setenv("PATH", wrapperDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	status, inspectErr := InspectWorkspace(root, ticket)
	if got := readFile(t, probeLog); got != "failed\nforwarded\n" {
		t.Fatalf("identity probes = %q, want one failure followed by a real Git response", got)
	}
	if inspectErr != nil {
		t.Fatalf("inspecting after transient identity failure: %v", inspectErr)
	}
	if !status.InGitRepo || !containsPath(status.DirtyFiles, "README.md") || !containsPath(status.OutOfWriteSet, "README.md") {
		t.Errorf("recovered Git identity must inspect untracked outside file: %+v", status)
	}

	for _, tc := range []struct {
		name, retry string
	}{
		{name: "empty successful retry", retry: "empty"},
		{name: "unrecognized successful retry", retry: "unrecognized"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probeDir := t.TempDir()
			probeLog := filepath.Join(probeDir, "probes")
			t.Setenv("FLOWFORGE_TEST_GIT_MARKER", filepath.Join(probeDir, "first-probe-failed"))
			t.Setenv("FLOWFORGE_TEST_GIT_PROBES", probeLog)
			t.Setenv("FLOWFORGE_TEST_GIT_RETRY", tc.retry)

			status, err := InspectWorkspace(root, ticket)
			if got := readFile(t, probeLog); got != "failed\n"+tc.retry+"\n" {
				t.Fatalf("identity probes = %q, want initial failure then %s successful retry", got, tc.retry)
			}
			if err == nil {
				t.Fatalf("%s identity response must return an inspection error, got %+v", tc.retry, status)
			}
		})
	}

	t.Run("confirmed non-Git directory", func(t *testing.T) {
		nonGit, err := InspectWorkspace(t.TempDir(), ticket)
		if err != nil || nonGit.InGitRepo {
			t.Fatalf("confirmed non-Git directory = %+v, %v; want InGitRepo false, nil", nonGit, err)
		}
	})
}

func TestInspectWorkspaceCorruptIndexFailsClosed(t *testing.T) {
	requireGit(t)
	root := t.TempDir()
	ticket := writeTicket(t, root, sampleTicket())
	writeFile(t, filepath.Join(root, "internal/foo/foo.go"), "package foo\n")
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=verify@example.com", "-c", "user.name=verify", "commit", "-q", "-m", "init")
	git(t, root, "rev-parse", "--is-inside-work-tree")
	writeFile(t, filepath.Join(root, ".git/index"), "broken-index\n")

	cmd := exec.Command("git", "-c", "commit.gpgsign=false", "status", "--porcelain", "-z", "-uall")
	cmd.Dir = root
	output, statusErr := cmd.CombinedOutput()
	if exitErr, ok := statusErr.(*exec.ExitError); !ok || exitErr.ExitCode() != 128 {
		t.Fatalf("corrupt index must make git status exit 128, got %v (%q)", statusErr, output)
	}
	status, err := InspectWorkspace(root, ticket)
	if err == nil {
		t.Fatalf("corrupt Git index must return an inspection error, got %+v", status)
	}
	if !strings.Contains(err.Error(), "git status") {
		t.Fatalf("inspection error must identify failed git status: %v", err)
	}
}

func TestInspectWorkspaceLiteralBackslashOnUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a literal backslash is a Unix filename character")
	}
	requireGit(t)
	root := t.TempDir()
	ticket := writeTicket(t, root, strings.Replace(sampleTicket(), "`internal/foo/`", "`internal/foo.go`", 1))
	writeFile(t, filepath.Join(root, "internal/foo.go"), "package internal\n")
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=verify@example.com", "-c", "user.name=verify", "commit", "-q", "-m", "init")

	literal := `internal\foo.go`
	writeFile(t, filepath.Join(root, literal), "package internal\n")
	status, err := InspectWorkspace(root, ticket)
	if err != nil {
		t.Fatalf("inspecting literal backslash: %v", err)
	}
	if !containsPath(status.DirtyFiles, literal) || !containsPath(status.OutOfWriteSet, literal) {
		t.Fatalf("literal backslash must remain outside internal/foo.go Write set: %+v", status)
	}
}

func containsPath(paths []string, want string) bool {
	for _, path := range paths {
		if path == want {
			return true
		}
	}
	return false
}

func sortIsAscending(paths []string) bool {
	for i := 1; i < len(paths); i++ {
		if paths[i-1] > paths[i] {
			return false
		}
	}
	return true
}

func TestFormatSummaryWithHead(t *testing.T) {
	const log = ".flowforge/verify-logs/demo/run.log"
	const head = "a1b2c3d"
	if got, want := FormatSummaryWithHead("first\n  result ok  \n", log, head, MaxSummaryLen),
		"result ok [head=a1b2c3d] (log: "+log+")"; got != want {
		t.Fatalf("FormatSummaryWithHead = %q, want %q", got, want)
	}
	if got, want := FormatSummaryWithHead("result ok", log, "", MaxSummaryLen), FormatSummary("result ok", log, MaxSummaryLen); got != want {
		t.Fatalf("empty HEAD must retain FormatSummary behavior: %q vs %q", got, want)
	}
}

func TestParseChangeSpec(t *testing.T) {
	cases := []struct {
		name    string
		spec    string
		want    []int
		wantErr bool
	}{
		{name: "single", spec: "1", want: []int{1}},
		{name: "comma", spec: "1,3", want: []int{1, 3}},
		{name: "range", spec: "1-5", want: []int{1, 2, 3, 4, 5}},
		{name: "range and single", spec: "1-3,6", want: []int{1, 2, 3, 6}},
		{name: "unordered dedupe", spec: "3,1,3", want: []int{1, 3}},
		{name: "overlapping ranges", spec: "1-3,2-4", want: []int{1, 2, 3, 4}},
		{name: "single element range", spec: "2-2", want: []int{2}},
		{name: "whitespace padded", spec: " 2 , 4 ", want: []int{2, 4}},
		{name: "empty", spec: "", wantErr: true},
		{name: "not a number", spec: "abc", wantErr: true},
		{name: "zero", spec: "0", wantErr: true},
		{name: "descending", spec: "5-3", wantErr: true},
		{name: "dangling dash", spec: "1-", wantErr: true},
		{name: "empty entry", spec: "1,,2", wantErr: true},
		{name: "huge range", spec: "1-100000", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseChangeSpec(tc.spec)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("ParseChangeSpec(%q) = %v, want error", tc.spec, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseChangeSpec(%q) returned error: %v", tc.spec, err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("ParseChangeSpec(%q) = %v, want %v", tc.spec, got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("ParseChangeSpec(%q) = %v, want %v", tc.spec, got, tc.want)
				}
			}
		})
	}
}

func TestFormatSummaryIsSingleLineAndCapped(t *testing.T) {
	raw := "installing deps\n\tsecondary `quoted` line\n\n  final   failure\tline  \n\n"
	summary := FormatSummary(raw, ".flowforge/verify-logs/demo/01-x.log", MaxSummaryLen)

	if strings.ContainsAny(summary, "\n\r\t`") {
		t.Fatalf("summary is not single-line safe: %q", summary)
	}
	if !strings.HasPrefix(summary, "final failure line") {
		t.Fatalf("summary should keep the last meaningful line, got %q", summary)
	}
	if !strings.HasSuffix(summary, "(log: .flowforge/verify-logs/demo/01-x.log)") {
		t.Fatalf("summary should append the log pointer, got %q", summary)
	}

	long := FormatSummary(strings.Repeat("a", 900), "x.log", MaxSummaryLen)
	body := strings.TrimSuffix(long, " (log: x.log)")
	if got := len([]rune(body)); got != MaxSummaryLen {
		t.Fatalf("summary body length = %d, want %d", got, MaxSummaryLen)
	}

	empty := FormatSummary("   \n\t\n", "x.log", MaxSummaryLen)
	if !strings.HasPrefix(empty, "(no output)") {
		t.Fatalf("empty output should still produce a non-empty summary, got %q", empty)
	}
}

func TestFormatSummaryWithoutLogPointer(t *testing.T) {
	if got := FormatSummary("boom\n", "", 0); got != "boom" {
		t.Fatalf("summary without log pointer = %q, want %q", got, "boom")
	}
}

func TestRunCommandMergesOutputStreamsAndWritesLog(t *testing.T) {
	requireShell(t)
	root := t.TempDir()

	result, err := RunCommand(context.Background(), Options{
		ProjectRoot: root,
		Feature:     "demo",
		TicketStem:  "01-sample",
		Command:     []string{"sh", "-c", "echo stdout-line; echo stderr-line >&2; pwd; exit 3"},
	})
	if err != nil {
		t.Fatalf("RunCommand returned error: %v", err)
	}
	if result.ExitCode != 3 {
		t.Fatalf("ExitCode = %d, want 3", result.ExitCode)
	}
	for _, want := range []string{"stdout-line", "stderr-line", root} {
		if !strings.Contains(result.Output, want) {
			t.Fatalf("merged output missing %q: %q", want, result.Output)
		}
	}
	if !strings.HasPrefix(result.LogPath, ".flowforge/verify-logs/demo/01-sample-") {
		t.Fatalf("LogPath = %q, want .flowforge/verify-logs/demo/01-sample-<timestamp>.log", result.LogPath)
	}

	logBytes, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(result.LogPath)))
	if err != nil {
		t.Fatalf("reading log: %v", err)
	}
	logBody := string(logBytes)
	for _, want := range []string{"cmd: sh -c", "cwd: " + root, "ts: ", "exit: 3", "duration: ", "stdout-line", "stderr-line"} {
		if !strings.Contains(logBody, want) {
			t.Fatalf("log missing metadata %q:\n%s", want, logBody)
		}
	}
}

func TestRunCommandCapsCapturedOutput(t *testing.T) {
	requireShell(t)
	root := t.TempDir()

	result, err := RunCommand(context.Background(), Options{
		ProjectRoot: root,
		Command:     []string{"sh", "-c", "yes aaaaaaaaaa | head -c 2000000"},
	})
	if err != nil {
		t.Fatalf("RunCommand returned error: %v", err)
	}
	if !result.Truncated {
		t.Fatal("expected the capture to be marked truncated")
	}
	if len(result.Output) > MaxOutputBytes {
		t.Fatalf("captured %d bytes, want <= %d", len(result.Output), MaxOutputBytes)
	}
	if result.ExitCode != 0 {
		t.Fatalf("ExitCode = %d, want 0", result.ExitCode)
	}
}

func TestRunCommandKeepsEveryRunAddressable(t *testing.T) {
	requireShell(t)
	root := t.TempDir()
	opts := Options{
		ProjectRoot: root,
		Feature:     "demo",
		TicketStem:  "01-sample",
		Command:     []string{"sh", "-c", "echo run"},
	}

	first, err := RunCommand(context.Background(), opts)
	if err != nil {
		t.Fatalf("first RunCommand returned error: %v", err)
	}
	second, err := RunCommand(context.Background(), opts)
	if err != nil {
		t.Fatalf("second RunCommand returned error: %v", err)
	}

	if first.LogPath == second.LogPath {
		t.Fatalf("two runs share the log file %q and would overwrite evidence", first.LogPath)
	}
	for _, run := range []*Result{first, second} {
		body, readErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(run.LogPath)))
		if readErr != nil {
			t.Fatalf("reading log %s: %v", run.LogPath, readErr)
		}
		if !strings.Contains(string(body), "run") {
			t.Fatalf("log %s lost its output:\n%s", run.LogPath, body)
		}
	}
}

func TestRunCommandRejectsEmptyCommand(t *testing.T) {
	if _, err := RunCommand(context.Background(), Options{ProjectRoot: t.TempDir()}); err == nil {
		t.Fatal("expected an error for an empty command")
	}
}

func TestFeatureForTicketAndStem(t *testing.T) {
	ticket := "ff-wiki/proposals/demo/issues/01-sample.md"
	if got := FeatureForTicket(ticket); got != "demo" {
		t.Fatalf("FeatureForTicket = %q, want demo", got)
	}
	if got := TicketStem(ticket); got != "01-sample" {
		t.Fatalf("TicketStem = %q, want 01-sample", got)
	}
	if got := FeatureForTicket("/tmp/loose-ticket.md"); got != "default" {
		t.Fatalf("FeatureForTicket(fallback) = %q, want default", got)
	}
}

func TestWriteEvidenceInsertsQuadrupleAndChecks(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "internal/foo/foo.go"), "package foo\n")
	ticketPath := writeTicket(t, root, sampleTicket())

	checked, err := WriteEvidence(WriteRequest{
		TicketPath:  ticketPath,
		ProjectRoot: root,
		Numbers:     []int{1, 2},
		Evidence: Evidence{
			Command:  "go version",
			ExitCode: 0,
			Output:   "go version go1.22 (log: .flowforge/verify-logs/demo/01-sample-20240101-000000.log)",
			Artifact: "internal/foo/foo.go",
		},
		Check: true,
	})
	if err != nil {
		t.Fatalf("WriteEvidence returned error: %v", err)
	}
	if len(checked) != 2 || checked[0] != 1 || checked[1] != 2 {
		t.Fatalf("checked = %v, want [1 2]", checked)
	}

	body := readFile(t, ticketPath)
	if !strings.Contains(body, "- [x] 1. First thing.") || !strings.Contains(body, "- [x] 2. Second thing.") {
		t.Fatalf("requested Changes were not checked:\n%s", body)
	}
	if !strings.Contains(body, "- [ ] 3. Third thing.") {
		t.Fatalf("unrequested Change must stay unchecked:\n%s", body)
	}
	for _, want := range []string{
		"  - cmd: go version",
		"  - exit: 0",
		"  - output: go version go1.22",
		"  - artifact: internal/foo/foo.go",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing evidence line %q:\n%s", want, body)
		}
	}
	if got := strings.Count(body, "  - cmd: go version"); got != 2 {
		t.Fatalf("inserted %d quadruples, want 2:\n%s", got, body)
	}
	if strings.Contains(body, "cmd: `") {
		t.Fatalf("quadruple must not be quoted with backticks:\n%s", body)
	}
	if constraints := body[strings.Index(body, "## Constraints"):]; !strings.Contains(constraints, "- Write set: `internal/foo/`") {
		t.Fatalf("## Constraints section was modified:\n%s", constraints)
	}
}

func TestWriteEvidenceReplacesExistingQuadruple(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "internal/foo/foo.go"), "package foo\n")
	ticket := strings.Replace(sampleTicket(),
		"- [ ] 1. First thing.\n",
		"- [ ] 1. First thing.\n  - cmd: old command\n  - exit: 9\n  - output: old output\n  - artifact: old.go\n",
		1)
	ticketPath := writeTicket(t, root, ticket)

	if _, err := WriteEvidence(WriteRequest{
		TicketPath:  ticketPath,
		ProjectRoot: root,
		Numbers:     []int{1},
		Evidence: Evidence{
			Command:  "go version",
			ExitCode: 0,
			Output:   "new output",
			Artifact: "internal/foo/foo.go",
		},
		Check: true,
	}); err != nil {
		t.Fatalf("WriteEvidence returned error: %v", err)
	}

	body := readFile(t, ticketPath)
	if strings.Contains(body, "old command") || strings.Contains(body, "old.go") {
		t.Fatalf("stale quadruple was not replaced:\n%s", body)
	}
	if got := strings.Count(body, "  - cmd: go version"); got != 1 {
		t.Fatalf("quadruple written %d times, want 1:\n%s", got, body)
	}
	if !strings.Contains(body, "- [x] 1. First thing.") {
		t.Fatalf("Change 1 should be checked:\n%s", body)
	}
}

func TestWriteEvidenceNonZeroExitNeverChecks(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "internal/foo/foo.go"), "package foo\n")
	ticketPath := writeTicket(t, root, sampleTicket())

	checked, err := WriteEvidence(WriteRequest{
		TicketPath:  ticketPath,
		ProjectRoot: root,
		Numbers:     []int{1},
		Evidence: Evidence{
			Command:  "sh -c 'exit 7'",
			ExitCode: 7,
			Output:   "boom (log: .flowforge/verify-logs/demo/01-sample-1.log)",
			Artifact: "internal/foo/foo.go",
		},
		Check: true,
	})
	if err != nil {
		t.Fatalf("WriteEvidence returned error: %v", err)
	}
	if len(checked) != 0 {
		t.Fatalf("checked = %v, want none", checked)
	}

	body := readFile(t, ticketPath)
	if strings.Contains(body, "- [x] 1. First thing.") {
		t.Fatalf("non-zero exit must never check off a Change:\n%s", body)
	}
	if !strings.Contains(body, "  - exit: 7") {
		t.Fatalf("non-zero exit must still be recorded:\n%s", body)
	}
}

func TestWriteEvidenceMissingChangeNumberLeavesFileUntouched(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "internal/foo/foo.go"), "package foo\n")
	ticketPath := writeTicket(t, root, sampleTicket())
	before := readFile(t, ticketPath)

	_, err := WriteEvidence(WriteRequest{
		TicketPath:  ticketPath,
		ProjectRoot: root,
		Numbers:     []int{1, 99},
		Evidence:    Evidence{Command: "go version", ExitCode: 0, Output: "ok", Artifact: "internal/foo/foo.go"},
		Check:       true,
	})
	if err == nil {
		t.Fatal("expected an error for a missing Change number")
	}
	if !strings.Contains(err.Error(), "99") {
		t.Fatalf("error should name the missing Change: %v", err)
	}
	if got := readFile(t, ticketPath); got != before {
		t.Fatalf("ticket was modified despite the missing Change:\n%s", got)
	}

	missing, err := MissingChangeNumbers(ticketPath, []int{1, 2, 3, 4})
	if err != nil {
		t.Fatalf("MissingChangeNumbers returned error: %v", err)
	}
	if len(missing) != 1 || missing[0] != 4 {
		t.Fatalf("MissingChangeNumbers = %v, want [4]", missing)
	}
}

func TestWriteEvidenceMissingArtifactLeavesFileUntouched(t *testing.T) {
	root := t.TempDir()
	ticketPath := writeTicket(t, root, sampleTicket())
	before := readFile(t, ticketPath)

	_, err := WriteEvidence(WriteRequest{
		TicketPath:  ticketPath,
		ProjectRoot: root,
		Numbers:     []int{1},
		Evidence:    Evidence{Command: "go version", ExitCode: 0, Output: "ok", Artifact: "nonexistent.go"},
		Check:       true,
	})
	if err == nil {
		t.Fatal("expected an error for a missing artifact")
	}
	if !strings.Contains(err.Error(), "nonexistent.go") {
		t.Fatalf("error should name the missing artifact: %v", err)
	}
	if got := readFile(t, ticketPath); got != before {
		t.Fatalf("ticket was modified despite the missing artifact:\n%s", got)
	}
}

func TestWriteEvidenceWithoutChangesSectionFails(t *testing.T) {
	root := t.TempDir()
	ticketPath := writeTicket(t, root, "# 01: no changes section\n\n## Constraints\n\n- Write set: `x/`\n")

	if _, err := MissingChangeNumbers(ticketPath, []int{1}); err == nil {
		t.Fatal("expected an error when the ticket has no Changes section")
	}
}

func TestAppendBlockedEvidenceAppendsThenUpdates(t *testing.T) {
	root := t.TempDir()
	ticketPath := writeTicket(t, root, sampleTicket())

	first := BlockedEvidence{
		Command:     "sh -c 'exit 7'",
		ExitCode:    7,
		Failures:    3,
		MaxFailures: 3,
		Summary:     "boom",
		LogPath:     ".flowforge/verify-logs/demo/01-sample-1.log",
		RecordedAt:  "2024-01-01T00:00:00Z",
	}
	if err := AppendBlockedEvidence(ticketPath, first); err != nil {
		t.Fatalf("AppendBlockedEvidence returned error: %v", err)
	}
	body := readFile(t, ticketPath)
	if !strings.Contains(body, "## Blocked evidence") {
		t.Fatalf("blocked evidence heading missing:\n%s", body)
	}
	for _, want := range []string{
		"- command: sh -c 'exit 7'",
		"- exit: 7",
		"- consecutive_failures: 3 (threshold 3)",
		"- summary: boom",
		"- log: .flowforge/verify-logs/demo/01-sample-1.log",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("blocked evidence missing %q:\n%s", want, body)
		}
	}
	if !strings.Contains(body, "- go test ./internal/foo") {
		t.Fatalf("original ticket content must be preserved:\n%s", body)
	}

	second := first
	second.Command = "go build ./..."
	second.Summary = "compile failed"
	if err := AppendBlockedEvidence(ticketPath, second); err != nil {
		t.Fatalf("AppendBlockedEvidence (update) returned error: %v", err)
	}
	body = readFile(t, ticketPath)
	if got := strings.Count(body, "## Blocked evidence"); got != 1 {
		t.Fatalf("blocked evidence heading duplicated %d times:\n%s", got, body)
	}
	if !strings.Contains(body, "- command: go build ./...") || strings.Contains(body, "- summary: boom") {
		t.Fatalf("blocked evidence was not updated in place:\n%s", body)
	}
}

func TestBreakerKeyNormalizesWhitespace(t *testing.T) {
	got := BreakerKey("ff-wiki/proposals/demo/issues/01.md", "go   test\t./internal/foo")
	want := "ff-wiki/proposals/demo/issues/01.md\x00go test ./internal/foo"
	if got != want {
		t.Fatalf("BreakerKey = %q, want %q", got, want)
	}
}

func TestBreakerTripsFreshensAndResets(t *testing.T) {
	root := t.TempDir()
	breaker, err := LoadBreaker(root)
	if err != nil {
		t.Fatalf("LoadBreaker returned error: %v", err)
	}
	if _, ok := breaker.Entry("k"); ok {
		t.Fatal("fresh breaker should be empty")
	}

	if check := breaker.Check("k", "fp1", 3, false); check.Refused {
		t.Fatal("breaker must not refuse before the threshold")
	}
	for i := 1; i <= 3; i++ {
		count, tripped := breaker.RecordFailure("k", "fp1", "log", 7, 3)
		if count != i {
			t.Fatalf("count = %d, want %d", count, i)
		}
		if want := i >= 3; tripped != want {
			t.Fatalf("tripped at count %d = %v, want %v", i, tripped, want)
		}
		if pending := breaker.PendingCount("k"); pending != i+1 {
			t.Fatalf("PendingCount = %d, want %d", pending, i+1)
		}
	}
	if err := breaker.Save(); err != nil {
		t.Fatalf("Save returned error: %v", err)
	}

	reloaded, err := LoadBreaker(root)
	if err != nil {
		t.Fatalf("reloading breaker: %v", err)
	}
	state, ok := reloaded.Entry("k")
	if !ok || state.Count != 3 || state.LastExit != 7 || state.TreeFingerprint != "fp1" {
		t.Fatalf("persisted state = %+v (present=%v), want count 3 / exit 7 / fp1", state, ok)
	}
	if check := reloaded.Check("k", "fp1", 3, false); !check.Refused || check.Reason != "tripped" {
		t.Fatalf("tripped breaker should refuse, got %+v", check)
	}
	if check := reloaded.Check("k", "fp2", 3, false); check.Refused || check.Reason != "freshened" {
		t.Fatalf("changed fingerprint should freshen the breaker, got %+v", check)
	}

	for i := 0; i < 3; i++ {
		reloaded.RecordFailure("k", "fp1", "log", 7, 3)
	}
	if check := reloaded.Check("k", "fp1", 3, true); check.Refused || check.Reason != "reset" {
		t.Fatalf("--reset-breaker should clear the counter, got %+v", check)
	}
	if _, ok := reloaded.Entry("k"); ok {
		t.Fatal("reset must delete the entry")
	}
}

func TestBreakerRecordSuccessClearsCounter(t *testing.T) {
	root := t.TempDir()
	breaker, err := LoadBreaker(root)
	if err != nil {
		t.Fatalf("LoadBreaker returned error: %v", err)
	}
	breaker.RecordFailure("k", "fp", "log", 1, 3)
	breaker.RecordSuccess("k")
	if _, ok := breaker.Entry("k"); ok {
		t.Fatal("a successful run must clear the counter")
	}
}

func TestBreakerCheckDoesNotFreshenOnUnknownFingerprint(t *testing.T) {
	cases := []struct {
		name    string
		stored  string
		current string
	}{
		{name: "recorded fingerprint unknown", stored: "", current: "abc"},
		{name: "current fingerprint unknown", stored: "abc", current: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			breaker, err := LoadBreaker(root)
			if err != nil {
				t.Fatalf("LoadBreaker returned error: %v", err)
			}
			for i := 0; i < 3; i++ {
				breaker.RecordFailure("k", tc.stored, "log", 7, 3)
			}

			check := breaker.Check("k", tc.current, 3, false)
			if !check.Refused || check.Reason != "tripped" {
				t.Fatalf("an unknown fingerprint must not freshen the breaker, got %+v", check)
			}
			if _, ok := breaker.Entry("k"); !ok {
				t.Fatal("an unknown fingerprint must not delete the recorded state")
			}
			if reset := breaker.Check("k", tc.current, 3, true); reset.Refused || reset.Reason != "reset" {
				t.Fatalf("--reset-breaker must still clear the counter, got %+v", reset)
			}
		})
	}

	// Counterexample for a partial fix: a run recorded where the fingerprint is
	// unknown stores an empty one, so the tree later becoming fingerprintable
	// must not be read as "the source changed". The fourth attempt stays
	// refused, the child command never runs again, and the marker that counts
	// executions keeps its three lines.
	root := t.TempDir()
	marker := filepath.Join(root, "runs.txt")
	runs := 0
	attempt := func(fingerprint string) bool {
		breaker, err := LoadBreaker(root)
		if err != nil {
			t.Fatalf("LoadBreaker returned error: %v", err)
		}
		check := breaker.Check("k", fingerprint, 3, false)
		if check.Refused {
			return true
		}
		runs++
		writeFile(t, marker, strings.Repeat("run\n", runs))
		breaker.RecordFailure("k", fingerprint, "log", 7, 3)
		if err := breaker.Save(); err != nil {
			t.Fatalf("Save returned error: %v", err)
		}
		return false
	}

	for i := 1; i <= 4; i++ {
		if refused, want := attempt(""), i == 4; refused != want {
			t.Fatalf("attempt %d refused = %v, want %v", i, refused, want)
		}
	}
	if refused := attempt("abc"); !refused {
		t.Fatal("a fingerprint appearing after an unknown one must not refresh the breaker")
	}
	if got, want := readFile(t, marker), "run\nrun\nrun\n"; got != want {
		t.Fatalf("marker = %q, want %q (the refused attempt must not run the command)", got, want)
	}
}

func TestLoadBreakerRejectsCorruptState(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, filepath.FromSlash(StateFileRelPath)), "{not json")

	if _, err := LoadBreaker(root); err == nil {
		t.Fatal("expected an error for corrupt breaker state")
	}
}

func TestTreeFingerprintNonGitIsEmpty(t *testing.T) {
	if got := TreeFingerprint(t.TempDir()); got != "" {
		t.Fatalf("TreeFingerprint outside git = %q, want empty", got)
	}
}

func TestTreeFingerprintTracksWorkingTreeEdits(t *testing.T) {
	requireGit(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "main.go"), "package main\n")
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=verify@example.com", "-c", "user.name=verify", "commit", "-q", "-m", "init")

	clean := TreeFingerprint(root)
	if clean == "" {
		t.Fatal("TreeFingerprint in a git repo must not be empty")
	}
	if again := TreeFingerprint(root); again != clean {
		t.Fatalf("TreeFingerprint is not stable: %q vs %q", clean, again)
	}

	writeFile(t, filepath.Join(root, "main.go"), "package main\n\n// changed\n")
	if changed := TreeFingerprint(root); changed == clean {
		t.Fatal("TreeFingerprint must change after a working tree edit")
	}
}

func sampleTicket() string {
	var b strings.Builder
	b.WriteString("---\nflowforge:\n  schema: 1\n  role: ticket\n---\n\n")
	b.WriteString("# 01: Sample\n\n**Status:** open\n\n")
	b.WriteString("## Changes\n\n")
	b.WriteString("- [ ] 1. First thing.\n")
	b.WriteString("- [ ] 2. Second thing.\n")
	b.WriteString("- [ ] 3. Third thing.\n\n")
	b.WriteString("## Constraints\n\n")
	b.WriteString("- Write set: `internal/foo/`\n\n")
	b.WriteString("## Done and verify\n\n")
	b.WriteString("- go test ./internal/foo\n")
	return b.String()
}

func writeTicket(t *testing.T, root, body string) string {
	t.Helper()
	dir := filepath.Join(root, "ff-wiki", "proposals", "demo", "issues")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("creating ticket dir: %v", err)
	}
	path := filepath.Join(dir, "01-sample.md")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("writing ticket: %v", err)
	}
	return path
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("creating dir for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(data)
}

func requireShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell required")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}
}

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	// commit.gpgsign=false keeps the helper independent of the developer's
	// global git configuration: a signing hook would otherwise make every test
	// commit fail before the assertions run.
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_DATE=2024-01-01T00:00:00Z",
		"GIT_COMMITTER_DATE=2024-01-01T00:00:00Z",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func TestParseWriteSetCRLFAndGlobSemantics(t *testing.T) {
	crlfTicket := "# 01: CRLF\r\n\r\n## Constraints\r\n\r\n- must hold\r\n- Write set: `internal/foo/*.go`\r\n\r\n## Done and verify\r\n"
	got := ParseWriteSet(crlfTicket)
	if len(got) != 1 || got[0] != "internal/foo/*.go" {
		t.Fatalf("ParseWriteSet(CRLF) = %v, want [internal/foo/*.go]", got)
	}
	if !matchWriteSetPattern("internal/foo/a.go", got) {
		t.Fatal("single-level glob must match direct child")
	}
	if matchWriteSetPattern("internal/foo/sub/leak.go", got) {
		t.Fatal("single-level glob must not match across subdirectories")
	}
}

func TestInspectWorkspaceSymlinkNestedProjectAndCorruptRef(t *testing.T) {
	requireGit(t)

	t.Run("nested-project-and-symlinked-ticket-path", func(t *testing.T) {
		repoRoot := t.TempDir()
		projectRoot := filepath.Join(repoRoot, "apps", "svc")
		ticketPath := filepath.Join(projectRoot, "ff-wiki", "proposals", "demo", "issues", "01-demo.md")
		writeFile(t, filepath.Join(projectRoot, ".flowforge", "config.yaml"), "version: 1\ndocs_dir: ff-wiki\n")
		writeFile(t, ticketPath, "# 01: Demo\r\n\r\n## Constraints\r\n\r\n- Write set: `internal/foo/`\r\n")
		writeFile(t, filepath.Join(projectRoot, "internal", "foo", "foo.go"), "package foo\n")

		git(t, repoRoot, "init", "-q")
		git(t, repoRoot, "add", "-A")
		git(t, repoRoot, "-c", "user.email=verify@example.com", "-c", "user.name=verify", "commit", "-q", "-m", "init")

		// Modify an in-writeset file, the ticket itself, and a .flowforge log.
		writeFile(t, filepath.Join(projectRoot, "internal", "foo", "foo.go"), "package foo\n// updated\n")
		writeFile(t, ticketPath, "# 01: Demo\r\n\r\n## Constraints\r\n\r\n- Write set: `internal/foo/`\r\n- edited\r\n")
		writeFile(t, filepath.Join(projectRoot, ".flowforge", "verify-logs", "demo", "run.log"), "ok\n")

		// Access ticketPath through a symlinked directory alias when supported.
		lookupTicket := ticketPath
		if runtime.GOOS != "windows" {
			aliasDir := filepath.Join(t.TempDir(), "alias")
			if err := os.Symlink(projectRoot, aliasDir); err == nil {
				lookupTicket = filepath.Join(aliasDir, "ff-wiki", "proposals", "demo", "issues", "01-demo.md")
			}
		}

		ws, err := InspectWorkspace(projectRoot, lookupTicket)
		if err != nil {
			t.Fatalf("InspectWorkspace nested/symlink failed: %v", err)
		}
		if len(ws.OutOfWriteSet) != 0 {
			t.Fatalf("expected 0 out-of-write-set files, got %v", ws.OutOfWriteSet)
		}

		// An outside file under the nested project must still be caught.
		writeFile(t, filepath.Join(projectRoot, "internal", "other", "leak.go"), "package other\n")
		ws, err = InspectWorkspace(projectRoot, lookupTicket)
		if err != nil {
			t.Fatalf("InspectWorkspace with outside file failed: %v", err)
		}
		if len(ws.OutOfWriteSet) != 1 || ws.OutOfWriteSet[0] != "apps/svc/internal/other/leak.go" {
			t.Fatalf("OutOfWriteSet = %v, want [apps/svc/internal/other/leak.go]", ws.OutOfWriteSet)
		}
	})

	t.Run("corrupt-loose-branch-ref-fails-closed", func(t *testing.T) {
		root := t.TempDir()
		ticketPath := filepath.Join(root, "ff-wiki", "proposals", "demo", "issues", "01-demo.md")
		writeFile(t, ticketPath, "# 01: Demo\n\n## Constraints\n\n- Write set: `internal/foo/`\n")
		git(t, root, "init", "-q")
		git(t, root, "add", "-A")
		git(t, root, "-c", "user.email=verify@example.com", "-c", "user.name=verify", "commit", "-q", "-m", "init")

		refOut, err := gitOutput(root, "symbolic-ref", "--quiet", "HEAD")
		if err != nil {
			t.Fatalf("symbolic-ref HEAD: %v", err)
		}
		refFile := filepath.Join(root, ".git", filepath.FromSlash(strings.TrimSpace(refOut)))
		if err := os.WriteFile(refFile, []byte("not-a-valid-sha\n"), 0o644); err != nil {
			t.Fatalf("corrupting ref %s: %v", refFile, err)
		}

		if _, err := InspectWorkspace(root, ticketPath); err == nil {
			t.Fatal("InspectWorkspace must fail closed when the current branch ref is corrupt")
		}
	})
}
