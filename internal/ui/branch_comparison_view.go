package ui

import (
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

func (a *Workspace) twoWayComparisonView(c *ui.Context, p tokens, s *branchComparisonDialog) {
	ui.Column(c.Key(s.tabID)).Grow(1).FillWidth().Background(p.panel).Label("Branch Comparison workspace").Children(func() {
		if !s.ready {
			logToolbarRow(c).Children(func() {
				ui.Box(c).Grow(1)
				a.comparisonReadActions(c, commandTarget{tabID: s.tabID}, "")
			})
			if s.request != nil {
				ui.Text(c, "Reading branch identities…").Padding(gap)
			}
			if s.message != "" {
				ui.Text(c, s.message).Padding(gap).FillWidth().TextColor(p.theme.Danger)
			}
			return
		}
		ui.SplitVerticalPercent(c, &s.split,
			func() { a.comparisonSideView(c.Key("top"), p, s, 0) },
			func() { a.comparisonSideView(c.Key("bottom"), p, s, 1) },
		).SplitReset(50).Grow(1).FillWidth()
	})
}

func (a *Workspace) comparisonSideView(c *ui.Context, p tokens, s *branchComparisonDialog, index int) {
	side := s.sides[index]
	t := commandTarget{source: strconv.Itoa(index), tabID: s.tabID}
	left, right := s.label, s.rightLabel
	if index == 1 {
		left, right = right, left
	}
	ui.SplitPercent(c, &side.split, func() {
		ui.Column(c).Fill().Children(func() {
			logToolbarRow(c).Padding(0, gap).Label("Comparison toolbar " + left).Children(func() {
				a.comparisonFilterControls(c, p, side, t, left)
				ui.Box(c).Grow(1)
				a.comparisonReadActions(c, t, " "+left)
				view := logToolbarIcon(c, logViewIcon, "Comparison view options "+left).Tooltip("Log View Options")
				toolbarPopoverMenu(view, p, func(m *ui.Menu) {
					logColumnsMenu(m, &side.view)
				})
			})
			ui.Row(c).FillWidth().Height(comparisonDirectionHeight).Padding(0, gap).Gap(gap).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Commits that exist in "+left+" but don't exist in "+right).Grow(1).SingleLine().Ellipsis("…").
					FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
				if side.draft != side.comparison.Filter {
					ui.Text(c, "Unapplied filters").FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
				}
			})
			divider(c, p)
			if side.filterMessage != "" {
				ui.Text(c, side.filterMessage).FillWidth().Padding(0, gap).TextColor(p.theme.Danger)
			}
			a.comparisonCommitList(c, p, s, side, t, left, right)
		})
	}, func() {
		ui.SplitVerticalPercent(c, &side.detailSplit,
			func() { a.comparisonFilesPane(c, p, side, t, left) },
			func() { a.comparisonCommitDetails(c, p, s, side) },
		).SplitReset(comparisonPaneSplit).Fill()
	}).SplitReset(comparisonPaneSplit).Fill()
}

func (a *Workspace) comparisonReadActions(c *ui.Context, t commandTarget, suffix string) {
	a.comparisonIcon(c, reloadBranchComparison, refreshLog, "Reload", suffix, t)
	if a.branchComparisonDisabled(cancelBranchComparison, t) == "" {
		a.comparisonIcon(c, cancelBranchComparison, cancelBranchComparison, "Cancel Query", suffix, t)
	}
}

func (a *Workspace) comparisonIcon(c *ui.Context, id, icon commandID, title, suffix string, t commandTarget) {
	reason := a.disabledFor(id, t)
	tip := title
	if reason != "" {
		tip += " — " + reason
	}
	logToolbarIcon(c, icon, commandLabel(id)+suffix).Tooltip(tip).Disabled(reason != "").
		OnClick(func() { a.run(id, t) })
}

