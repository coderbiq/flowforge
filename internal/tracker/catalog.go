package tracker

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const DefaultMaxActiveTickets = 6

type ArtifactRole string

const (
	RoleUnknown     ArtifactRole = "unknown"
	RoleRequirement ArtifactRole = "requirement"
	RoleDesign      ArtifactRole = "design"
	RoleTicket      ArtifactRole = "ticket"
	RoleEvidence    ArtifactRole = "evidence"
	RoleResearch    ArtifactRole = "research"
	RoleProposal    ArtifactRole = "proposal"
)

type DiagnosticCode string
type DiagnosticSeverity string

const (
	SeverityWarning DiagnosticSeverity = "warning"
	SeverityGap     DiagnosticSeverity = "gap"
	SeverityBlocker DiagnosticSeverity = "blocker"

	DiagnosticInvalidFrontmatter      DiagnosticCode = "invalid-frontmatter"
	DiagnosticMissingRequiredField    DiagnosticCode = "missing-required-field"
	DiagnosticInvalidCapability       DiagnosticCode = "invalid-capability"
	DiagnosticUpstreamChanged         DiagnosticCode = "upstream-changed"
	DiagnosticStandardsUnchecked      DiagnosticCode = "standards-unchecked"
	DiagnosticExternalRuntimeMissing  DiagnosticCode = "external-runtime-missing-real-verify"
	DiagnosticDanglingRepairReference DiagnosticCode = "dangling-repair-reference"
	DiagnosticTicketBatchSprawl       DiagnosticCode = "ticket-batch-sprawl"
	DiagnosticWriteSetOverlap         DiagnosticCode = "writeset-overlap"
	DiagnosticRoadmapDeadLink         DiagnosticCode = "roadmap-dead-link"
)

// Options configures v6 catalog discovery and validation.
type Options struct {
	IncludeAllProposals   bool
	MaxActiveTickets      int
	RequireStandardsCheck bool
	ValidCapabilities     map[string]bool
	SkipRoadmapCheck      bool
}

type SourceLocation struct {
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
}

type Diagnostic struct {
	Code     DiagnosticCode     `json:"code"`
	Severity DiagnosticSeverity `json:"severity"`
	Artifact string             `json:"artifact"`
	Message  string             `json:"message"`
	Source   SourceLocation     `json:"source"`
}

type Artifact struct {
	Path       string       `json:"path"`
	Role       ArtifactRole `json:"role"`
	Feature    string       `json:"feature"`
	Executable bool         `json:"executable"`
	Ticket     *Issue       `json:"ticket,omitempty"`
}

