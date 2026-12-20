package tracker

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// ProposalStatus represents the lifecycle state of a proposal.
type ProposalStatus string

const (
	ProposalDraft      ProposalStatus = "draft"
	ProposalActive     ProposalStatus = "active"
	ProposalPaused     ProposalStatus = "paused"
	ProposalCompleted  ProposalStatus = "completed"
	ProposalCancelled  ProposalStatus = "cancelled"
	ProposalSuperseded ProposalStatus = "superseded"
)

// ProposalPhase represents the current workflow phase of a proposal.
type ProposalPhase string

const (
	PhaseAlign        ProposalPhase = "align"
	PhaseDesign       ProposalPhase = "design"
	PhasePlan         ProposalPhase = "plan"
	PhaseImplementing ProposalPhase = "implementing"
	PhaseVerifying    ProposalPhase = "verifying"
	PhaseDone         ProposalPhase = "done"
)

// RuntimeMode classifies whether a proposal touches external runtime surfaces.
type RuntimeMode string

const (
	RuntimeExternal RuntimeMode = "external"
	RuntimeInternal RuntimeMode = "internal"
)

// Proposal represents one immutable proposal directory under <docs_dir>/proposals/<YYYY>/<MM>/<slug>/.
type Proposal struct {
	ID                  string         `yaml:"id" json:"id"`
	Slug                string         `yaml:"slug,omitempty" json:"slug"`
	Title               string         `yaml:"title,omitempty" json:"title"`
	Status              ProposalStatus `yaml:"status,omitempty" json:"status"`
	Phase               ProposalPhase  `yaml:"phase,omitempty" json:"phase"`
	Module              string         `yaml:"module,omitempty" json:"module,omitempty"`
	Modules             []string       `yaml:"modules,omitempty" json:"modules,omitempty"`
	Owner               string         `yaml:"owner,omitempty" json:"owner,omitempty"`
	Contributors        []string       `yaml:"contributors,omitempty" json:"contributors,omitempty"`
	Runtime             RuntimeMode    `yaml:"runtime,omitempty" json:"runtime,omitempty"`
	RuntimeExemptReason string         `yaml:"runtime_exempt_reason,omitempty" json:"runtime_exempt_reason,omitempty"`
	Compact             bool           `yaml:"compact,omitempty" json:"compact,omitempty"`
	OpenQuestions       []string       `yaml:"open_questions,omitempty" json:"open_questions,omitempty"`
	CreatedAt           string         `yaml:"created_at,omitempty" json:"created_at,omitempty"`
	UpdatedAt           string         `yaml:"updated_at,omitempty" json:"updated_at,omitempty"`
	CompletedAt         string         `yaml:"completed_at,omitempty" json:"completed_at,omitempty"`
	Roadmap             string         `yaml:"roadmap,omitempty" json:"roadmap,omitempty"`
	SupersededBy        string         `yaml:"superseded_by,omitempty" json:"superseded_by,omitempty"`
	Tags                []string       `yaml:"tags,omitempty" json:"tags,omitempty"`

	// Derived filesystem / upstream revision fields (not persisted in README.md).
	DirPath        string `yaml:"-" json:"dir_path"`
	RelPath        string `yaml:"-" json:"rel_path"`
	ReqRevision    int    `yaml:"-" json:"req_revision,omitempty"`
	DesignRevision int    `yaml:"-" json:"design_revision,omitempty"`
	Body           string `yaml:"-" json:"-"`
}

// EffectiveRuntime returns the runtime classification ("external" by default).
func (p *Proposal) EffectiveRuntime() RuntimeMode {
	if p.Runtime == RuntimeInternal {
		return RuntimeInternal
	}
	return RuntimeExternal
}

// PrimaryModule returns the primary module label for display and grouping.
func (p *Proposal) PrimaryModule() string {
	if p.Module != "" {
		return p.Module
	}
	if len(p.Modules) > 0 {
		return p.Modules[0]
	}
	return "(unassigned)"
}

