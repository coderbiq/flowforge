package orchestrator

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// ReviewVerdict is the structured outcome parsed from an independent Reviewer worker.
type ReviewVerdict struct {
	Verdict           string   `json:"verdict"` // "pass" | "block"
	DesignReturn      bool     `json:"design_return"`
	StandardsBlockers []string `json:"standards_blockers"`
	SpecBlockers      []string `json:"spec_blockers"`
	Deferred          []string `json:"deferred"`
	Summary           string   `json:"summary"`
}

// AllBlockers returns Standards and Spec blockers combined.
func (v *ReviewVerdict) AllBlockers() []string {
	var out []string
	for _, s := range v.StandardsBlockers {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, "[Standards] "+t)
		}
	}
	for _, s := range v.SpecBlockers {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, "[Spec] "+t)
		}
	}
	return out
}

var fencedJSONRe = regexp.MustCompile("(?s)```(?:json)?\\s*(\\{.*?\\})\\s*```")

// ParseReviewVerdict extracts and validates the reviewer's JSON verdict block.
// Fail-closed: malformed or missing JSON returns an error.
// On Round >= 2, any blocker tagged strictly as [Low] is automatically moved to Deferred.
func ParseReviewVerdict(raw string, round int) (*ReviewVerdict, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("empty review output")
	}

	var jsonBlob string
	matches := fencedJSONRe.FindAllStringSubmatch(trimmed, -1)
	if len(matches) > 0 {
		jsonBlob = matches[len(matches)-1][1]
	} else {
		start := strings.IndexByte(trimmed, '{')
		end := strings.LastIndexByte(trimmed, '}')
		if start < 0 || end <= start {
			return nil, fmt.Errorf("review output missing JSON verdict block")
		}
		jsonBlob = trimmed[start : end+1]
	}

	var v ReviewVerdict
	if err := json.Unmarshal([]byte(jsonBlob), &v); err != nil {
		return nil, fmt.Errorf("invalid review JSON verdict: %w", err)
	}
	v.Verdict = strings.ToLower(strings.TrimSpace(v.Verdict))
	if v.Verdict != "pass" && v.Verdict != "block" {
		return nil, fmt.Errorf("invalid review verdict %q (want pass or block)", v.Verdict)
	}

	// Enforce Round >= 2 anti-Goalpost-Moving lock for [Low] items.
	if round >= 2 {
		v.StandardsBlockers, v.Deferred = deferLowItems(v.StandardsBlockers, v.Deferred)
		v.SpecBlockers, v.Deferred = deferLowItems(v.SpecBlockers, v.Deferred)
		if !v.DesignReturn && len(v.StandardsBlockers) == 0 && len(v.SpecBlockers) == 0 {
			v.Verdict = "pass"
		}
	}
	return &v, nil
}

func deferLowItems(blockers, deferred []string) ([]string, []string) {
	var kept []string
	for _, b := range blockers {
		if strings.Contains(strings.ToLower(b), "[low]") {
			deferred = append(deferred, b)
		} else {
			kept = append(kept, b)
		}
	}
	return kept, deferred
}
