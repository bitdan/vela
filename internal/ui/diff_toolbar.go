package ui

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vela/internal/domain"
)

const diffComparingReason = "Wait for the Diff comparison to finish"

type diffHunkCount struct {
	old, next               *editor.Buffer
	oldVersion, nextVersion uint64
	count                   int
	comparing               bool
}

func (cached *diffHunkCount) matches(diff *editor.DiffState) bool {
	return cached.old == diff.Old && cached.next == diff.New &&
		cached.oldVersion == diff.Old.Version() && cached.nextVersion == diff.New.Version()
}

// Read the model only after DiffView has registered the buffers with MyGo.
func (cached *diffHunkCount) update(diff *editor.DiffState) {
	if !cached.matches(diff) || cached.comparing {
		old, next := diff.Old, diff.New
		*cached = diffHunkCount{old: old, next: next, oldVersion: old.Version(), nextVersion: next.Version(), comparing: diff.Comparing()}
		if !cached.comparing {
			cached.count = len(diff.Hunks())
		}
	}
}

func (a *Workspace) visibleDiffComparing(target commandTarget) bool {
	matches := func(entry *tab) bool {
		return entry != nil && entry.diff != nil && entry.source == target.source && entry.path == target.file.Path &&
			(!entry.diffView.hunks.matches(entry.diff) || entry.diffView.hunks.comparing)
	}
	r := a.repo()
	if r.preview != nil {
		return matches(r.preview)
	}
	active := a.activeDocument()
	if active != nil && r.split != nil && r.splitMoved && active.id == r.split.id {
		return matches(r.split)
	}
	return matches(active) || matches(r.split)
}

func (a *Workspace) previewTab(c *ui.Context, p tokens, entry tab) {
	label := "Diff: " + entry.title
	if entry.source == "working" || entry.source == "staged" {
		label = "Commit: " + entry.title
	} else if entry.source == "merge-conflict" {
		label = "Conflict: " + entry.title
	}
	row := ui.Row(c.Key("temporary-diff")).Height(controlHeight).AlignItems(ui.Center).Label("Diff Preview").
		ContextMenu(func(m *ui.Menu) { a.tabMenu(m, entry, true) })
	toolUnderline(row, p)
	row.Children(func() {
		ui.Text(c, label).Padding(0, gap).SingleLine().Tooltip(entry.path)
		ui.ButtonBase(c).Size(20, 20).Center().Label("Close Preview").Tooltip("Close Preview (Esc)").
			Children(func() { ui.Text(c, "×") }).OnClick(func() { a.run(closePreview, commandTarget{}) })
	})
}

func (a *Workspace) previewFiles(source string) []domain.File {
	s := a.Model.Active()
	switch source {
	case "working":
		if a.repo().showIgnored {
			return appendIgnored(s.Repository.Working)
		}
		return s.Repository.Working
	case "staged":
		return s.Repository.Staged
	}
	return nil
}

func diffToolbarButton(c *ui.Context, glyph, label, reason string, action func()) {
	anchor := ui.Box(c.Key(label)).Size(24, 24)
	if reason != "" {
		// MyGo does not show tooltips anchored to disabled buttons.
		anchor.Tooltip(reason)
	}
	anchor.Children(func() {
		button := ui.ButtonBase(c).Fill().Center().Label(label).Disabled(reason != "").
			Children(func() { ui.Text(c, glyph) }).OnClick(action)
		if reason == "" {
			button.Tooltip(label)
		} else {
			button.Description(reason)
		}
	})
}

func comparisonToolbar(c *ui.Context, p tokens, diff *editor.DiffState, status diffHunkCount, actions func()) {
	ui.Row(c).Height(headerHeight).FillWidth().Padding(0, gap).Gap(2).AlignItems(ui.Center).Background(p.chrome).Children(func() {
		step := func(delta int) {
			if status.comparing || !status.matches(diff) {
				return
			}
			current, inside := diff.CurrentHunk()
			if !inside && delta > 0 {
				current--
			}
			diff.GoToHunk(max(0, min(current+delta, status.count-1)))
		}
		reason := ""
		message := fmt.Sprintf("%d differences", status.count)
		if status.comparing {
			reason = diffComparingReason
			message = "Comparing…"
		} else if status.count == 0 {
			reason = "No differences"
		}
		diffToolbarButton(c, "↑", "Previous difference", reason, func() { step(-1) })
		diffToolbarButton(c, "↓", "Next difference", reason, func() { step(1) })
		if actions != nil {
			actions()
		}
		ui.Box(c).Grow(1)
		ui.Text(c, message).FontSize(p.textSize(smallText))
		if actions != nil {
			button := func(glyph, label string, layout editor.DiffLayout) {
				ui.ButtonBase(c.Key(label)).Size(24, 24).Center().Label(label).Tooltip(label).Disabled(diff.Layout == layout).
					Children(func() { ui.Text(c, glyph) }).OnClick(func() { diff.Layout = layout })
			}
			button("◫", "Side-by-side Diff", editor.DiffSplit)
			button("▤", "Unified Diff", editor.DiffUnified)
		}
	})
	divider(c, p)
}

