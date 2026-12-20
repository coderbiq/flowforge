package tracker

import "sort"

// BuildGraph constructs an IssueGraph from a slice of issues.
func BuildGraph(issues []*Issue) *IssueGraph {
	g := &IssueGraph{
		Issues: make(map[string]*Issue),
		Edges:  make(map[string]map[string]bool),
	}

	for _, issue := range issues {
		key := issueKey(issue)
		g.Issues[key] = issue
		if _, exists := g.Edges[key]; !exists {
			g.Edges[key] = make(map[string]bool)
		}
		for _, b := range issue.BlockedBy {
			blockerKey := resolveKey(b, issue.Feature, issues)
			g.Edges[key][blockerKey] = true
		}
	}
	return g
}

func issueKey(issue *Issue) string {
	if issue.Feature != "" {
		return issue.Feature + "/" + issue.ID
	}
	return issue.ID
}

func resolveKey(id string, feature string, allIssues []*Issue) string {
	for _, issue := range allIssues {
		if issue.Feature == feature && issue.ID == id {
			if feature != "" {
				return feature + "/" + id
			}
			return id
		}
	}
	for _, issue := range allIssues {
		if issue.ID == id {
			if issue.Feature != "" {
				return issue.Feature + "/" + id
			}
			return issue.ID
		}
	}
	if feature != "" {
		return feature + "/" + id
	}
	return id
}

// CheckDependencies validates the graph for cycles, dangling references, and self-dependencies.
func (g *IssueGraph) CheckDependencies() CheckResult {
	res := CheckResult{
		Cycles:      [][]string{},
		Dangling:    []Dangling{},
		SelfBlocked: []string{},
	}

	for u, blockers := range g.Edges {
		for v := range blockers {
			if u == v {
				res.SelfBlocked = append(res.SelfBlocked, u)
			}
			if _, exists := g.Issues[v]; !exists {
				res.Dangling = append(res.Dangling, Dangling{
					IssueID:   u,
					BlockerID: v,
				})
			}
		}
	}

	// Tarjan's SCC for cycle detection.
	index := 0
	indices := make(map[string]int)
	lowlink := make(map[string]int)
	onStack := make(map[string]bool)
	var stack []string

	var strongConnect func(v string)
	strongConnect = func(v string) {
		indices[v] = index
		lowlink[v] = index
		index++
		stack = append(stack, v)
		onStack[v] = true

		for w := range g.Edges[v] {
			if _, exists := g.Issues[w]; !exists {
				continue
			}
			if _, visited := indices[w]; !visited {
				strongConnect(w)
				if lowlink[w] < lowlink[v] {
					lowlink[v] = lowlink[w]
				}
			} else if onStack[w] {
				if indices[w] < lowlink[v] {
					lowlink[v] = indices[w]
				}
			}
		}

		if lowlink[v] == indices[v] {
			var scc []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				scc = append(scc, w)
				if w == v {
					break
				}
			}
			if len(scc) > 1 {
				res.HasCycles = true
				res.Cycles = append(res.Cycles, scc)
			}
		}
	}

	for u := range g.Issues {
		if _, visited := indices[u]; !visited {
			strongConnect(u)
		}
	}
	return res
}

// ComputeFrontier classifies non-terminal tickets into scheduling queues.
func (g *IssueGraph) ComputeFrontier() FrontierResult {
	res := FrontierResult{
		Ready:           []*Issue{},
		InProgress:      []*Issue{},
		PendingVerify:   []*Issue{},
		NeedsRepair:     []*Issue{},
		Draft:           []*Issue{},
		UpstreamChanged: []*Issue{},
		Blocked:         []BlockedInfo{},
	}

	for key, issue := range g.Issues {
		st := NormalizeStatus(issue.Status)
		if st.IsTerminal() {
			continue
		}
		if issue.UpstreamChanged {
			res.UpstreamChanged = append(res.UpstreamChanged, issue)
			continue
		}
		switch st {
		case StatusDraft:
			res.Draft = append(res.Draft, issue)
			continue
		case StatusInProgress, StatusVerifying:
			res.InProgress = append(res.InProgress, issue)
			continue
		case StatusPendingVerify:
			res.PendingVerify = append(res.PendingVerify, issue)
			continue
		case StatusNeedsRepair:
			res.NeedsRepair = append(res.NeedsRepair, issue)
			continue
		case StatusBlocked:
			res.Blocked = append(res.Blocked, BlockedInfo{
				Issue:     issue,
				WaitingOn: blockedReasonSlice(issue),
			})
			continue
		}

		if !st.IsExecutable() {
			continue
		}

		var waitingOn []string
		for blockerKey := range g.Edges[key] {
			blocker, exists := g.Issues[blockerKey]
			if !exists || !blocker.Status.IsTerminal() {
				blockerID := blockerKey
				if blocker != nil {
					blockerID = blocker.ID
				}
				waitingOn = append(waitingOn, blockerID)
			}
		}

		if len(waitingOn) == 0 {
			res.Ready = append(res.Ready, issue)
		} else {
			sort.Strings(waitingOn)
			res.Blocked = append(res.Blocked, BlockedInfo{
				Issue:     issue,
				WaitingOn: waitingOn,
			})
		}
	}

	sortIssues := func(list []*Issue) {
		sort.Slice(list, func(i, j int) bool {
			if list[i].Feature != list[j].Feature {
				return list[i].Feature < list[j].Feature
			}
			return list[i].ID < list[j].ID
		})
	}
	sortIssues(res.Ready)
	sortIssues(res.InProgress)
	sortIssues(res.PendingVerify)
	sortIssues(res.NeedsRepair)
	sortIssues(res.Draft)
	sortIssues(res.UpstreamChanged)
	sort.Slice(res.Blocked, func(i, j int) bool {
		if res.Blocked[i].Issue.Feature != res.Blocked[j].Issue.Feature {
			return res.Blocked[i].Issue.Feature < res.Blocked[j].Issue.Feature
		}
		return res.Blocked[i].Issue.ID < res.Blocked[j].Issue.ID
	})
	return res
}

func blockedReasonSlice(issue *Issue) []string {
	if issue.BlockedReason != "" {
		return []string{issue.BlockedReason}
	}
	return []string{"blocked"}
}
