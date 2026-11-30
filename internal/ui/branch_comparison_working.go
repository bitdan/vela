package ui

import (
	"path"

	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

func treeComparisonFile(s *branchComparisonDialog, t commandTarget) (domain.File, bool) {
	name := t.file.Path
	if name == "" && s.selected >= 0 && s.selected < s.workingFiles.Rows() {
		name = s.workingFiles.Item(s.selected)
	}
	return matchFile(s.comparison.Files, name)
}

func (a *Workspace) treeComparisonDisabled(s *branchComparisonDialog, id commandID, t commandTarget) string {
	repo := a.Model.Active().Repository
	switch id {
	case closeBranchComparison:
		return ""
	case cancelBranchComparison:
		if s.request == nil {
			return "No query is running"
		}
		return ""
	case reloadBranchComparison:
		if s.mode == branchFilesMode {
			return a.branchPairDisabled(showBranchFilesDiff, branchPair{root: s.root, firstRef: s.ref, secondRef: s.rightRef})
		}
		return a.branchComparisonDisabled(branchDiff, commandTarget{source: s.label})
	case openComparisonEntry:
		if s.request != nil || !s.ready {
			return "Wait for the branch comparison"
		}
		if s.mode == "working" && (repo.WorktreeVersion != s.comparison.WorktreeVersion || repo.Head != s.snapshot.Head || repo.IndexVersion != s.snapshot.IndexVersion) {
			return "Working tree comparison is out of date. Reload to compare again"
		}
		if _, ok := treeComparisonFile(s, t); !ok {
			return "Select a changed file"
		}
		if a.ReadRepositoryFile == nil {
			return "File reader unavailable"
		}
		return ""
	}
	return "Available in commit comparisons"
}

func (a *Workspace) runTreeComparison(s *branchComparisonDialog, id commandID, t commandTarget) {
	switch id {
	case closeBranchComparison:
		a.closeTabs(closeTab, commandTarget{tabID: s.tabID})
	case reloadBranchComparison:
		s.snapshot = a.Model.Active().Repository
		if s.mode == "working" {
			s.ref = operationRef(s.snapshot, s.label)
			s.rightLabel = s.snapshot.CurrentBranch
		}
		a.loadBranchComparison(s)
	case cancelBranchComparison:
		stopComparisonReads(s)
	case openComparisonEntry:
		file, _ := treeComparisonFile(s, t)
		a.run(openDiff, commandTarget{source: s.comparison.Source(), file: file, tabID: s.tabID})
	}
}

func treeComparisonPath(file domain.File, working bool) string {
	if file.Status == "R" && file.OldPath != "" {
		if working {
			return file.Path + " → " + file.OldPath
		}
		return file.OldPath + " → " + file.Path
	}
	return file.Path
}

func workingComparisonStatus(status string) string {
	switch status {
	case "A":
		return "D"
	case "D":
		return "A"
	}
	return status
}

func (a *Workspace) treeComparisonView(c *ui.Context, p tokens, s *branchComparisonDialog) {
	target := commandTarget{tabID: s.tabID}
	working := s.mode == "working"
	label, loading := "Branch File Comparison", "Reading branch differences…"
	if working {
		label, loading = "Working Tree Comparison", "Reading working tree differences…"
	}
	ui.Column(c.Key(s.tabID)).Grow(1).FillWidth().Background(p.panel).Label(label).Children(func() {
		if working {
			direction := "Difference between current working tree on " + s.rightLabel + " and files in " + displayBranch(s.label)
			ui.Text(c, direction).Height(comparisonDirectionHeight).FillWidth().Padding(0, gap).
				SingleLine().Ellipsis("…").Tooltip(direction).TextColor(p.theme.TextMuted)
		}
		logToolbarRow(c).Padding(0, gap).Label(label + " toolbar").Children(func() {
			if !working {
				a.comparisonIcon(c, reloadBranchComparison, refreshLog, "Refresh", "", target)
			}
			a.comparisonIcon(c, openComparisonEntry, previewDiff, "Show Diff", "", target)
			if !working {
				toolbarPopoverMenu(commitIcon(c, historicalViewIcon, "Group By").Tooltip("Group By"), p, func(m *ui.Menu) {
					logCheckInverted(m, "Directory", &s.flatFiles)
				})
			}
			ui.Box(c).Grow(1)
			if working {
				a.comparisonReadActions(c, target, "")
			} else if a.disabledFor(cancelBranchComparison, target) == "" {
				a.comparisonIcon(c, cancelBranchComparison, cancelBranchComparison, "Cancel Query", "", target)
			}
		})
		divider(c, p)
		if s.request != nil {
			ui.Text(c, loading).Padding(inset).TextColor(p.theme.TextMuted)
		}
		if s.message != "" {
			ui.Text(c, s.message).FillWidth().Padding(inset).TextColor(p.theme.Danger)
		}
		if s.ready && len(s.comparison.Files) == 0 {
			ui.Text(c, "No differences").Padding(inset).TextColor(p.theme.TextMuted)
		}
		a.treeComparisonFiles(c, p, s, working)
	})
}

func (a *Workspace) treeComparisonFiles(c *ui.Context, p tokens, s *branchComparisonDialog, working bool) {
	group := groupDirectory
	if s.flatFiles {
		group = groupRepository
	}
	outline := &s.workingFiles
	tree, byPath := outline.changes.get(s.snapshot, s.comparison.Files, group)
	roots := tree.roots
	label := "Branch File"
	if working {
		label = "Working Tree"
	} else if len(roots) == 1 {
		roots = tree.children[roots[0]]
	}
	outline.prepare(c, p, tree)
	outline.List.Selected = &s.selected
	outline.List.Label = func(index int) string {
		name := outline.Item(index)
		if folder, ok := tree.folders[name]; ok {
			return folder.name
		}
		return treeComparisonPath(byPath[name], working)
	}
	menu := func(m *ui.Menu, file domain.File) {
		if file.Path != "" {
			a.menuNamed(m, openComparisonEntry, commandTarget{tabID: s.tabID, file: file}, "Show Diff", "")
		}
	}
	list := ui.Outline(c, &outline.OutlineState, roots, func(item string) []string { return tree.children[item] }, func(item string) {
		row := ui.Row(c).Grow(1).Height(rowHeight).Gap(gap).AlignItems(ui.Center)
		if folder, ok := tree.folders[item]; ok {
			row.Children(func() {
				folderIcon(c, p, folder.kind)
				ui.Text(c, folder.name).SingleLine().Ellipsis("…")
			})
			return
		}
		file := byPath[item]
		text := treeComparisonPath(file, working)
		if !s.flatFiles && (file.OldPath == "" || path.Dir(file.Path) == path.Dir(file.OldPath)) {
			short := domain.File{Path: path.Base(file.Path), Status: file.Status}
			if file.OldPath != "" {
				short.OldPath = path.Base(file.OldPath)
			}
			text = treeComparisonPath(short, working)
		}
		status := file.Status
		if working {
			status = workingComparisonStatus(status)
		}
		row.Label(label + " change " + file.Path).Tooltip(treeComparisonPath(file, working)).
			ContextMenu(func(m *ui.Menu) { menu(m, file) }).Children(func() {
			fileIcon(c, p, file.Path, status)
			ui.Text(c, text).Grow(1).SingleLine().Ellipsis("…").TextColor(fileStatusColor(p, &a.Layout.VersionControl.Colors, status))
			ui.Text(c, status).Padding(0, inset).FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
		})
	}).Grow(1).FillWidth().Label(label + " changes").ContextMenu(func(m *ui.Menu) {
		file, _ := treeComparisonFile(s, commandTarget{})
		menu(m, file)
	})
	if list.Submitted() {
		a.pending = func() { a.run(openComparisonEntry, commandTarget{tabID: s.tabID}) }
	}
}
