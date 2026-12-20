package command

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

var expectedSubagentNames = []string{
	"flowforge-investigator",
	"flowforge-implementer",
	"flowforge-reviewer",
	"flowforge-planner",
}

var validModelProfiles = map[string]bool{
	"high-capability":        true,
	"tool-capable":           true,
	"tool-capable-read-only": true,
}

type subagentFrontmatter struct {
	FlowforgeAgent struct {
		Name         string `yaml:"name"`
		Description  string `yaml:"description"`
		ModelProfile string `yaml:"model_profile"`
		DefaultSkill string `yaml:"default_skill"`
		Permission   string `yaml:"permission"`
	} `yaml:"flowforge_agent"`
}

func subagentsSourceDir() string {
	return filepath.Clean(filepath.Join("..", "..", "assets", "subagents"))
}

func TestSubagentSourceFilesExist(t *testing.T) {
	entries, err := os.ReadDir(subagentsSourceDir())
	if err != nil {
		t.Fatalf("reading subagents dir: %v", err)
	}
	var found []string
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" {
			continue
		}
		found = append(found, strings.TrimSuffix(entry.Name(), ".md"))
	}
	sort.Strings(found)
	want := append([]string(nil), expectedSubagentNames...)
	sort.Strings(want)
	if len(found) != len(want) {
		t.Fatalf("expected %d inner subagent files, found %d: %v", len(want), len(found), found)
	}
	for i := range want {
		if found[i] != want[i] {
			t.Fatalf("subagent mismatch: found %v, want %v", found, want)
		}
	}
}

func TestSubagentSourceFrontmatterValid(t *testing.T) {
	for _, name := range expectedSubagentNames {
		path := filepath.Join(subagentsSourceDir(), name+".md")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading %s: %v", path, err)
		}
		content := string(data)
		if !strings.HasPrefix(content, "---\n") {
			t.Fatalf("%s missing opening frontmatter", path)
		}
		end := strings.Index(content[4:], "\n---\n")
		if end < 0 {
			t.Fatalf("%s missing closing frontmatter", path)
		}
		var fm subagentFrontmatter
		if err := yaml.Unmarshal([]byte(content[4:4+end]), &fm); err != nil {
			t.Fatalf("parsing frontmatter %s: %v", path, err)
		}
		if fm.FlowforgeAgent.Name != name {
			t.Errorf("%s: name %q != %q", path, fm.FlowforgeAgent.Name, name)
		}
		if fm.FlowforgeAgent.Description == "" {
			t.Errorf("%s: missing description", path)
		}
		if !validModelProfiles[fm.FlowforgeAgent.ModelProfile] {
			t.Errorf("%s: invalid model_profile %q", path, fm.FlowforgeAgent.ModelProfile)
		}
	}
}