func (a *Workspace) fileDiffToolbar(c *ui.Context, p tokens, entry *tab, preview bool) {
	real := a.Model.Active().Repository.Root != ""
	comparisonToolbar(c, p, entry.diff, entry.diffView.hunks, func() {
		target := commandTarget{source: entry.source, file: entry.file}
		if preview {
			a.previewDiffActions(c, p, entry, target, real)
		}
		if real && (entry.source == "working" || entry.source == "staged") {
			id := stageHunk
			if entry.source == "staged" {
				id = unstageHunk
			}
			diffToolbarButton(c, "±", commandLabel(id), a.disabledFor(id, target), func() { a.run(id, target) })
			if entry.source == "working" {
				diffToolbarButton(c, "↶", commandLabel(discardHunk), a.disabledFor(discardHunk, target), func() { a.run(discardHunk, target) })
			}
		}
	})
	if !preview {
		return
	}
	ui.Row(c).FillWidth().Height(rowHeight).Padding(0, inset).Gap(gap).AlignItems(ui.Center).Children(func() {
		old, next := "Before", "Current version"
		if entry.source == "working" {
			old = "Base version"
		}
		if entry.source == "staged" {
			old, next = "Base version", "Staged version"
		}
		if real {
			switch entry.source {
			case "working":
				old, next = "Index", "Working Tree"
			case "staged":
				old, next = "HEAD", "Index"
			case "merge-conflict":
				repo := a.Model.Active().Repository
				old, next = conflictPaneLabels(repo.Rebase, repo.Sequencer)
				if conflict, ok := findMergeConflict(a.Model.Active().Repository, entry.path); ok {
					if conflict.Current == "" {
						old += " (deleted)"
					}
					if conflict.Incoming == "" {
						next += " (deleted)"
					}
				}
			}
		}
		ui.Text(c, old+"  ·  "+entry.path).Grow(1).SingleLine().Ellipsis("…").FontSize(p.textSize(smallText))
		if entry.diff.Layout == editor.DiffSplit {
			ui.Text(c, next).Grow(1).FontSize(p.textSize(smallText))
		}
	})
	divider(c, p)
}

func (a *Workspace) previewDiffActions(c *ui.Context, p tokens, entry *tab, target commandTarget, real bool) {
	files := a.previewFiles(entry.source)
	index := slices.IndexFunc(files, func(file domain.File) bool { return file.Path == entry.path })
	navigate := func(next int) {
		file := files[next]
		s := a.Model.Active()
		if entry.source == "working" {
			s.Working = file.Path
		} else {
			s.Staged = file.Path
		}
		a.repo().commitSource = entry.source
		a.run(previewDiff, commandTarget{source: entry.source, file: file})
		if !real {
			a.repo().preview.diff.Layout = entry.diff.Layout
		}
	}
	diffToolbarButton(c, "✎", "Open source", "", func() { a.run(openCode, target) })
	if index >= 0 {
		previousReason, nextReason := "", ""
		if index == 0 {
			previousReason = "No previous changed file"
		}
		if index == len(files)-1 {
			nextReason = "No next changed file"
		}
		diffToolbarButton(c, "←", "Previous changed file", previousReason, func() { navigate(index - 1) })
		ui.Text(c, fmt.Sprintf("%d/%d files", index+1, len(files))).FontSize(p.textSize(smallText))
		diffToolbarButton(c, "→", "Next changed file", nextReason, func() { navigate(index + 1) })
	}
	diffToolbarButton(c, "＋", "Keep Diff in New Tab", "", func() { a.run(openDiff, target) })
}
