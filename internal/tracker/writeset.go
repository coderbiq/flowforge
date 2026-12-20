package tracker

import (
	"path"
	"strings"
)

// WriteSetOverlap describes a conflict between two concurrent tickets' write sets.
type WriteSetOverlap struct {
	Feature  string `json:"feature"`
	TicketA  string `json:"ticket_a"`
	TicketB  string `json:"ticket_b"`
	PatternA string `json:"pattern_a"`
	PatternB string `json:"pattern_b"`
}

// WriteSetsOverlap reports whether two write_set lists might touch the same file.
func WriteSetsOverlap(a, b []string) (bool, string, string) {
	for _, pa := range a {
		na := normalizePattern(pa)
		if na == "" {
			continue
		}
		for _, pb := range b {
			nb := normalizePattern(pb)
			if nb == "" {
				continue
			}
			if patternsOverlap(na, nb) {
				return true, pa, pb
			}
		}
	}
	return false, "", ""
}

// DetectWriteSetOverlaps finds pairwise overlaps among tickets in the same proposal.
func DetectWriteSetOverlaps(issues []*Issue) []WriteSetOverlap {
	var overlaps []WriteSetOverlap
	for i := 0; i < len(issues); i++ {
		a := issues[i]
		if len(a.WriteSet) == 0 {
			continue
		}
		for j := i + 1; j < len(issues); j++ {
			b := issues[j]
			if a.Feature != b.Feature || len(b.WriteSet) == 0 {
				continue
			}
			if ok, pa, pb := WriteSetsOverlap(a.WriteSet, b.WriteSet); ok {
				overlaps = append(overlaps, WriteSetOverlap{
					Feature:  a.Feature,
					TicketA:  a.ID,
					TicketB:  b.ID,
					PatternA: pa,
					PatternB: pb,
				})
			}
		}
	}
	return overlaps
}

func normalizePattern(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	p = strings.TrimPrefix(p, "/")
	return p
}

func hasGlobMeta(p string) bool {
	return strings.ContainsAny(p, "*?[")
}

func staticPrefix(p string) string {
	idx := strings.IndexAny(p, "*?[")
	if idx < 0 {
		return p
	}
	return p[:idx]
}

func isDirPattern(p string) bool {
	return strings.HasSuffix(p, "/") || strings.HasSuffix(p, "/**")
}

func dirBase(p string) string {
	p = strings.TrimSuffix(p, "/**")
	p = strings.TrimSuffix(p, "/")
	return p
}

func patternsOverlap(a, b string) bool {
	if a == b {
		return true
	}
	// If either is a directory/recursive glob, compare directory prefixes.
	if isDirPattern(a) && isDirPattern(b) {
		da, db := dirBase(a), dirBase(b)
		if da == "" || db == "" || da == "." || db == "." {
			return true
		}
		return da == db || strings.HasPrefix(da, db+"/") || strings.HasPrefix(db, da+"/")
	}
	if isDirPattern(a) {
		da := dirBase(a)
		if da == "" || da == "." {
			return true
		}
		bp := staticPrefix(b)
		return strings.HasPrefix(b, da+"/") || b == da || (hasGlobMeta(b) && (strings.HasPrefix(da, bp) || strings.HasPrefix(bp, da+"/")))
	}
	if isDirPattern(b) {
		return patternsOverlap(b, a)
	}
	// Exact vs glob.
	if !hasGlobMeta(a) && hasGlobMeta(b) {
		ok, _ := path.Match(b, a)
		return ok
	}
	if hasGlobMeta(a) && !hasGlobMeta(b) {
		ok, _ := path.Match(a, b)
		return ok
	}
	if hasGlobMeta(a) && hasGlobMeta(b) {
		// Conservative prefix check when both contain globs.
		dirA, dirB := path.Dir(staticPrefix(a)), path.Dir(staticPrefix(b))
		if dirA == dirB || strings.HasPrefix(dirA, dirB+"/") || strings.HasPrefix(dirB, dirA+"/") {
			return true
		}
	}
	return false
}