func (a *Workspace) comparisonCommitList(c *ui.Context, p tokens, s *branchComparisonDialog, side *comparisonSide, t commandTarget, left, right string) {
	count := len(side.commits)
	if side.message != "" {
		logToolbarRow(c).Padding(0, gap).Children(func() {
			ui.Text(c, side.message).Grow(1).SingleLine().Ellipsis("…").Tooltip(side.message).TextColor(p.theme.Danger)
			ui.Button(c, "Retry").Height(logActionSize).Label("Retry comparison commits " + left).
				OnClick(func() { a.run(loadMoreComparisonCommits, t) })
		})
	}
	if side.request != nil {
		ui.Text(c, "Reading commits…").Padding(0, gap).TextColor(p.theme.TextMuted)
	}
	side.list.Selected = &side.selected
	side.list.Selection = &side.chosen
	side.list.Key = func(i int) any { return side.commits[i].Hash }
	side.list.Label = func(i int) string { return side.commits[i].Subject }
	list := ui.List(c, &side.list, count, func(i int) {
		entry := side.commits[i]
		ui.Row(c).FillWidth().Height(rowHeight).Padding(0, gap).Gap(gap).AlignItems(ui.Center).
			Label("Comparison commit " + left + " " + entry.Hash).
			ContextMenu(func(m *ui.Menu) {
				a.menuNamed(m, browseComparisonCommit, t, "Browse Commit", "")
				a.menu(m, copyHash, commandTarget{source: entry.Hash})
			}).Children(func() { comparisonCommitRow(c, p, side, i) })
	}).Grow(1).FillWidth().Label("Comparison commits " + left)
	if count == 0 && side.request == nil && side.message == "" {
		list.Children(func() {
			text := right + " contains all commits from " + left
			if side.comparison.Filter != (domain.ComparisonLogFilter{}) {
				text = "No commits match the applied filters"
			}
			ui.Text(c, text).Padding(inset).TextColor(p.theme.TextMuted)
		})
	}
	if list.FocusWithin() {
		a.markShortcutScope(application.KeymapList)
	}
	if list.Changed() || list.Submitted() {
		a.pending = func() { a.run(selectComparisonCommit, t) }
	}
	// Visible and AtEnd describe the previous layout, which may predate an append.
	_, last := side.list.Visible()
	if count > 0 && last == count-1 && side.list.AtEnd() && side.more && side.request == nil && side.message == "" {
		if a.pending == nil {
			a.pending = func() {
				if a.comparisonSideAlive(s, side) && len(side.commits) == count && side.message == "" {
					a.run(loadMoreComparisonCommits, t)
				}
			}
		}
		// The next frame can show the request or schedule the other side.
		c.AnimationFrame()
	}
}

func comparisonCommitRow(c *ui.Context, p tokens, side *comparisonSide, i int) {
	entry := side.commits[i]
	ui.Box(c).Width(side.graphWidth).Shrink(0).FillHeight().
		Draw(func(painter *ui.Painter, box ui.Rect) { drawCommit(painter, box, p, entry, side.graph[i]) })
	ui.Text(c, entry.Subject).Grow(1).SingleLine().Ellipsis("…")
	for _, ref := range entry.Refs {
		ui.Text(c, ref).MaxWidth(logRefWidth).SingleLine().Ellipsis("…").FontSize(p.textSize(smallText)).TextColor(p.graph[0])
	}
	column := func(text string, width float32) {
		ui.Text(c, text).Width(width).SingleLine().Ellipsis("…").FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
	}
	if !side.view.hideAuthor {
		column(entry.Author, logAuthorWidth)
	}
	if !side.view.hideDate {
		date := entry.Date
		if !entry.Timestamp.IsZero() {
			date = formatLogTimestamp(entry.Timestamp, side.commits[0].Timestamp)
		}
		column(date, logDateWidth)
	}
	if side.view.showHash {
		column(entry.Hash[:8], logHashWidth)
	}
}

func (a *Workspace) comparisonFilesPane(c *ui.Context, p tokens, side *comparisonSide, t commandTarget, label string) {
	ui.Column(c).Fill().Children(func() {
		logToolbarRow(c).Label("Changed Files " + label).Children(func() {
			a.comparisonIcon(c, openComparisonEntry, previewDiff, "Show Diff", " "+label, t)
			a.comparisonIcon(c, browseComparisonCommit, browseComparisonCommit, "Browse Commit", " "+label, t)
			if a.ReadRepositoryComparisonChanges == nil && a.disabledFor(comparisonParent, t) == "" {
				ui.Button(c, fmt.Sprintf("Parent %d", side.parent)).Height(logActionSize).
					Tooltip("Next Parent").OnClick(func() { a.run(comparisonParent, t) })
			}
		})
		divider(c, p)
		if side.details != nil {
			ui.Text(c, "Reading changed files…").Padding(0, gap).TextColor(p.theme.TextMuted)
		}
		if side.detailMessage != "" {
			ui.Text(c, side.detailMessage).FillWidth().Padding(0, gap).TextColor(p.theme.Danger)
		}
		a.comparisonChangedFilesView(c, side, t, label)
	})
}

func (a *Workspace) comparisonCommitDetails(c *ui.Context, p tokens, s *branchComparisonDialog, side *comparisonSide) {
	ui.Scroll(c).Fill().KeepScrollbars(true).Children(func() {
		ui.Column(c).FillWidth().Padding(logToolbarGap, gap).Gap(logToolbarGap).Children(func() {
			if side.selected < 0 || side.selected >= len(side.commits) {
				ui.Text(c, "Select a commit").TextColor(p.theme.TextMuted)
				return
			}
			entry := side.commits[side.selected]
			if side.chosen.Len() > 1 {
				ui.Text(c, fmt.Sprintf("%d selected commits", side.chosen.Len())).Bold()
				ui.Text(c, "Continuous single-parent selections show net changes. Gaps and merges stay grouped by commit and parent.").FillWidth()
			}
			ui.Text(c, entry.Subject).FillWidth().Bold().Selectable()
			if entry.Body != "" {
				ui.Text(c, entry.Body).FillWidth().Selectable()
			}
			commitMetadata(c, p, entry, func() { a.run(copyHash, commandTarget{source: entry.Hash}) })
			commitReferenceLabels(c, p, entry.Refs, s.snapshot)
		})
	})
}
