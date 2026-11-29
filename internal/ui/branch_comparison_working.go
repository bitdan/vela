package ui

import (
	"path"

	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

func workingComparisonFile(s *branchComparisonDialog, t commandTarget) (domain.File, bool) {
	name := t.file.Path
	if name == "" && s.selected >= 0 && s.selected < s.workingFiles.Rows() {
		name = s.workingFiles.Item(s.selected)
	}
	return matchFile(s.comparison.Files, name)
}

func (a *Workspace) workingComparisonDisabled(s *branchComparisonDialog, id commandID, t commandTarget) string {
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
		return a.branchComparisonDisabled(branchDiff, commandTarget{source: s.label})
	case openComparisonEntry:
		if s.request != nil || !s.ready {
			return "Wait for the branch comparison"
		}
		if repo.WorktreeVersion != s.comparison.WorktreeVersion || repo.Head != s.snapshot.Head || repo.IndexVersion != s.snapshot.IndexVersion {
			return "Working tree comparison is out of date. Reload to compare again"
		}
		if _, ok := workingComparisonFile(s, t); !ok {
			return "Select a changed file"
		}
		if a.ReadRepositoryFile == nil {
			return "File reader unavailable"
		}
		return ""
	}
	return "Available in commit comparisons"
}

func (a *Workspace) runWorkingComparison(s *branchComparisonDialog, id commandID, t commandTarget) {
	switch id {
	case closeBranchComparison:
		a.closeTabs(closeTab, commandTarget{tabID: s.tabID})
	case reloadBranchComparison:
		s.snapshot = a.Model.Active().Repository
		s.ref = operationRef(s.snapshot, s.label)
		s.rightLabel = s.snapshot.CurrentBranch
		a.loadBranchComparison(s)
	case cancelBranchComparison:
		stopComparisonReads(s)
	case openComparisonEntry:
		file, _ := workingComparisonFile(s, t)
		a.run(openDiff, commandTarget{source: s.comparison.Source(), file: file, tabID: s.tabID})
	}
}

func workingComparisonPath(file domain.File) string {
	if file.Status == "R" && file.OldPath != "" {
		return file.Path + " → " + file.OldPath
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

func (a *Workspace) workingComparisonView(c *ui.Context, p tokens, s *branchComparisonDialog) {
	target := commandTarget{tabID: s.tabID}
	ui.Column(c.Key(s.tabID)).Grow(1).FillWidth().Background(p.panel).Label("Working Tree Comparison").Children(func() {
		direction := "Difference between current working tree on " + s.rightLabel + " and files in " + displayBranch(s.label)
		ui.Text(c, direction).Height(comparisonDirectionHeight).FillWidth().Padding(0, gap).
			SingleLine().Ellipsis("…").Tooltip(direction).TextColor(p.theme.TextMuted)
		logToolbarRow(c).Padding(0, gap).Label("Working Tree Comparison toolbar").Children(func() {
			a.comparisonIcon(c, openComparisonEntry, previewDiff, "Show Diff", "", target)
			ui.Box(c).Grow(1)
			a.comparisonReadActions(c, target, "")
		})
		divider(c, p)
		if s.request != nil {
			ui.Text(c, "Reading working tree differences…").Padding(inset).TextColor(p.theme.TextMuted)
		}
		if s.message != "" {
			ui.Text(c, s.message).FillWidth().Padding(inset).TextColor(p.theme.Danger)
		}
		if s.ready && len(s.comparison.Files) == 0 {
			ui.Text(c, "No differences").Padding(inset).TextColor(p.theme.TextMuted)
		}
		a.workingComparisonFiles(c, p, s)
	})
}

func (a *Workspace) workingComparisonFiles(c *ui.Context, p tokens, s *branchComparisonDialog) {
	tree, byPath := changeTree(s.snapshot, s.comparison.Files, groupDirectory)
	outline := &s.workingFiles
	outline.prepare(c, p, tree)
	outline.List.Selected = &s.selected
	outline.List.Label = func(index int) string {
		name := outline.Item(index)
		if folder, ok := tree.folders[name]; ok {
			return folder.name
		}
		return workingComparisonPath(byPath[name])
	}
	menu := func(m *ui.Menu, file domain.File) {
		if file.Path != "" {
			a.menuNamed(m, openComparisonEntry, commandTarget{tabID: s.tabID, file: file}, "Show Diff", "")
		}
	}
	list := ui.Outline(c, &outline.OutlineState, tree.roots, func(item string) []string { return tree.children[item] }, func(item string) {
		row := ui.Row(c).Grow(1).Height(rowHeight).Gap(gap).AlignItems(ui.Center)
		if folder, ok := tree.folders[item]; ok {
			row.Children(func() {
				folderIcon(c, p, folder.kind)
				ui.Text(c, folder.name).SingleLine().Ellipsis("…")
			})
			return
		}
		file := byPath[item]
		label := path.Base(file.Path)
		if file.Status == "R" && file.OldPath != "" {
			label += " → " + path.Base(file.OldPath)
			if path.Dir(file.Path) != path.Dir(file.OldPath) {
				label = workingComparisonPath(file)
			}
		}
		status := workingComparisonStatus(file.Status)
		row.Label("Working Tree change " + file.Path).Tooltip(workingComparisonPath(file)).
			ContextMenu(func(m *ui.Menu) { menu(m, file) }).Children(func() {
			fileIcon(c, p, file.Path, status)
			ui.Text(c, label).Grow(1).SingleLine().Ellipsis("…").TextColor(fileStatusColor(p, &a.Layout.VersionControl.Colors, status))
			ui.Text(c, status).Padding(0, inset).FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
		})
	}).Grow(1).FillWidth().Label("Working Tree changes").ContextMenu(func(m *ui.Menu) {
		file, _ := workingComparisonFile(s, commandTarget{})
		menu(m, file)
	})
	if list.Submitted() {
		a.pending = func() { a.run(openComparisonEntry, commandTarget{tabID: s.tabID}) }
	}
}
