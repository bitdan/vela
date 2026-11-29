package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func (a *Workspace) patchImportView(c *ui.Context, p tokens) {
	s := a.patchImport
	if s.result != nil {
		a.patchImportResultView(c)
		return
	}
	w, h := c.Size()
	ui.DialogBase(c, &s.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, .28))
		panel.Width(min(w-32, patchDialogWidth)).Height(min(h-32, patchDialogHeight)).Background(p.panel).Border(1, p.theme.Border).Radius(6).Label("Apply Patch dialog").Column().Children(func() {
			ui.Row(c).FillWidth().Height(headerHeight).Padding(0, inset).AlignItems(ui.Center).Background(p.chrome).Children(func() {
				ui.Text(c, "Apply Patch").Label("Apply Patch dialog title").Bold()
			})
			divider(c, p)
			ui.Column(c).Grow(1).FillWidth().Padding(inset).Gap(gap).Children(func() {
				ui.Text(c, "Patch file name:").FillWidth()
				ui.Row(c).FillWidth().Gap(gap).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &s.source).Label("Patch file name").Placeholder("Select a Git patch file").ReadOnly(true).Grow(1).Disabled(s.busy || s.picking)
					ui.Button(c, "Browse…").Label(commandLabel(browseImportedPatch)).Disabled(a.patchImportDisabled(browseImportedPatch) != "").OnClick(func() { a.run(browseImportedPatch, commandTarget{}) })
				})
				ui.Text(c, "Repository: "+s.snapshot.Root).FillWidth().SingleLine().Ellipsis("…").FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
				ui.Row(c).FillWidth().Gap(gap).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Apply to:").TextColor(p.theme.TextMuted)
					if ui.Select(c, &s.target, []string{"Working tree", "Index only"}).Width(patchDialogTargetWidth).Height(logActionSize).Label("Patch application target").Disabled(s.busy || s.request != nil || s.picking).Changed() && s.input.Text != "" {
						a.rebuildImportedPatch()
					}
					reverse := s.reverse
					ui.Checkbox(c, &reverse, "Apply in reverse").Label(commandLabel(toggleImportedReverse)).Disabled(s.busy || s.request != nil || s.picking || s.input.Text == "").OnChange(func() { a.run(toggleImportedReverse, commandTarget{}) })
				})
				a.patchThreeWayControls(c, p)
				ui.Text(c, "Text/binary Git patches · 2 MiB input / 100 files · structural changes are whole-file choices").FillWidth().FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted).Tooltip("Binary sources and results are limited to 2 MiB each. Unix executable modes require Index only on Windows. Links, submodules, text conversion attributes and email patches remain unsupported.")
				effect := "Working tree writes local files; Index only writes the index. Verify mapped paths below. HEAD is preserved."
				if s.doc.ThreeWay {
					effect = "3-way merge writes the working tree and Index. Conflicts stay in Changes for resolution."
				}
				ui.Text(c, effect).FillWidth().FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
				a.patchReviewToolbar(c, p)
				if s.picking || s.request != nil {
					ui.Text(c, "Reading and checking patch…").FillWidth().Padding(gap, inset).Background(p.theme.Surface)
				}
				if s.message != "" {
					ui.Text(c, s.message).FillWidth().Padding(gap, inset).Background(p.theme.Surface).TextColor(p.theme.Danger)
				}
				if s.showDiff && s.preview != nil && s.doc.Text != "" {
					ui.SplitVerticalPercent(c, &s.diffSplit, func() {
						a.patchSelectionList(c, p)
					}, func() {
						a.patchImportDiff(c, p)
					}).SplitReset(patchDialogReviewSplit).Grow(1).FillWidth()
				} else {
					a.patchSelectionList(c, p)
				}
				ui.Text(c, fmt.Sprintf("Selected %d of %d files · %d hunks · %d bytes · %s", len(s.doc.Files), len(s.input.Files), s.doc.Hunks, len(s.doc.Text), s.target)).FillWidth().FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
				if s.reverse {
					ui.Text(c, "Reverse applies the inverse of the selected files and hunks.").FillWidth().FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
				}
				ui.Checkbox(c, &s.ack, "Apply the checked selection to the mapped paths, direction and target").Disabled(s.busy || s.request != nil || s.doc.Version == "" || s.doc.Target != s.target || s.doc.Reverse != s.reverse || !s.patchMappingMatches())
				if reason := a.patchImportDisabled(applyImportedPatch); reason != "" && s.doc.Version != "" {
					ui.Text(c, reason).FillWidth().FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
				}
			})
			divider(c, p)
			ui.Row(c).FillWidth().Padding(inset).Gap(gap).Justify(ui.End).Children(func() {
				ui.Button(c, "Cancel").OnClick(func() {
					if s.busy {
						a.run(cancelGitTask, commandTarget{})
						s.message = "Cancellation requested · waiting for Git and refresh"
					} else {
						a.stopPatchImport()
					}
				})
				ui.Button(c, "Preview Target").Disabled(a.patchImportDisabled(previewImportedPatch) != "").OnClick(func() { a.run(previewImportedPatch, commandTarget{}) })
				ui.PrimaryButton(c, "Apply Patch").Disabled(a.patchImportDisabled(applyImportedPatch) != "").OnClick(func() { a.run(applyImportedPatch, commandTarget{}) })
			})
		})
	})
	if !s.open {
		if s.busy {
			a.run(cancelGitTask, commandTarget{})
			s.open = true
		} else {
			a.stopPatchImport()
		}
	}
}

