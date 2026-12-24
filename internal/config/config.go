package config

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

const (
	ConfigDirName  = ".flowforge"
	ConfigFileName = "config.yaml"

	DefaultDocsDir        = "ff-wiki"
	DefaultStandardsGuide = "agents/standards.md"
)

type Config struct {
	Version          string                  `yaml:"version" mapstructure:"version"`
	VersionCheck     bool                    `yaml:"version_check" mapstructure:"version_check"`
	DocsDir          string                  `yaml:"docs_dir,omitempty" mapstructure:"docs_dir"`
	Workspace        WorkspaceConfig         `yaml:"workspace,omitempty" mapstructure:"workspace"`
	Projects         []ProjectConfig         `yaml:"projects,omitempty" mapstructure:"projects"`
	KnowledgeSources []KnowledgeSourceConfig `yaml:"knowledge_sources,omitempty" mapstructure:"knowledge_sources"`
	Modules          []string                `yaml:"modules,omitempty" mapstructure:"modules"`
	Orca             OrcaConfig              `yaml:"orca,omitempty" mapstructure:"orca"`
	Routing          map[string]RouteRule    `yaml:"routing,omitempty" mapstructure:"routing"`
	Agents           AgentsConfig            `yaml:"agents,omitempty" mapstructure:"agents"`
	Standards        StandardsConfig         `yaml:"standards,omitempty" mapstructure:"standards"`
	Evidence         EvidenceConfig          `yaml:"evidence,omitempty" mapstructure:"evidence"`
	Review           ReviewConfig            `yaml:"review,omitempty" mapstructure:"review"`
	Plan             PlanConfig              `yaml:"plan,omitempty" mapstructure:"plan"`
}

// WorkspaceConfig controls workspace topology detection for single-git,
// multi-git meta-repos, and plain folder workspaces.
type WorkspaceConfig struct {
	Topology string `yaml:"topology,omitempty" mapstructure:"topology"` // "" | "auto" | "single-git" | "multi-git" | "folder"
}

type StandardsConfig struct {
	Guide           string   `yaml:"guide,omitempty" mapstructure:"guide"`
	ExemptProposals []string `yaml:"exempt_proposals,omitempty" mapstructure:"exempt_proposals"`
}

type EvidenceConfig struct {
	ExemptProposals []string `yaml:"exempt_proposals,omitempty" mapstructure:"exempt_proposals"`
}

// ReviewConfig carries review convergence thresholds and skip rules.
// A zero numeric value falls back to the v6 default (2 rounds).
type ReviewConfig struct {
	MaxRounds         int      `yaml:"max_rounds,omitempty" mapstructure:"max_rounds"`
	MaxRound0Rechecks int      `yaml:"max_round0_rechecks,omitempty" mapstructure:"max_round0_rechecks"`
	MaxFixChanges     int      `yaml:"max_fix_changes,omitempty" mapstructure:"max_fix_changes"`
	MaxFixChangesHard int      `yaml:"max_fix_changes_hard,omitempty" mapstructure:"max_fix_changes_hard"`
	MaxArtifactBytes  int64    `yaml:"max_artifact_bytes,omitempty" mapstructure:"max_artifact_bytes"`
	MaxTicketBytes    int64    `yaml:"max_ticket_bytes,omitempty" mapstructure:"max_ticket_bytes"`
	SkipCapabilities  []string `yaml:"skip_capabilities,omitempty" mapstructure:"skip_capabilities"`
}

// PlanConfig carries the progressive ticket-slicing budgets consumed by the
// deterministic catalog gates (design pending-verify-and-batch-design 1.2). A
// zero value means "use the tracker default", so an unconfigured repository
// keeps the shipped DefaultMaxActiveTickets budget.
type PlanConfig struct {
	MaxActiveTickets int `yaml:"max_active_tickets,omitempty" mapstructure:"max_active_tickets"`
}

