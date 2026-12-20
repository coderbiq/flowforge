package tracker

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	titleRegex      = regexp.MustCompile(`^#\s*(?:(\d+(?:-[a-zA-Z0-9]+)*)\s*[:：\-]\s*)?(.*)$`)
	statusRegex     = regexp.MustCompile(`(?i)^\*\*Status:\*\*\s*(.+)$`)
	typeRegex       = regexp.MustCompile(`(?i)^\*\*Type:\*\*\s*(.+)$`)
	blockedByRegex  = regexp.MustCompile(`(?i)^\*\*Blocked\s+by:\*\*\s*(.+)$`)
	repairOfRegex   = regexp.MustCompile(`(?i)^\*\*Repair\s+of:\*\*\s*(.+)$`)
	assigneeRegex   = regexp.MustCompile(`(?i)^\*\*Assignee:\*\*\s*(.+)$`)
	labelsRegex     = regexp.MustCompile(`(?i)^\*\*Labels:\*\*\s*(.+)$`)
	writeSetBullet  = regexp.MustCompile(`(?mi)^[ \t]*-[ \t]*Write[ \t]+set[ \t]*:[ \t]*(.+)$`)
	idPrefixRegex   = regexp.MustCompile(`^(\d+(?:-r\d+)?)(?:-(.*))?\.md$`)
)

// ticketFrontmatter represents the v6 YAML header of a ticket file.
type ticketFrontmatter struct {
	ID               string   `yaml:"id,omitempty"`
	Title            string   `yaml:"title,omitempty"`
	Status           string   `yaml:"status,omitempty"`
	Type             string   `yaml:"type,omitempty"`
	BlockedBy        []string `yaml:"blocked_by,omitempty"`
	Assignee         string   `yaml:"assignee,omitempty"`
	Labels           []string `yaml:"labels,omitempty"`
	Capability       string   `yaml:"capability,omitempty"`
	Mode             string   `yaml:"mode,omitempty"`
	VerifyEnv        string   `yaml:"verify_env,omitempty"`
	StandardsChecked bool     `yaml:"standards_checked,omitempty"`
	DesignRev        int      `yaml:"design_rev,omitempty"`
	TicketRev        int      `yaml:"ticket_rev,omitempty"`
	RepairOf         string   `yaml:"repair_of,omitempty"`
	RepairedBy       []string `yaml:"repaired_by,omitempty"`
	SupersededBy     string   `yaml:"superseded_by,omitempty"`
	BlockedReason    string   `yaml:"blocked_reason,omitempty"`
	WriteSet         []string `yaml:"write_set,omitempty"`
	ProtectedTests   []string `yaml:"protected_tests,omitempty"`
	VerifyCmd        []string `yaml:"verify_cmd,omitempty"`
	CommitSHA        string   `yaml:"commit_sha,omitempty"`
	VerifiedAt       string   `yaml:"verified_at,omitempty"`
}

// ParseIssueFile reads and parses a single ticket markdown file.
func ParseIssueFile(filePath string) (*Issue, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("read issue file: %w", err)
	}
	return parseIssueData(filePath, data)
}