type Catalog struct {
	Proposals   []*Proposal  `json:"proposals,omitempty"`
	Artifacts   []*Artifact  `json:"artifacts"`
	Tickets     []*Issue     `json:"tickets"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
}

func (c *Catalog) ExecutableTickets() []*Issue {
	return append([]*Issue(nil), c.Tickets...)
}

// DiscoverArtifacts scans root using default v6 options.
func DiscoverArtifacts(root string) (*Catalog, error) {
	return DiscoverArtifactsWithConfig(root, Options{})
}

// DiscoverArtifactsWithConfig discovers proposals, tickets, and runs the
// deterministic v6 catalog checks.
func DiscoverArtifactsWithConfig(root string, opts Options) (*Catalog, error) {
	cat := &Catalog{
		Proposals:   []*Proposal{},
		Artifacts:   []*Artifact{},
		Tickets:     []*Issue{},
		Diagnostics: []Diagnostic{},
	}

	maxActive := opts.MaxActiveTickets
	if maxActive <= 0 {
		maxActive = DefaultMaxActiveTickets
	}

	proposals, err := DiscoverProposals(root)
	if err != nil {
		return nil, err
	}
	cat.Proposals = proposals

	ticketsByProposal := map[string][]*Issue{}
	singleProposalMode := looksLikeProposalDir(root)

	for _, prop := range proposals {
		if !singleProposalMode && !opts.IncludeAllProposals && !prop.IsActive() {
			continue
		}
		tdir := prop.TicketsDir()
		entries, err := os.ReadDir(tdir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".md") {
				continue
			}
			fullPath := filepath.Join(tdir, e.Name())
			issue, err := ParseIssueFile(fullPath)
			if err != nil {
				cat.Diagnostics = append(cat.Diagnostics, Diagnostic{
					Code:     DiagnosticInvalidFrontmatter,
					Severity: SeverityBlocker,
					Artifact: fullPath,
					Message:  err.Error(),
					Source:   SourceLocation{Path: fullPath},
				})
				continue
			}
			issue.Feature = prop.ID
			issue.ProposalDir = prop.DirPath
			if issue.DesignRev > 0 && prop.DesignRevision > issue.DesignRev && !issue.Status.IsTerminal() {
				issue.UpstreamChanged = true
			}
			cat.Tickets = append(cat.Tickets, issue)
			cat.Artifacts = append(cat.Artifacts, &Artifact{
				Path:       fullPath,
				Role:       RoleTicket,
				Feature:    prop.ID,
				Executable: true,
				Ticket:     issue,
			})
			ticketsByProposal[prop.ID] = append(ticketsByProposal[prop.ID], issue)
		}
	}

	sort.Slice(cat.Tickets, func(i, j int) bool {
		if cat.Tickets[i].Feature != cat.Tickets[j].Feature {
			return cat.Tickets[i].Feature < cat.Tickets[j].Feature
		}
		return cat.Tickets[i].ID < cat.Tickets[j].ID
	})

	// Run deterministic per-ticket checks.
	for _, issue := range cat.Tickets {
		if issue.ID == "" || issue.Title == "" {
			cat.Diagnostics = append(cat.Diagnostics, Diagnostic{
				Code:     DiagnosticMissingRequiredField,
				Severity: SeverityGap,
				Artifact: issue.FilePath,
				Message:  fmt.Sprintf("ticket missing required id/title (id=%q, title=%q)", issue.ID, issue.Title),
				Source:   SourceLocation{Path: issue.FilePath},
			})
		}
		if issue.Status.IsTerminal() {
			continue
		}
		if issue.UpstreamChanged {
			cat.Diagnostics = append(cat.Diagnostics, Diagnostic{
				Code:     DiagnosticUpstreamChanged,
				Severity: SeverityBlocker,
				Artifact: issue.FilePath,
				Message:  fmt.Sprintf("design.md revision advanced past ticket design_rev=%d; triage before dispatch", issue.DesignRev),
				Source:   SourceLocation{Path: issue.FilePath},
			})
		}
		if len(opts.ValidCapabilities) > 0 && issue.Capability != "" {
			if !opts.ValidCapabilities[strings.ToLower(issue.Capability)] {
				cat.Diagnostics = append(cat.Diagnostics, Diagnostic{
					Code:     DiagnosticInvalidCapability,
					Severity: SeverityGap,
					Artifact: issue.FilePath,
					Message:  fmt.Sprintf("capability %q is not defined in routing config", issue.Capability),
					Source:   SourceLocation{Path: issue.FilePath},
				})
			}
		}
		if opts.RequireStandardsCheck && len(issue.WriteSet) > 0 && !issue.StandardsChecked {
			cat.Diagnostics = append(cat.Diagnostics, Diagnostic{
				Code:     DiagnosticStandardsUnchecked,
				Severity: SeverityWarning,
				Artifact: issue.FilePath,
				Message:  "ticket modifies files (write_set set) without standards_checked: true",
				Source:   SourceLocation{Path: issue.FilePath},
			})
		}
	}

	// Per-proposal checks: external runtime real verify & wave budget.
	for _, prop := range proposals {
		ts := ticketsByProposal[prop.ID]
		if len(ts) == 0 {
			continue
		}
		activeCount := 0
		hasRealVerify := false
		for _, t := range ts {
			st := NormalizeStatus(t.Status)
			if !st.IsTerminal() {
				activeCount++
			}
			if st != StatusCancelled && st != StatusSuperseded {
				env := t.EffectiveVerifyEnv()
				if env == "real-auto" || env == "local-physical" {
					hasRealVerify = true
				}
			}
		}
		if activeCount > maxActive {
			cat.Diagnostics = append(cat.Diagnostics, Diagnostic{
				Code:     DiagnosticTicketBatchSprawl,
				Severity: SeverityWarning,
				Artifact: prop.DirPath,
				Message:  fmt.Sprintf("proposal %s has %d active tickets (wave budget: %d)", prop.ID, activeCount, maxActive),
				Source:   SourceLocation{Path: filepath.Join(prop.DirPath, "README.md")},
			})
		}
		if prop.EffectiveRuntime() == RuntimeExternal && !hasRealVerify {
			cat.Diagnostics = append(cat.Diagnostics, Diagnostic{
				Code:     DiagnosticExternalRuntimeMissing,
				Severity: SeverityGap,
				Artifact: prop.DirPath,
				Message:  fmt.Sprintf("external-runtime proposal %s has no real-auto or local-physical verification ticket", prop.ID),
				Source:   SourceLocation{Path: filepath.Join(prop.DirPath, "README.md")},
			})
		}
	}

	// Repair provenance checks.
	cat.validateRepairReferences()

	// Ready write_set overlap warnings.
	graph := BuildGraph(cat.Tickets)
	frontier := graph.ComputeFrontier()
	for _, ov := range DetectWriteSetOverlaps(frontier.Ready) {
		cat.Diagnostics = append(cat.Diagnostics, Diagnostic{
			Code:     DiagnosticWriteSetOverlap,
			Severity: SeverityWarning,
			Artifact: ov.Feature,
			Message:  fmt.Sprintf("ready tickets %s and %s have overlapping write_set (%s vs %s); orchestrator will serialize them", ov.TicketA, ov.TicketB, ov.PatternA, ov.PatternB),
			Source:   SourceLocation{Path: ov.Feature},
		})
	}

	if !opts.SkipRoadmapCheck {
		cat.Diagnostics = append(cat.Diagnostics, discoverRoadmapDeadLinkDiagnostics(root)...)
	}

	return cat, nil
}

func (c *Catalog) validateRepairReferences() {
	byKey := make(map[string]*Issue, len(c.Tickets)*2)
	for _, t := range c.Tickets {
		byKey[issueKey(t)] = t
		if _, ok := byKey[t.ID]; !ok {
			byKey[t.ID] = t
		}
	}
	repairTargets := make(map[string]bool)
	for _, t := range c.Tickets {
		if t.RepairOf == "" {
			continue
		}
		target, ok := byKey[t.Feature+"/"+t.RepairOf]
		if !ok {
			target, ok = byKey[t.RepairOf]
		}
		if !ok {
			c.Diagnostics = append(c.Diagnostics, Diagnostic{
				Code:     DiagnosticDanglingRepairReference,
				Severity: SeverityBlocker,
				Artifact: t.FilePath,
				Message:  "repair_of references missing ticket " + t.RepairOf,
				Source:   SourceLocation{Path: t.FilePath},
			})
			continue
		}
		st := NormalizeStatus(t.Status)
		if st != StatusCancelled && st != StatusSuperseded {
			repairTargets[issueKey(target)] = true
		}
	}
	for _, t := range c.Tickets {
		if NormalizeStatus(t.Status) == StatusNeedsRepair && !repairTargets[issueKey(t)] {
			c.Diagnostics = append(c.Diagnostics, Diagnostic{
				Code:     DiagnosticDanglingRepairReference,
				Severity: SeverityBlocker,
				Artifact: t.FilePath,
				Message:  "ticket is needs_repair but no active repair ticket points to it",
				Source:   SourceLocation{Path: t.FilePath},
			})
		}
	}
}