func patchToolButton(c *ui.Context, label, text string) ui.Element {
	return flatToolButtonBase(c, label).Height(logActionSize).Children(func() {
		ui.Text(c, text).SingleLine()
	})
}

func (a *Workspace) patchReviewToolbar(c *ui.Context, p tokens) {
	s := a.patchImport
	logToolbarRow(c).Label("Apply Patch review toolbar").Children(func() {
		diffReason := a.patchImportDisabled(toggleImportedDiff)
		diff := patchToolButton(c, commandLabel(toggleImportedDiff), "Show Diff").Disabled(diffReason != "").Tooltip(diffReason).OnClick(func() { a.run(toggleImportedDiff, commandTarget{}) })
		if s.showDiff {
			diff.Background(p.theme.Accent)
		}
		mapping := flatToolButton(c, p, "Change Directory Paths", "Change Directory Paths", nil).Height(logActionSize).
			Disabled(s.busy || s.picking || s.request != nil || s.input.Text == "").Role(ui.RoleDisclosure).Expanded(s.mappingOpen)
		mapping.OnClick(func() { s.mappingOpen = !s.mappingOpen })
		if s.mappingOpen {
			mapping.Background(p.theme.Accent)
		}
		ui.Popover(c, mapping, &s.mappingOpen, func() {
			ui.Column(c).Width(patchMappingPopupWidth).Padding(inset).Background(p.panel).Children(func() {
				a.patchRelocationControls(c, p).AutoFocus()
			})
		})
		ui.Box(c).Grow(1)
		for _, action := range []struct {
			id   commandID
			text string
		}{{selectImportedAll, "Select All"}, {clearImportedSelection, "Clear"}} {
			reason := a.disabledFor(action.id, commandTarget{})
			patchToolButton(c, commandLabel(action.id), action.text).Disabled(reason != "").Tooltip(reason).OnClick(func() { a.run(action.id, commandTarget{}) })
		}
	})
}

func (a *Workspace) patchImportDiff(c *ui.Context, p tokens) {
	s := a.patchImport
	ui.Column(c).Grow(1).FillWidth().Children(func() {
		mapping := s.selectedPatchMapping()
		if mapping == "" {
			mapping = "Selected patch"
		}
		ui.Text(c, "Source diff · "+mapping).FillWidth().Height(logToolbarHeight).Padding(0, gap).SingleLine().Ellipsis("…").Tooltip(mapping)
		divider(c, p)
		if len(s.doc.Text) > 256<<10 {
			ui.Text(c, "Text preview limited to 256 KiB; only selected files and hunks will be applied.").FillWidth().Padding(gap).TextColor(p.theme.TextMuted)
		}
		editor.View(c, s.preview).Label("Imported patch preview").FillWidth().Grow(1)
	})
}

func (a *Workspace) patchThreeWayControls(c *ui.Context, p tokens) {
	s := a.patchImport
	if s.doc.ThreeWayReview == nil {
		return
	}
	reason := a.patchImportDisabled(toggleImportedThreeWay)
	checked := s.doc.ThreeWay
	label := commandLabel(toggleImportedThreeWay)
	ui.Checkbox(c, &checked, label).Disabled(reason != "").Tooltip(reason).OnChange(func() { a.run(toggleImportedThreeWay, commandTarget{}) })
	if reason := s.doc.ThreeWayReview.DisabledReason; reason != "" {
		ui.Text(c, reason).FillWidth().FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
	}
}

func (a *Workspace) patchImportResultView(c *ui.Context) {
	s := a.patchImport
	result := s.result
	open := true
	buttons := []string{"Close"}
	if result.kind == patchResultConflict {
		buttons = append(buttons, commandLabel(resolveImportedPatchConflicts))
	} else if result.kind == patchResultFailed {
		buttons = append(buttons, "Review Patch")
	}
	choice := ui.AlertDialog(c, &open, result.title, result.detail, buttons...)
	if result.kind == patchResultConflict && choice == 1 {
		a.run(resolveImportedPatchConflicts, commandTarget{})
		return
	}
	if result.kind == patchResultFailed && choice == 1 {
		s.result = nil
		s.open = true
		return
	}
	if !open || choice != -1 {
		a.stopPatchImport()
	}
}