func parseIssueData(filePath string, data []byte) (*Issue, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return nil, fmt.Errorf("stat issue file: %w", err)
	}

	baseName := filepath.Base(filePath)
	parentDir := filepath.Dir(filePath)
	parentBase := filepath.Base(parentDir)
	proposalDir := parentDir
	if parentBase == "tickets" || parentBase == "issues" {
		proposalDir = filepath.Dir(parentDir)
	}
	feature := deriveFeatureID(proposalDir)

	id := ""
	slug := strings.TrimSuffix(baseName, ".md")
	if m := idPrefixRegex.FindStringSubmatch(baseName); len(m) > 1 {
		id = m[1]
		if len(m) > 2 && m[2] != "" {
			slug = m[2]
		}
	}

	issue := &Issue{
		ID:          id,
		Slug:        slug,
		FilePath:    filePath,
		ProposalDir: proposalDir,
		Feature:     feature,
		Status:      StatusOpen,
		Type:        "ticket",
		BlockedBy:   []string{},
		Labels:      []string{},
		ModTime:     info.ModTime(),
	}

	fmRaw, body, hasFM := splitFrontmatter(data)
	var fm ticketFrontmatter
	var fmHasStatus, fmHasBlockedBy, fmHasRepairOf bool
	if hasFM {
		if err := yaml.Unmarshal(fmRaw, &fm); err == nil {
			var probe map[string]any
			_ = yaml.Unmarshal(fmRaw, &probe)
			_, fmHasStatus = probe["status"]
			_, fmHasBlockedBy = probe["blocked_by"]
			_, fmHasRepairOf = probe["repair_of"]
			if fm.ID != "" {
				issue.ID = fm.ID
			}
			if fm.Title != "" {
				issue.Title = fm.Title
			}
			if fmHasStatus {
				issue.Status = NormalizeStatus(Status(strings.ToLower(strings.TrimSpace(fm.Status))))
			}
			if fm.Type != "" {
				issue.Type = strings.ToLower(strings.TrimSpace(fm.Type))
			}
			if fmHasBlockedBy {
				for _, b := range fm.BlockedBy {
					if trimmed := strings.TrimSpace(b); trimmed != "" {
						issue.BlockedBy = append(issue.BlockedBy, trimmed)
					}
				}
			}
			issue.Assignee = strings.TrimSpace(fm.Assignee)
			issue.Labels = fm.Labels
			issue.Capability = strings.ToLower(strings.TrimSpace(fm.Capability))
			issue.Mode = strings.ToLower(strings.TrimSpace(fm.Mode))
			issue.VerifyEnv = strings.ToLower(strings.TrimSpace(fm.VerifyEnv))
			issue.StandardsChecked = fm.StandardsChecked
			issue.DesignRev = fm.DesignRev
			issue.TicketRev = fm.TicketRev
			issue.RepairOf = strings.TrimSpace(fm.RepairOf)
			issue.RepairedBy = fm.RepairedBy
			issue.SupersededBy = strings.TrimSpace(fm.SupersededBy)
			issue.BlockedReason = strings.TrimSpace(fm.BlockedReason)
			issue.WriteSet = cleanStringList(fm.WriteSet)
			issue.ProtectedTests = cleanStringList(fm.ProtectedTests)
			issue.VerifyCmd = cleanStringList(fm.VerifyCmd)
			issue.CommitSHA = strings.TrimSpace(fm.CommitSHA)
			issue.VerifiedAt = strings.TrimSpace(fm.VerifiedAt)
		}
	}

	scanner := bufio.NewScanner(bytes.NewReader(body))
	var bodyLines []string
	inHeader := true

	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		if inHeader {
			if strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "##") {
				if m := titleRegex.FindStringSubmatch(trimmed); len(m) > 0 {
					if m[1] != "" && issue.ID == "" {
						issue.ID = m[1]
					}
					if issue.Title == "" {
						issue.Title = strings.TrimSpace(m[2])
					}
				}
				continue
			}

			if m := statusRegex.FindStringSubmatch(trimmed); len(m) > 1 {
				if !fmHasStatus {
					issue.Status = NormalizeStatus(Status(strings.ToLower(strings.TrimSpace(m[1]))))
				}
				continue
			}

			if m := typeRegex.FindStringSubmatch(trimmed); len(m) > 1 {
				if fm.Type == "" {
					issue.Type = strings.ToLower(strings.TrimSpace(m[1]))
				}
				continue
			}

			if m := blockedByRegex.FindStringSubmatch(trimmed); len(m) > 1 {
				if !fmHasBlockedBy {
					raw := strings.TrimSpace(m[1])
					if raw != "" && !strings.EqualFold(raw, "none") {
						for _, p := range strings.Split(raw, ",") {
							if p = strings.TrimSpace(p); p != "" {
								issue.BlockedBy = append(issue.BlockedBy, p)
							}
						}
					}
				}
				continue
			}

			if m := repairOfRegex.FindStringSubmatch(trimmed); len(m) > 1 {
				if !fmHasRepairOf {
					raw := strings.TrimSpace(m[1])
					if raw != "" && !strings.EqualFold(raw, "none") {
						issue.RepairOf = raw
					}
				}
				continue
			}

			if m := assigneeRegex.FindStringSubmatch(trimmed); len(m) > 1 {
				if issue.Assignee == "" {
					issue.Assignee = strings.TrimSpace(m[1])
				}
				continue
			}

			if m := labelsRegex.FindStringSubmatch(trimmed); len(m) > 1 {
				if len(issue.Labels) == 0 {
					for _, p := range strings.Split(m[1], ",") {
						if p = strings.TrimSpace(p); p != "" {
							issue.Labels = append(issue.Labels, p)
						}
					}
				}
				continue
			}

			if trimmed != "" && !strings.HasPrefix(trimmed, "**") {
				inHeader = false
				bodyLines = append(bodyLines, line)
			}
		} else {
			bodyLines = append(bodyLines, line)
		}
	}

	issue.Body = strings.TrimSpace(strings.Join(bodyLines, "\n"))

	// Fall back to markdown `- Write set:` if YAML omitted write_set.
	if len(issue.WriteSet) == 0 {
		for _, m := range writeSetBullet.FindAllStringSubmatch(issue.Body, -1) {
			parts := strings.FieldsFunc(strings.ReplaceAll(m[1], "`", ""), func(r rune) bool {
				return r == ',' || r == ';' || r == '、' || r == '；'
			})
			for _, p := range parts {
				if trimmed := strings.TrimSpace(p); trimmed != "" {
					issue.WriteSet = append(issue.WriteSet, trimmed)
				}
			}
		}
	}

	if issue.BlockedBy == nil {
		issue.BlockedBy = []string{}
	}
	if issue.Labels == nil {
		issue.Labels = []string{}
	}
	return issue, nil
}

