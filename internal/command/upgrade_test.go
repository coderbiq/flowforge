package command

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// TestSyncProjectAssetsWarnsWhenDeployFails pins Change 4: when
// deployManagedAssets fails, syncProjectAssets must emit a Warning: line on
// stderr before returning instead of swallowing the error silently.
func TestSyncProjectAssetsWarnsWhenDeployFails(t *testing.T) {
	projectRoot := t.TempDir()
	configDir := filepath.Join(projectRoot, ".flowforge")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte("version: 5.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A regular file where the deploy expects the .agents directory makes
	// copyDir(assets/skills -> .agents/skills) fail, which is the unwritable
	// target the ticket's counterexample scenario describes.
	if err := os.WriteFile(filepath.Join(projectRoot, ".agents"), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	withWorkingDir(t, projectRoot)

	cmd := &cobra.Command{}
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)

	syncProjectAssets(cmd, "assets synchronized")

	if !strings.Contains(stderr.String(), "Warning: failed to synchronize project assets:") {
		t.Fatalf("deploy failure must surface a Warning on stderr, stderr=%q stdout=%q", stderr.String(), stdout.String())
	}
	if strings.Contains(stdout.String(), "assets synchronized") {
		t.Fatalf("a failed sync must not report success, stdout=%q", stdout.String())
	}
}