// AllModules returns all module labels associated with the proposal.
func (p *Proposal) AllModules() []string {
	seen := map[string]bool{}
	var out []string
	if p.Module != "" {
		seen[p.Module] = true
		out = append(out, p.Module)
	}
	for _, m := range p.Modules {
		if m != "" && !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		out = append(out, "(unassigned)")
	}
	return out
}

// IsActive returns true when the proposal is actively scheduled by default.
func (p *Proposal) IsActive() bool {
	return p.Status == "" || p.Status == ProposalActive
}

// TicketsDir returns the directory holding executable ticket files (preferring
// v6 tickets/ over legacy issues/).
func (p *Proposal) TicketsDir() string {
	tdir := filepath.Join(p.DirPath, "tickets")
	if info, err := os.Stat(tdir); err == nil && info.IsDir() {
		return tdir
	}
	idir := filepath.Join(p.DirPath, "issues")
	if info, err := os.Stat(idir); err == nil && info.IsDir() {
		return idir
	}
	return tdir
}

var (
	yearDirRe  = regexp.MustCompile(`^\d{4}$`)
	monthDirRe = regexp.MustCompile(`^\d{2}$`)
)

// DiscoverProposals finds all proposals under proposalsRoot. It supports the
// canonical immutable layout `<YYYY>/<MM>/<slug>/` as well as flat `<slug>/`
// directories (e.g. compact test fixtures or unmigrated dirs).
func DiscoverProposals(proposalsRoot string) ([]*Proposal, error) {
	info, err := os.Stat(proposalsRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("proposals root is not a directory: %s", proposalsRoot)
	}

	var proposals []*Proposal
	seen := map[string]bool{}

	addDir := func(dir, rel string) error {
		abs := filepath.Clean(dir)
		if seen[abs] {
			return nil
		}
		seen[abs] = true
		p, err := LoadProposalDir(abs, filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		proposals = append(proposals, p)
		return nil
	}

	// If proposalsRoot itself is a single proposal dir (has tickets/ or issues/ or README with frontmatter).
	if looksLikeProposalDir(proposalsRoot) {
		if err := addDir(proposalsRoot, filepath.Base(proposalsRoot)); err != nil {
			return nil, err
		}
		return proposals, nil
	}

	entries, err := os.ReadDir(proposalsRoot)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if name == "closed" || strings.HasPrefix(name, ".") {
			continue
		}
		child := filepath.Join(proposalsRoot, name)
		if yearDirRe.MatchString(name) && !looksLikeProposalDir(child) {
			months, err := os.ReadDir(child)
			if err != nil {
				continue
			}
			for _, me := range months {
				if !me.IsDir() || !monthDirRe.MatchString(me.Name()) {
					continue
				}
				monthPath := filepath.Join(child, me.Name())
				slugs, err := os.ReadDir(monthPath)
				if err != nil {
					continue
				}
				for _, se := range slugs {
					if !se.IsDir() || strings.HasPrefix(se.Name(), ".") {
						continue
					}
					rel := filepath.Join(name, me.Name(), se.Name())
					if err := addDir(filepath.Join(monthPath, se.Name()), rel); err != nil {
						return nil, err
					}
				}
			}
			continue
		}
		if err := addDir(child, name); err != nil {
			return nil, err
		}
	}

	sort.Slice(proposals, func(i, j int) bool {
		if proposals[i].CreatedAt != proposals[j].CreatedAt {
			return proposals[i].CreatedAt > proposals[j].CreatedAt
		}
		return proposals[i].ID < proposals[j].ID
	})
	return proposals, nil
}