// deriveFeatureID computes a stable feature identifier from proposalDir.
// For `<...>/<YYYY>/<MM>/<slug>`, it returns `<YYYY>/<MM>/<slug>`; otherwise `<slug>`.
func deriveFeatureID(proposalDir string) string {
	clean := filepath.Clean(proposalDir)
	base := filepath.Base(clean)
	if base == "." || base == "/" {
		return ""
	}
	monthDir := filepath.Dir(clean)
	month := filepath.Base(monthDir)
	yearDir := filepath.Dir(monthDir)
	year := filepath.Base(yearDir)
	if yearDirRe.MatchString(year) && monthDirRe.MatchString(month) {
		return year + "/" + month + "/" + base
	}
	return base
}

func cleanStringList(in []string) []string {
	var out []string
	for _, s := range in {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// MutateTicketFrontmatter updates YAML frontmatter keys in a ticket file while
// keeping the Markdown body intact. If the file lacks frontmatter, one is added.
func MutateTicketFrontmatter(filePath string, mutate func(fm map[string]any)) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read ticket %s: %w", filePath, err)
	}
	fmRaw, body, ok := splitFrontmatter(data)
	fm := map[string]any{}
	if ok {
		if err := yaml.Unmarshal(fmRaw, &fm); err != nil {
			return fmt.Errorf("parse ticket frontmatter %s: %w", filePath, err)
		}
		if fm == nil {
			fm = map[string]any{}
		}
	}
	mutate(fm)

	outFM, err := yaml.Marshal(fm)
	if err != nil {
		return fmt.Errorf("marshal ticket frontmatter %s: %w", filePath, err)
	}

	bodyStr := strings.TrimLeft(string(body), "\r\n")
	// Keep legacy **Status:** line aligned if present right beneath the title.
	if statusVal, hasStatus := fm["status"]; hasStatus {
		if statusStr, ok := statusVal.(string); ok && statusStr != "" {
			bodyStr = syncLegacyStatusLine(bodyStr, statusStr)
		}
	}

	content := "---\n" + string(outFM) + "---\n\n" + strings.TrimRight(bodyStr, "\r\n") + "\n"
	return os.WriteFile(filePath, []byte(content), 0o644)
}

func syncLegacyStatusLine(body, status string) string {
	lines := strings.Split(body, "\n")
	limit := len(lines)
	if limit > 10 {
		limit = 10
	}
	for i := 0; i < limit; i++ {
		if statusRegex.MatchString(strings.TrimSpace(lines[i])) {
			lines[i] = "**Status:** " + status
			break
		}
	}
	return strings.Join(lines, "\n")
}

func splitFrontmatter(data []byte) (frontmatter, body []byte, ok bool) {
	normalized := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(normalized, []byte("---\n")) {
		return nil, data, false
	}
	rest := normalized[len("---\n"):]
	end := bytes.Index(rest, []byte("\n---\n"))
	delimiterLength := len("\n---\n")
	if end < 0 && bytes.HasSuffix(rest, []byte("\n---")) {
		end = len(rest) - len("\n---")
		delimiterLength = len("\n---")
	}
	if end < 0 {
		return nil, data, false
	}
	after := end + delimiterLength
	return rest[:end], rest[after:], true
}

// DiscoverIssues scans a root directory for all executable tickets.
func DiscoverIssues(root string) ([]*Issue, error) {
	catalog, err := DiscoverArtifacts(root)
	if err != nil {
		return nil, err
	}
	issues := catalog.ExecutableTickets()
	sort.Slice(issues, func(i, j int) bool {
		if issues[i].Feature != issues[j].Feature {
			return issues[i].Feature < issues[j].Feature
		}
		return issues[i].ID < issues[j].ID
	})
	return issues, nil
}
