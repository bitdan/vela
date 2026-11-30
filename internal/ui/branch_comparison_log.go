package ui

import (
	"context"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

const comparisonPageSize = 100

// Each direction owns its paging, selection, graph and detail request. Neither
// comparison log shares selection or pagination with the main repository log.
type comparisonSide struct {
	comparison                       domain.RevisionComparison
	commits                          []domain.Commit
	graph                            []graphRow
	files                            []domain.File
	list, fileList                   ui.ListState
	selected, file, parent           int
	revision, message, detailMessage string
	more, filesReady                 bool
	request, details                 *readRequest
	split, detailSplit               float32
	graphWidth                       float32
	draft                            domain.ComparisonLogFilter
	filterMessage                    string
	filterPopovers                   [comparisonFilterCount]bool
	view                             logViewOptions
	chosen                           ui.Selection[string]
	groups                           []domain.ComparisonChangeGroup
	fileSources                      []string
	groupOutline                     ui.OutlineState[int]
	groupRow                         int
	restoreFile, restoreSource       string
	closedGroups                     []string
	restore                          *application.ComparisonSideSnapshot
}

func (a *Workspace) startTwoWayComparison(s *branchComparisonDialog) {
	for i := range s.sides {
		comparison := s.comparison
		comparison.Filter = s.filters[i]
		if i == 1 {
			comparison.Left, comparison.Right = comparison.Right, comparison.Left
		}
		s.sides[i] = &comparisonSide{comparison: comparison, draft: comparison.Filter, selected: -1, file: -1, more: true, split: comparisonPaneSplit, detailSplit: comparisonPaneSplit}
		if s.restore != nil {
			a.prepareComparisonSideRestore(s.sides[i], s.restore.Sides[i])
		}
		a.loadComparisonSide(s, s.sides[i])
	}
	if s.split == 0 {
		s.split = 50
	}
}

func (a *Workspace) comparisonSideAlive(s *branchComparisonDialog, side *comparisonSide) bool {
	return a.comparisonAlive(s) && (s.sides[0] == side || s.sides[1] == side)
}

func comparisonPageError(commits []domain.Commit, offset int, page domain.CommitLogPage, invalidPage, invalidCommit string) string {
	if len(page.Commits) > comparisonPageSize || len(page.Commits) == 0 && page.HasMore || len(commits) != offset {
		return invalidPage
	}
	seen := make(map[string]bool, offset+len(page.Commits))
	for _, entry := range commits {
		seen[entry.Hash] = true
	}
	for _, entry := range page.Commits {
		if !fixedObjectID(entry.Hash) || seen[entry.Hash] {
			return invalidCommit
		}
		seen[entry.Hash] = true
	}
	return ""
}

func (a *Workspace) loadComparisonSide(s *branchComparisonDialog, side *comparisonSide) {
	if side.request != nil || !side.more {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	ctx = application.WithComparisonReadOwner(ctx, s.tabID, side == s.sides[1])
	request := &readRequest{cancel: cancel}
	side.request, side.message = request, ""
	offset := len(side.commits)
	a.ReadRepositoryComparisonCommits(ctx, s.root, side.comparison, offset, comparisonPageSize, func(page domain.CommitLogPage, err error) {
		if !a.comparisonSideAlive(s, side) || side.request != request {
			return
		}
		if err == nil {
			err = ctx.Err()
		}
		stopRead(&side.request)
		if err != nil {
			side.message = "Could not load commits · " + err.Error()
			return
		}
		if message := comparisonPageError(side.commits, offset, page, "Invalid comparison page", "Repeated or invalid comparison commit"); message != "" {
			side.message = message
			return
		}
		for i := range page.Commits {
			if page.Commits[i].Hash == side.comparison.Left {
				label := s.label
				if side == s.sides[1] {
					label = s.rightLabel
				}
				page.Commits[i].Refs = []string{label}
			}
		}
		side.commits = append(slices.Clone(side.commits), page.Commits...)
		domain.ReconnectCommitLog(side.commits)
		side.graph = buildGraph(side.commits)
		side.graphWidth = comparisonGraphWidth
		for _, entry := range side.commits {
			side.graphWidth = max(side.graphWidth, comparisonGraphWidth+float32(min(entry.Lane, lastGraphLane))*graphStep)
		}
		side.more = page.HasMore
		if side.restore != nil {
			a.continueComparisonSideRestore(s, side)
			return
		}
		if side.selected == -1 && len(side.commits) > 0 {
			side.selected = 0
			side.chosen.Add(side.commits[0].Hash)
			a.loadComparisonDetails(s, side, 0)
		}
	})
}

func (a *Workspace) loadComparisonDetails(s *branchComparisonDialog, side *comparisonSide, parent int) {
	if a.ReadRepositoryComparisonChanges != nil {
		a.loadComparisonSelectionDetails(s, side)
		return
	}
	stopRead(&side.details)
	side.files, side.filesReady, side.file, side.detailMessage = nil, false, -1, ""
	if side.selected < 0 || side.selected >= len(side.commits) {
		side.revision = ""
		return
	}
	entry := side.commits[side.selected]
	side.revision, side.parent = entry.Hash, parent
	if len(entry.ParentHashes) > 1 && parent == 0 {
		side.parent = 1
	}
	if a.ReadRepositoryRevisionChanges == nil {
		side.detailMessage = "Changed-file reader unavailable"
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	request := &readRequest{cancel: cancel}
	side.details = request
	a.ReadRepositoryRevisionChanges(ctx, s.root, entry.Hash, side.parent, func(files []domain.File, err error) {
		if !a.comparisonSideAlive(s, side) || side.details != request {
			return
		}
		if err == nil {
			err = ctx.Err()
		}
		stopRead(&side.details)
		if err != nil {
			side.detailMessage = "Could not read changed files · " + err.Error()
			return
		}
		if len(files) > 10000 {
			side.detailMessage = "Too many changed files"
			return
		}
		for _, file := range files {
			if !application.ValidProjectSearchPath(file.Path) || file.OldPath != "" && !application.ValidProjectSearchPath(file.OldPath) {
				side.detailMessage = "Invalid historical path"
				return
			}
		}
		side.files, side.filesReady = files, true
	})
}

func comparisonSideIndex(t commandTarget) int {
	if t.source == "1" {
		return 1
	}
	return 0
}

func (a *Workspace) twoWayComparisonDisabled(id commandID, t commandTarget) string {
	s := a.comparisonTarget(t)
	if id == reloadBranchComparison && s.rightRef != "" && a.ReadRepositoryBranchPair == nil {
		return "Branch comparison reader is unavailable"
	}
	if id == closeBranchComparison || id == reloadBranchComparison {
		return ""
	}
	if id == cancelBranchComparison {
		if s.request != nil {
			return ""
		}
		for _, side := range s.sides {
			if side != nil && (side.request != nil || side.details != nil) {
				return ""
			}
		}
		return "No query is running"
	}
	side := s.sides[comparisonSideIndex(t)]
	if !s.ready || side == nil {
		return "Wait for branch identities"
	}
	if id == applyComparisonFilters || id == clearComparisonFilters {
		return ""
	}
	if id == loadMoreComparisonCommits {
		if side.request != nil || !side.more {
			return "No more commits available"
		}
		return ""
	}
	if side.selected < 0 || side.selected >= len(side.commits) {
		return "Select a commit"
	}
	if id == selectComparisonCommit {
		return ""
	}
	if side.revision != side.commits[side.selected].Hash {
		return "Wait for commit selection"
	}
	if id == browseComparisonCommit {
		if side.chosen.Len() > 1 {
			return "Select a single commit to browse"
		}
		if a.ReadRepositoryRevisionTree == nil {
			return "Historical repository browser unavailable"
		}
		return ""
	}
	if id == comparisonParent {
		if len(side.commits[side.selected].ParentHashes) < 2 {
			return "Select a merge commit"
		}
		return ""
	}
	if side.details != nil || !side.filesReady {
		return "Select a loaded changed file"
	}
	if _, ok := comparisonDiffTarget(side, t); !ok {
		return "Select a loaded changed file"
	}
	if a.ReadRepositoryFile == nil {
		return "File reader unavailable"
	}
	return ""
}

func (a *Workspace) runTwoWayComparison(id commandID, t commandTarget) {
	s := a.comparisonTarget(t)
	switch id {
	case closeBranchComparison:
		a.closeTabs(closeTab, commandTarget{tabID: s.tabID})
		return
	case reloadBranchComparison:
		s.snapshot = a.Model.Active().Repository
		if s.rightRef == "" {
			s.rightLabel = s.snapshot.CurrentBranch
		}
		if i := a.repo().tabIndex(s.tabID); i >= 0 {
			a.repo().tabs[i].title = comparisonTabTitle(s)
		}
		a.loadBranchComparison(s)
		return
	case cancelBranchComparison:
		stopComparisonReads(s)
		return
	}
	side := s.sides[comparisonSideIndex(t)]
	switch id {
	case applyComparisonFilters, clearComparisonFilters:
		a.applyComparisonSideFilter(s, side, comparisonSideIndex(t), id == clearComparisonFilters)
	case loadMoreComparisonCommits:
		a.loadComparisonSide(s, side)
	case selectComparisonCommit:
		side.restore = nil
		side.restoreFile, side.restoreSource = "", ""
		a.loadComparisonDetails(s, side, 0)
	case comparisonParent:
		next := side.parent%len(side.commits[side.selected].ParentHashes) + 1
		a.loadComparisonDetails(s, side, next)
	case browseComparisonCommit:
		revision := side.revision
		a.openRevisionBrowser(revision)
	case openComparisonEntry:
		if target, ok := comparisonDiffTarget(side, t); ok {
			a.run(openDiff, target)
		}
	}
}
