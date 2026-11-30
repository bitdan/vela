package ui

import (
	"context"
	"fmt"
	"slices"
	"time"

	"crypto/rand"
	"github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

const (
	compareBranches           commandID = "branches.compare-pair"
	showBranchFilesDiff       commandID = "branches.show-files-diff"
	closeBranchComparison     commandID = "branches.close-comparison"
	reloadBranchComparison    commandID = "branches.reload-comparison"
	loadMoreComparisonCommits commandID = "branches.load-more-missing"
	cancelBranchComparison    commandID = "branches.cancel-comparison"
	openComparisonEntry       commandID = "branches.open-comparison-diff"
	browseComparisonCommit    commandID = "branches.browse-missing-commit"
	selectComparisonCommit    commandID = "branches.select-comparison-commit"
	comparisonParent          commandID = "branches.comparison-parent"
	applyComparisonFilters    commandID = "branches.apply-comparison-filters"
	clearComparisonFilters    commandID = "branches.clear-comparison-filters"
)

type branchComparisonDialog struct {
	open, ready, more                           bool
	root, ref, label, rightLabel, mode, message string
	rightRef                                    string
	snapshot                                    domain.Repository
	comparison                                  domain.RevisionComparison
	commits                                     []domain.Commit
	selected                                    int
	list                                        ui.ListState
	request                                     *readRequest
	diffRequest                                 *readRequest
	workingFiles                                folderOutline
	flatFiles                                   bool
	sides                                       [2]*comparisonSide
	split                                       float32
	tabID                                       string
	filters                                     [2]domain.ComparisonLogFilter
	restore                                     *application.ComparisonSnapshot
}

const branchFilesMode = "branch-files"

func isBranchPairEntry(id commandID) bool {
	return id == compareBranches || id == showBranchFilesDiff
}

func isBranchComparisonEntry(id commandID) bool {
	return id == branchDiff || id == compareCurrentBranch || id == missingBranchCommits || isBranchPairEntry(id)
}
func isBranchComparisonCommand(id commandID) bool {
	return isBranchComparisonEntry(id) || id == closeBranchComparison || id == reloadBranchComparison || id == loadMoreComparisonCommits || id == cancelBranchComparison || id == openComparisonEntry || id == browseComparisonCommit || id == selectComparisonCommit || id == comparisonParent || id == applyComparisonFilters || id == clearComparisonFilters
}
func (a *Workspace) closeBranchComparisonDialog() {
	if s := a.branchComparison; s != nil {
		stopRead(&s.request)
		for _, side := range s.sides {
			if side != nil {
				stopRead(&side.request)
				stopRead(&side.details)
			}
		}
		a.branchComparison = nil
	}
}

func (a *Workspace) branchComparisonDisabled(id commandID, t commandTarget) string {
	if isBranchPairEntry(id) {
		return a.branchPairDisabled(id, t.branchPair)
	}
	if isBranchComparisonEntry(id) {
		r := a.Model.Active().Repository
		if a.ReadRepositoryComparison == nil {
			return "Branch comparison reader is unavailable"
		}
		if a.repositoryRead != nil || a.repositoryWrite != "" || a.repositoryOperation != nil {
			return "Wait for the current repository operation"
		}
		if t.source == "" || r.Head == "" || r.IndexVersion == "" || operationRef(r, t.source) == "" {
			return "Select a committed local branch, remote branch or tag"
		}
		if (id == missingBranchCommits || id == compareCurrentBranch) && a.ReadRepositoryComparisonCommits == nil {
			return "Missing-commit reader is unavailable"
		}
		return ""
	}
	s := a.comparisonTarget(t)
	if s == nil {
		return "Open a branch comparison"
	}
	if s.mode == "committed" {
		return a.twoWayComparisonDisabled(id, t)
	}
	if s.isTreeComparison() {
		return a.treeComparisonDisabled(s, id, t)
	}
	if id == applyComparisonFilters || id == clearComparisonFilters || id == selectComparisonCommit || id == comparisonParent {
		return "Available in branch comparison tabs"
	}
	if id == closeBranchComparison || id == reloadBranchComparison {
		return ""
	}
	if id == cancelBranchComparison {
		if s.request == nil {
			return "No query is running"
		}
		return ""
	}
	if s.request != nil || !s.ready {
		return "Wait for the branch comparison"
	}
	if id == loadMoreComparisonCommits {
		if s.mode != "missing" || !s.more {
			return "All missing commits are loaded"
		}
		return ""
	}
	if s.selected < 0 || s.selected >= len(s.commits) {
		return "Select a missing commit"
	}
	if a.ReadRepositoryRevisionTree == nil {
		return "Historical repository browser unavailable"
	}
	return ""
}

func (a *Workspace) branchPairDisabled(id commandID, pair branchPair) string {
	repo := a.Model.Active().Repository
	first, second := domain.BranchRefName(pair.firstRef), domain.BranchRefName(pair.secondRef)
	if first == "" || second == "" {
		return "Select two branches"
	}
	if first == second || repo.Root != pair.root {
		return "Select branches from the same repository"
	}
	if repo.Root == "" || a.ReadRepositoryBranchPair == nil {
		return "Branch comparison reader is unavailable"
	}
	if a.repositoryRead != nil || a.repositoryWrite != "" || a.repositoryOperation != nil {
		return "Wait for the current repository operation"
	}
	if !fixedObjectID(repo.Refs[pair.firstRef]) || !fixedObjectID(repo.Refs[pair.secondRef]) {
		return "Select two committed branches in the current repository"
	}
	if id == compareBranches && a.ReadRepositoryComparisonCommits == nil {
		return "Missing-commit reader is unavailable"
	}
	return ""
}

func (a *Workspace) runBranchComparison(id commandID, t commandTarget) {
	if isBranchComparisonEntry(id) {
		a.closeBranchComparisonDialog()
		r := a.Model.Active().Repository
		mode := "committed"
		switch id {
		case branchDiff:
			mode = "working"
		case missingBranchCommits:
			mode = "missing"
		case showBranchFilesDiff:
			mode = branchFilesMode
		}
		s := &branchComparisonDialog{open: true, root: r.Root, ref: operationRef(r, t.source), label: t.source, rightLabel: r.CurrentBranch, mode: mode, snapshot: r, selected: -1}
		if isBranchPairEntry(id) {
			s.ref, s.rightRef = t.branchPair.firstRef, t.branchPair.secondRef
			s.label, s.rightLabel = domain.BranchRefName(s.ref), domain.BranchRefName(s.rightRef)
		}
		if mode != "missing" {
			s.tabID = "branch-compare:" + rand.Text()
			if s.isTreeComparison() {
				stopRead(&a.repositoryFileRead)
			}
			a.cancelSessionNavigation()
			view := a.repo()
			view.preview, view.mergeActive = nil, ""
			if i := view.openComparisonTabIndex(s); i >= 0 {
				// An explicit pair stays ordered on reload even when it reuses a
				// tab first opened through Compare with Current Branch.
				if s.rightRef != "" {
					view.tabs[i].comparison.rightRef = s.rightRef
				}
				view.active = i
				return
			}
			view.tabs = append(view.tabs, tab{id: s.tabID, title: comparisonTabTitle(s), comparison: s})
			view.active = len(view.tabs) - 1
		} else {
			a.branchComparison = s
		}
		a.loadBranchComparison(s)
		return
	}
	s := a.comparisonTarget(t)
	if s.mode == "committed" {
		a.runTwoWayComparison(id, t)
		return
	}
	if s.isTreeComparison() {
		a.runTreeComparison(s, id, t)
		return
	}
	switch id {
	case closeBranchComparison:
		a.closeBranchComparisonDialog()
	case reloadBranchComparison:
		a.loadBranchComparison(s)
	case cancelBranchComparison:
		stopRead(&s.request)
		s.message = "Query cancelled. Reload or load more to retry."
	case loadMoreComparisonCommits:
		a.loadComparisonCommits(s)
	case browseComparisonCommit:
		oid := s.commits[s.selected].Hash
		a.closeBranchComparisonDialog()
		a.run(showRepositoryRevision, commandTarget{source: oid})
	}
}

func (a *Workspace) loadBranchComparison(s *branchComparisonDialog) {
	stopRead(&s.request)
	stopRead(&s.diffRequest)
	s.ready = false
	s.more = false
	s.message = ""
	s.selected = -1
	s.commits = nil
	s.comparison = domain.RevisionComparison{}
	if s.mode == "committed" {
		for _, side := range s.sides {
			if side != nil {
				stopRead(&side.request)
				stopRead(&side.details)
			}
		}
		s.sides = [2]*comparisonSide{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	request := &readRequest{cancel: cancel}
	s.request = request
	done := func(result domain.RevisionComparison, err error) {
		if !a.comparisonAlive(s) || s.request != request {
			return
		}
		if err == nil {
			err = ctx.Err()
		}
		stopRead(&s.request)
		if err != nil {
			if s.mode == "working" {
				s.message = fmt.Sprintf("Could not load diff with %s: %v", displayBranch(s.label), err)
			} else {
				s.message = "Could not compare branches · " + err.Error()
			}
			return
		}
		if !fixedObjectID(result.Left) || s.mode != "working" && !fixedObjectID(result.Right) || len(result.Files) > 10000 {
			s.message = "Invalid branch comparison response"
			return
		}
		if s.mode == "working" && (result.Right != "" || len(result.WorktreeVersion) != 64 ||
			!fixedObjectID(result.WorktreeVersion) || result.WorktreeVersion != s.snapshot.WorktreeVersion) {
			s.message = "Invalid working tree comparison snapshot"
			return
		}
		s.comparison = result
		s.ready = true
		if s.mode == "committed" {
			a.startTwoWayComparison(s)
		}
		if s.mode == "missing" {
			s.more = true
			a.loadComparisonCommits(s)
		}
	}
	if s.rightRef != "" {
		a.ReadRepositoryBranchPair(ctx, s.snapshot, s.ref, s.rightRef, s.mode == branchFilesMode, done)
	} else {
		a.ReadRepositoryComparison(ctx, s.snapshot, s.ref, s.mode, done)
	}
}

func (a *Workspace) loadComparisonCommits(s *branchComparisonDialog) {
	if s.request != nil || !s.more {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	request := &readRequest{cancel: cancel}
	s.request = request
	s.message = ""
	offset := len(s.commits)
	a.ReadRepositoryComparisonCommits(ctx, s.root, s.comparison, offset, comparisonPageSize, func(page domain.CommitLogPage, err error) {
		if a.branchComparison != s || s.request != request || a.Model.Active().Repository.Root != s.root {
			return
		}
		if err == nil {
			err = ctx.Err()
		}
		stopRead(&s.request)
		if err != nil {
			s.message = "Could not read missing commits · " + err.Error()
			return
		}
		if message := comparisonPageError(s.commits, offset, page, "Invalid missing-commit page", "Repeated or invalid missing commit"); message != "" {
			s.message = message
			return
		}
		s.commits = append(slices.Clone(s.commits), page.Commits...)
		s.more = page.HasMore
	})
}

func (a *Workspace) branchComparisonView(c *ui.Context, p tokens) {
	s := a.branchComparison
	w, h := c.Size()
	ui.DialogBase(c, &s.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, .28))
		panel.Width(min(w-32, 920)).Height(min(h-32, 650)).Background(p.panel).Border(1, p.theme.Border).Radius(6).Label("Branch Comparison dialog").Column().Children(func() {
			heading(c, p, "Missing Commits", "")
			ui.Column(c).FillWidth().Padding(inset).Gap(gap).Children(func() {
				ui.Text(c, s.root).SingleLine().Ellipsis("…").FillWidth()
				ui.Text(c, "Commits in "+s.label+" missing from "+s.rightLabel).FillWidth()
				if s.ready {
					ui.Text(c, s.comparison.Left+" → "+s.comparison.Right).FillWidth().SingleLine().Ellipsis("…").TextColor(p.theme.TextMuted)
				}
				if s.request != nil {
					ui.Text(c, "Reading branch comparison…")
				}
				if s.message != "" {
					ui.Text(c, s.message).FillWidth().TextColor(p.theme.Danger)
				}
			})
			count := len(s.commits)
			s.list.Selected = &s.selected
			s.list.Key = func(i int) any { return s.commits[i].Hash }
			s.list.Label = func(i int) string { return s.commits[i].Subject }
			list := ui.List(c, &s.list, count, func(i int) {
				ui.Row(c).FillWidth().Height(rowHeight).Padding(0, gap).Gap(gap).AlignItems(ui.Center).Children(func() {
					entry := s.commits[i]
					ui.Text(c, entry.Hash[:min(10, len(entry.Hash))]).Width(88).TextColor(p.theme.TextMuted)
					ui.Text(c, entry.Subject).Grow(1).SingleLine().Ellipsis("…")
					ui.Text(c, entry.Author).Width(120).SingleLine().Ellipsis("…")
				})
			}).Grow(1).FillWidth().Label("Branch Comparison results")
			if count == 0 && s.ready && s.request == nil && s.message == "" {
				list.Children(func() {
					ui.Text(c, "No commits missing from the current branch").Padding(inset).TextColor(p.theme.TextMuted)
				})
			}
			if list.Submitted() {
				a.pending = func() { a.run(browseComparisonCommit, commandTarget{}) }
			}
			divider(c, p)
			ui.Row(c).FillWidth().Padding(inset).Gap(gap).Justify(ui.End).Children(func() {
				ui.Text(c, fmt.Sprintf("%d results loaded", count)).Grow(1)
				ui.Button(c, "Cancel Query").Label(commandLabel(cancelBranchComparison)).Disabled(a.branchComparisonDisabled(cancelBranchComparison, commandTarget{}) != "").OnClick(func() { a.run(cancelBranchComparison, commandTarget{}) })
				ui.Button(c, "Reload").OnClick(func() { a.run(reloadBranchComparison, commandTarget{}) })
				ui.Button(c, "Load More").Label(commandLabel(loadMoreComparisonCommits)).Disabled(a.branchComparisonDisabled(loadMoreComparisonCommits, commandTarget{}) != "").OnClick(func() { a.run(loadMoreComparisonCommits, commandTarget{}) })
				ui.Button(c, "Close").Label(commandLabel(closeBranchComparison)).OnClick(func() { a.run(closeBranchComparison, commandTarget{}) })
				ui.PrimaryButton(c, "Browse Commit").Label(commandLabel(browseComparisonCommit)).Disabled(a.branchComparisonDisabled(browseComparisonCommit, commandTarget{}) != "").OnClick(func() { a.run(browseComparisonCommit, commandTarget{}) })
			})
		})
	})
	if !s.open {
		a.closeBranchComparisonDialog()
	}
}