type AgentsConfig struct {
	Disabled           []string                         `yaml:"disabled,omitempty" mapstructure:"disabled"`
	Hosts              []string                         `yaml:"hosts,omitempty" mapstructure:"hosts"`
	MaxSteps           int                              `yaml:"max_steps,omitempty" mapstructure:"max_steps"`
	Models             map[string]ModelValue            `yaml:"models,omitempty" mapstructure:"models"`
	ModelOverrides     map[string]ModelValue            `yaml:"models_by_name,omitempty" mapstructure:"models_by_name"`
	ModelHostOverrides map[string]map[string]ModelValue `yaml:"models_by_host,omitempty" mapstructure:"models_by_host"`
	ModelSets          map[string]ModelSetConfig        `yaml:"model_sets,omitempty" mapstructure:"model_sets"`
	TestFileGlobs      []string                         `yaml:"test_file_globs,omitempty" mapstructure:"test_file_globs"`
	DisableTestGuard   bool                             `yaml:"disable_test_guard,omitempty" mapstructure:"disable_test_guard"`
	// DisableRawScriptModelGuard is read by the PI extension
	// (assets/pi/flowforge.ts) to allow raw-script delegation without an
	// explicit model. It must round-trip through Load/Save: dropping it on
	// save silently re-armed a guard the user had turned off.
	DisableRawScriptModelGuard bool `yaml:"disable_raw_script_model_guard,omitempty" mapstructure:"disable_raw_script_model_guard"`
}

type ProjectConfig struct {
	ID      string   `yaml:"id" mapstructure:"id"`
	SrcDirs []string `yaml:"srcDirs" mapstructure:"srcDirs"`
}

type KnowledgeSourceConfig struct {
	Name        string `yaml:"name" mapstructure:"name"`
	Path        string `yaml:"path" mapstructure:"path"`
	Type        string `yaml:"type" mapstructure:"type"`
	Category    string `yaml:"category" mapstructure:"category"`
	Trust       string `yaml:"trust" mapstructure:"trust"`
	Description string `yaml:"description" mapstructure:"description"`
}

var defaultConfig = Config{
	Version:      "6.0.0",
	VersionCheck: true,
	DocsDir:      DefaultDocsDir,
	Standards: StandardsConfig{
		Guide: DefaultStandardsGuide,
	},
}

func DefaultConfig() Config {
	return defaultConfig
}

func ConfigPath(projectRoot string) string {
	return filepath.Join(projectRoot, ConfigDirName, ConfigFileName)
}

func (c *Config) Save(projectRoot string) error {
	if c == nil {
		return fmt.Errorf("config is required")
	}

	type fileConfig struct {
		Version          string                  `yaml:"version"`
		VersionCheck     bool                    `yaml:"version_check"`
		DocsDir          string                  `yaml:"docs_dir,omitempty"`
		Workspace        WorkspaceConfig         `yaml:"workspace,omitempty"`
		Projects         []ProjectConfig         `yaml:"projects,omitempty"`
		KnowledgeSources []KnowledgeSourceConfig `yaml:"knowledge_sources,omitempty"`
		Modules          []string                `yaml:"modules,omitempty"`
		Orca             OrcaConfig              `yaml:"orca,omitempty"`
		Routing          map[string]RouteRule    `yaml:"routing,omitempty"`
		Agents           AgentsConfig            `yaml:"agents,omitempty"`
		Standards        StandardsConfig         `yaml:"standards,omitempty"`
		Evidence         EvidenceConfig          `yaml:"evidence,omitempty"`
		Review           ReviewConfig            `yaml:"review,omitempty"`
		Plan             PlanConfig              `yaml:"plan,omitempty"`
	}

	payload := fileConfig{
		Version:          c.Version,
		VersionCheck:     c.VersionCheck,
		DocsDir:          c.DocsDir,
		Workspace:        c.Workspace,
		Projects:         c.Projects,
		KnowledgeSources: c.KnowledgeSources,
		Modules:          c.Modules,
		Orca:             c.Orca,
		Routing:          c.Routing,
		Agents:           c.Agents,
		Standards:        c.Standards,
		Evidence:         c.Evidence,
		Review:           c.Review,
		Plan:             c.Plan,
	}

	data, err := yaml.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}

	configDir := filepath.Join(projectRoot, ConfigDirName)
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return fmt.Errorf("creating config directory: %w", err)
	}

	configPath := ConfigPath(projectRoot)
	if err := os.WriteFile(configPath, data, 0644); err != nil {
		return fmt.Errorf("writing config: %w", err)
	}

	return nil
}

