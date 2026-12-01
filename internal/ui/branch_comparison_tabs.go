package ui

func (s *branchComparisonDialog) isTreeComparison() bool {
	return s.mode == "working" || s.mode == branchFilesMode
}

func comparisonTabTitle(s *branchComparisonDialog) string {
	switch s.mode {
	case "working":
		return "Changes Between " + displayBranch(s.label) + " and Current Working Tree"
	case branchFilesMode:
		return "Changes Between " + s.label + " and " + s.rightLabel
	}
	return "Compare: " + s.label + " and " + s.rightLabel
}

func (s *branchComparisonDialog) secondComparisonRef() string {
	if s.rightRef != "" {
		return s.rightRef
	}
	if s.mode == "working" {
		return s.rightLabel
	}
	if s.rightLabel != "" && s.rightLabel != "Detached HEAD" {
		return "refs/heads/" + s.rightLabel
	}
	if s.comparison.Right != "" {
		return s.comparison.Right
	}
	return s.snapshot.Head
}

func (r *repoView) openComparisonTabIndex(s *branchComparisonDialog) int {
	for i, entry := range r.tabs {
		if other := entry.comparison; other != nil && other.mode == s.mode && other.ref == s.ref && other.secondComparisonRef() == s.secondComparisonRef() {
			return i
		}
	}
	return -1
}

// Dialog comparisons and editor comparisons have separate owners. Commands
// from either log carry the owning tab ID rather than relying on active state.
func (a *Workspace) comparisonTarget(t commandTarget) *branchComparisonDialog {
	if t.tabID != "" {
		if i := a.repo().tabIndex(t.tabID); i >= 0 {
			return a.repo().tabs[i].comparison
		}
		return nil
	}
	if a.branchComparison != nil {
		return a.branchComparison
	}
	r := a.repo()
	if len(r.tabs) > 0 {
		return r.tabs[r.active].comparison
	}
	return nil
}

func (a *Workspace) comparisonAlive(s *branchComparisonDialog) bool {
	if a.Model.Active().Repository.Root != s.root {
		return false
	}
	if s.tabID == "" {
		return a.branchComparison == s
	}
	for _, entry := range a.repo().tabs {
		if entry.comparison == s {
			return true
		}
	}
	return false
}

func stopComparisonReads(s *branchComparisonDialog) {
	stopRead(&s.diffRequest)
	if s.request != nil {
		stopRead(&s.request)
		s.message = "Query cancelled. Reload to retry."
	}
	for _, side := range s.sides {
		if side == nil {
			continue
		}
		if side.request != nil {
			stopRead(&side.request)
			side.message = "Commit query cancelled."
		}
		if side.details != nil {
			stopRead(&side.details)
			side.detailMessage = "Query cancelled. Select the commit again to retry."
		}
	}
}

func (a *Workspace) stopComparisonTabReads() {
	for i := range a.repos {
		for _, entry := range a.repos[i].tabs {
			if entry.comparison != nil {
				stopComparisonReads(entry.comparison)
			}
		}
	}
}
