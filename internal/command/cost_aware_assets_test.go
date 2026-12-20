package command

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV6AssetBundleIntegrityAndSizeBudget(t *testing.T) {
	target := t.TempDir()
	docsRoot := filepath.Join(target, "ff-wiki")
	if err := deployManagedAssets(target, docsRoot); err != nil {
		t.Fatalf("deployManagedAssets failed: %v", err)
	}

	requiredSkills := []string{
		"_shared/CONTRACT.md",
		"flowforge-align/SKILL.md",
		"flowforge-design/SKILL.md",
		"flowforge-plan/SKILL.md",
		"flowforge-implement/SKILL.md",
		"flowforge-review/SKILL.md",
		"flowforge-diagnose/SKILL.md",
		"flowforge-roadmap/SKILL.md",
		"flowforge-triage/SKILL.md",
		"flowforge-research/SKILL.md",
	}

	var totalSkillBytes int
	for _, rel := range requiredSkills {
		src, err := os.ReadFile(filepath.Join("..", "..", "assets", "skills", filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("missing source skill %s: %v", rel, err)
		}
		emb, err := embeddedAssets.ReadFile("assets/skills/" + rel)
		if err != nil {
			t.Fatalf("missing embedded skill %s: %v", rel, err)
		}
		if !bytes.Equal(src, emb) {
			t.Fatalf("skill %s differs between assets/ and embedded mirror; run make sync-assets", rel)
		}
		dep, err := os.ReadFile(filepath.Join(target, ".agents", "skills", filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("missing deployed skill %s: %v", rel, err)
		}
		if !bytes.Equal(emb, dep) {
			t.Fatalf("skill %s differs after deploy", rel)
		}
		totalSkillBytes += len(src)
	}

	const maxSkillsBytes = 38 * 1024
	if totalSkillBytes > maxSkillsBytes {
		t.Fatalf("assets/skills total %d bytes exceeds v6 budget %d bytes", totalSkillBytes, maxSkillsBytes)
	}

	// Ensure no repo-local host topology leaked into generic assets/.
	forbidden := []string{
		"/vol3/1000/develop/flowforge",
		"410de0de-89a0-4e5b-8123-54e2f0c24eaa",
		"362ff5b9-3acf-4b57-819d-a8a6492679cf",
		"/Users/qiangbi/",
	}
	err := filepath.Walk(filepath.Join("..", "..", "assets"), func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		text := string(data)
		for _, tok := range forbidden {
			if strings.Contains(text, tok) {
				t.Errorf("asset %s leaks repo-local topology token %q", path, tok)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDeployCoreOnlyExcludesOptionalSkills(t *testing.T) {
	target := t.TempDir()
	docsRoot := filepath.Join(target, "ff-wiki")
	if err := deployManagedAssetsWithOptions(target, docsRoot, deployAssetsOptions{CoreOnly: true}); err != nil {
		t.Fatalf("deploy core-only failed: %v", err)
	}
	for _, core := range []string{"flowforge-align", "flowforge-design", "flowforge-plan", "flowforge-implement", "flowforge-review"} {
		if _, err := os.Stat(filepath.Join(target, ".agents", "skills", core, "SKILL.md")); err != nil {
			t.Errorf("core skill %s missing: %v", core, err)
		}
	}
	for opt := range optionalSkillDirs {
		if _, err := os.Stat(filepath.Join(target, ".agents", "skills", opt)); !os.IsNotExist(err) {
			t.Errorf("optional skill %s should not exist in --core-only mode", opt)
		}
	}
}