func FindProjectRoot(startDir string) (string, error) {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", fmt.Errorf("resolving start directory: %w", err)
	}
	for {
		configPath := filepath.Join(dir, ConfigDirName, ConfigFileName)
		if _, err := os.Stat(configPath); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no .flowforge/config.yaml found in %s or parents", startDir)
		}
		dir = parent
	}
}

// warnOut is the destination for deprecated-config warnings emitted by Load.
// It is a package-level seam so tests can replace and capture the output.
var warnOut io.Writer = os.Stderr

func Load(projectRoot string) (*Config, error) {
	v := viper.New()
	v.SetConfigType("yaml")
	v.AddConfigPath(filepath.Join(projectRoot, ConfigDirName))
	v.SetConfigName("config")

	v.SetDefault("version", defaultConfig.Version)
	v.SetDefault("version_check", defaultConfig.VersionCheck)
	v.SetDefault("docs_dir", defaultConfig.DocsDir)
	v.SetDefault("projects", defaultConfig.Projects)
	v.SetDefault("knowledge_sources", []KnowledgeSourceConfig{})
	v.SetDefault("agents.disabled", []string{})
	v.SetDefault("standards.guide", defaultConfig.Standards.Guide)

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); ok {
			cfg := defaultConfig
			return &cfg, nil
		}
		return nil, fmt.Errorf("reading config: %w", err)
	}

	if err := validateRawModels(projectRoot); err != nil {
		return nil, err
	}
	warnDeprecatedWikiKeys(v)

	var cfg Config
	if err := v.Unmarshal(&cfg, viper.DecodeHook(mapstructure.ComposeDecodeHookFunc(modelValueDecodeHook))); err != nil {
		return nil, fmt.Errorf("unmarshaling config: %w", err)
	}
	return &cfg, nil
}

// warnDeprecatedWikiKeys reports legacy wiki-track keys still present in the
// raw viper config. The wiki track is removed; docs_dir is the single source
// of truth for the wiki/docs root, so these keys are ignored after warning.
func warnDeprecatedWikiKeys(v *viper.Viper) {
	if v.IsSet("wiki") {
		fmt.Fprintf(warnOut, "warning: config key %q is deprecated and ignored; wiki root is decided by %q only\n", "wiki.root", "docs_dir")
	}
	rawProjects, ok := v.Get("projects").([]any)
	if !ok {
		return
	}
	// Viper lowercases all config keys (including keys inside slices), so the
	// raw maps expose "wikiroot"/"id" in their normalized form.
	for _, raw := range rawProjects {
		project, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		wikiRoot, _ := project["wikiroot"].(string)
		if wikiRoot == "" {
			continue
		}
		id, _ := project["id"].(string)
		fmt.Fprintf(warnOut, "warning: config key %q is deprecated and ignored; use %q\n", fmt.Sprintf("projects[%s].wikiRoot", id), "docs_dir")
	}
}

func (c *Config) DocsRoot(projectRoot string) string {
	if c.DocsDir != "" {
		if filepath.IsAbs(c.DocsDir) {
			return c.DocsDir
		}
		return filepath.Join(projectRoot, c.DocsDir)
	}
	return filepath.Join(projectRoot, DefaultDocsDir)
}

func (c *Config) ProposalsDir(projectRoot string) string {
	return filepath.Join(c.DocsRoot(projectRoot), "proposals")
}

func ResolveProposalsDir(startDir string) (string, error) {
	projectRoot, err := FindProjectRoot(startDir)
	if err != nil {
		return filepath.Join(startDir, DefaultDocsDir, "proposals"), nil
	}

	cfg, err := Load(projectRoot)
	if err != nil {
		return "", fmt.Errorf("loading project configuration: %w", err)
	}

	return cfg.ProposalsDir(projectRoot), nil
}

func (c *Config) ProjectByID(id string) (ProjectConfig, bool) {
	for _, project := range c.Projects {
		if project.ID == id {
			return project, true
		}
	}

	return ProjectConfig{}, false
}

func (c *Config) ConfigDir(projectRoot string) string {
	return filepath.Join(projectRoot, ConfigDirName)
}

func (c *Config) CacheDir(projectRoot string) string {
	return filepath.Join(c.ConfigDir(projectRoot), "cache")
}