func looksLikeProposalDir(dir string) bool {
	for _, sub := range []string{"tickets", "issues"} {
		if info, err := os.Stat(filepath.Join(dir, sub)); err == nil && info.IsDir() {
			return true
		}
	}
	readme := filepath.Join(dir, "README.md")
	if data, err := os.ReadFile(readme); err == nil {
		if _, _, ok := splitFrontmatter(data); ok {
			return true
		}
	}
	for _, doc := range []string{"requirements.md", "design.md"} {
		if info, err := os.Stat(filepath.Join(dir, doc)); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

// LoadProposalDir reads a single proposal directory's metadata and doc revisions.
func LoadProposalDir(dirPath, relPath string) (*Proposal, error) {
	slug := filepath.Base(dirPath)
	relSlash := filepath.ToSlash(strings.Trim(relPath, "/"))
	if relSlash == "" || relSlash == "." {
		relSlash = slug
	}

	p := &Proposal{
		ID:      relSlash,
		Slug:    slug,
		DirPath: dirPath,
		RelPath: relSlash,
		Status:  ProposalActive,
		Runtime: RuntimeExternal,
	}

	readmePath := filepath.Join(dirPath, "README.md")
	if data, err := os.ReadFile(readmePath); err == nil {
		fm, body, ok := splitFrontmatter(data)
		p.Body = strings.TrimSpace(string(body))
		if ok {
			if err := yaml.Unmarshal(fm, p); err != nil {
				return nil, fmt.Errorf("parse proposal README %s: %w", readmePath, err)
			}
			if p.ID == "" {
				p.ID = relSlash
			}
			if p.Slug == "" {
				p.Slug = slug
			}
			if p.Status == "" {
				p.Status = ProposalActive
			}
			if p.Runtime == "" {
				p.Runtime = RuntimeExternal
			}
		} else {
			// Fall back to first markdown heading as title.
			for _, line := range strings.Split(string(data), "\n") {
				t := strings.TrimSpace(line)
				if strings.HasPrefix(t, "# ") {
					p.Title = strings.TrimSpace(strings.TrimPrefix(t, "# "))
					break
				}
			}
		}
	}

	p.ReqRevision = readDocRevision(filepath.Join(dirPath, "requirements.md"))
	p.DesignRevision = readDocRevision(filepath.Join(dirPath, "design.md"))
	return p, nil
}

func readDocRevision(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	fm, _, ok := splitFrontmatter(data)
	if !ok {
		return 0
	}
	var doc struct {
		Revision  int `yaml:"revision"`
		FlowForge struct {
			Revision int `yaml:"revision"`
		} `yaml:"flowforge"`
	}
	if err := yaml.Unmarshal(fm, &doc); err != nil {
		return 0
	}
	if doc.Revision > 0 {
		return doc.Revision
	}
	return doc.FlowForge.Revision
}

// SaveProposalMetadata writes p's YAML frontmatter to README.md while preserving its body.
func SaveProposalMetadata(p *Proposal) error {
	if err := os.MkdirAll(p.DirPath, 0o755); err != nil {
		return err
	}
	readmePath := filepath.Join(p.DirPath, "README.md")
	body := p.Body
	if body == "" {
		if existing, err := os.ReadFile(readmePath); err == nil {
			if _, b, ok := splitFrontmatter(existing); ok {
				body = strings.TrimSpace(string(b))
			} else {
				body = strings.TrimSpace(string(existing))
			}
		}
	}
	if body == "" {
		title := p.Title
		if title == "" {
			title = p.Slug
		}
		body = fmt.Sprintf("# %s\n\n## Summary\n\nDescribe the goal and observable outcome of this proposal.\n", title)
	}

	fmBytes, err := yaml.Marshal(p)
	if err != nil {
		return fmt.Errorf("marshal proposal metadata: %w", err)
	}
	content := "---\n" + string(fmBytes) + "---\n\n" + strings.TrimSpace(body) + "\n"
	return os.WriteFile(readmePath, []byte(content), 0o644)
}

// ResolveProposal finds a proposal by ID, relative path, or unique slug.
func ResolveProposal(proposals []*Proposal, query string) (*Proposal, error) {
	q := strings.Trim(filepath.ToSlash(strings.TrimSpace(query)), "/")
	if q == "" {
		return nil, fmt.Errorf("proposal selector is required")
	}
	for _, p := range proposals {
		if p.ID == q || p.RelPath == q {
			return p, nil
		}
	}
	var matches []*Proposal
	for _, p := range proposals {
		if p.Slug == q || filepath.Base(p.DirPath) == q {
			matches = append(matches, p)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		var ids []string
		for _, m := range matches {
			ids = append(ids, m.ID)
		}
		return nil, fmt.Errorf("ambiguous proposal %q matches: %s", query, strings.Join(ids, ", "))
	}
	return nil, fmt.Errorf("proposal not found: %s", query)
}

// RenderProposalsIndex generates the read-only multi-view INDEX.md content.
func RenderProposalsIndex(proposals []*Proposal, ticketsByProposal map[string][]*Issue) string {
	var b strings.Builder
	b.WriteString("# Proposals Index\n\n")
	b.WriteString("> Auto-generated by `flowforge proposal index`. Do not edit manually.\n\n")

	ticketProgress := func(p *Proposal) string {
		ts := ticketsByProposal[p.ID]
		if len(ts) == 0 {
			ts = ticketsByProposal[p.RelPath]
		}
		done := 0
		for _, t := range ts {
			if t.Status.IsTerminal() {
				done++
			}
		}
		return fmt.Sprintf("%d/%d", done, len(ts))
	}

	writeTable := func(list []*Proposal) {
		if len(list) == 0 {
			b.WriteString("_None._\n\n")
			return
		}
		b.WriteString("| ID | Title | Status | Phase | Module | Owner | Tickets | Updated |\n")
		b.WriteString("|---|---|---|---|---|---|---|---|\n")
		for _, p := range list {
			title := p.Title
			if title == "" {
				title = p.Slug
			}
			owner := p.Owner
			if owner == "" {
				owner = "-"
			}
			phase := string(p.Phase)
			if phase == "" {
				phase = "-"
			}
			updated := p.UpdatedAt
			if updated == "" {
				updated = p.CreatedAt
			}
			if updated == "" {
				updated = "-"
			}
			fmt.Fprintf(&b, "| [%s](./%s/README.md) | %s | `%s` | `%s` | %s | %s | %s | %s |\n",
				p.ID, p.RelPath, escapePipe(title), p.Status, phase, p.PrimaryModule(), owner, ticketProgress(p), updated)
		}
		b.WriteString("\n")
	}

	var active, historical []*Proposal
	byModule := map[string][]*Proposal{}
	byOwner := map[string][]*Proposal{}

	for _, p := range proposals {
		if p.IsActive() || p.Status == ProposalDraft || p.Status == ProposalPaused {
			active = append(active, p)
		} else {
			historical = append(historical, p)
		}
		for _, m := range p.AllModules() {
			byModule[m] = append(byModule[m], p)
		}
		owner := p.Owner
		if owner == "" {
			owner = "(unassigned)"
		}
		byOwner[owner] = append(byOwner[owner], p)
	}

	b.WriteString("## Active & Open Proposals\n\n")
	writeTable(active)

	b.WriteString("## By Module\n\n")
	var mods []string
	for m := range byModule {
		mods = append(mods, m)
	}
	sort.Strings(mods)
	for _, m := range mods {
		fmt.Fprintf(&b, "### %s\n\n", m)
		for _, p := range byModule[m] {
			fmt.Fprintf(&b, "- [%s](./%s/README.md) — `%s` (%s)\n", p.ID, p.RelPath, p.Status, ticketProgress(p))
		}
		b.WriteString("\n")
	}

	b.WriteString("## By Owner\n\n")
	var owners []string
	for o := range byOwner {
		owners = append(owners, o)
	}
	sort.Strings(owners)
	for _, o := range owners {
		fmt.Fprintf(&b, "### %s\n\n", o)
		for _, p := range byOwner[o] {
			fmt.Fprintf(&b, "- [%s](./%s/README.md) — `%s` [%s]\n", p.ID, p.RelPath, p.Status, p.PrimaryModule())
		}
		b.WriteString("\n")
	}

	b.WriteString("## Completed & Historical\n\n")
	writeTable(historical)

	return b.String()
}

func escapePipe(s string) string {
	return strings.ReplaceAll(s, "|", "\\|")
}
