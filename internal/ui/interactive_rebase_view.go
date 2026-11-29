package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

var (
	rebaseMoveUpIcon   = changeIcon("m4 10 4-4 4 4M8 6v8")
	rebaseMoveDownIcon = changeIcon("m4 6 4 4 4-4M8 2v8")
	rebaseEditIcon     = changeIcon("M5 3v10M11 3v10")
)

func rebaseToolbarButton(c *ui.Context, label string) ui.Element {
	return flatToolButtonBase(c, label).Height(logActionSize).Children(func() {
		ui.Text(c, label).SingleLine()
	})
}

func (a *Workspace) rebaseToolbarAction(c *ui.Context, id commandID, label string, button ui.Element) {
	reason := a.disabledFor(id, commandTarget{})
	tip := label
	if reason != "" {
		tip += " — " + reason
	}
	button.Label(label).Disabled(reason != "").Tooltip(tip).OnClick(func() { a.run(id, commandTarget{}) })
}

func (a *Workspace) interactiveRebaseToolbar(c *ui.Context, p tokens) {
	logToolbarRow(c).Padding(0, gap).Label("Rebase plan toolbar").Children(func() {
		a.rebaseToolbarAction(c, moveRebaseUp, "Move Rebase Commit Up", logCompactIcon(c, p, "Move Rebase Commit Up", rebaseMoveUpIcon))
		a.rebaseToolbarAction(c, moveRebaseDown, "Move Rebase Commit Down", logCompactIcon(c, p, "Move Rebase Commit Down", rebaseMoveDownIcon))
		ui.Box(c).Width(1).Height(logDividerHeight).Background(p.theme.Border)
		a.rebaseToolbarAction(c, rebasePick, "Pick", logCompactIcon(c, p, "Pick", commitIcons[rollback]))
		a.rebaseToolbarAction(c, rebaseEdit, "Stop to Edit", logCompactIcon(c, p, "Stop to Edit", rebaseEditIcon))
		ui.Box(c).Width(1).Height(logDividerHeight).Background(p.theme.Border)
		a.rebaseToolbarAction(c, rebaseReword, "Reword", rebaseToolbarButton(c, "Reword"))
		a.rebaseToolbarAction(c, rebaseSquash, "Squash", rebaseToolbarButton(c, "Squash"))
		options := logCompactIcon(c, p, "Squash options", logChevronGlyph)
		toolbarPopoverMenu(options, p, func(m *ui.Menu) {
			a.menu(m, rebaseFixup, commandTarget{})
		})
		a.rebaseToolbarAction(c, rebaseDrop, "Drop", rebaseToolbarButton(c, "Drop"))
		ui.Box(c).MinWidth(0).Grow(1)
		if a.interactiveRebase.modified {
			a.rebaseToolbarAction(c, resetRebasePlan, "Reset", flatToolButtonBase(c, "Reset").Height(logActionSize).Children(func() {
				ui.Text(c, "Reset").TextColor(p.treeModule).SingleLine()
			}))
		}
	})
	divider(c, p)
}

func (a *Workspace) interactiveRebaseEntries(c *ui.Context, p tokens, dialog *interactiveRebaseDialog) {
	dialog.list.Selected = &dialog.selected
	dialog.list.Key = func(index int) any { return dialog.entries[index].Commit }
	dialog.list.Label = func(index int) string { return "Rebase commit " + dialog.entries[index].Commit }
	list := ui.List(c, &dialog.list, len(dialog.entries), func(index int) {
		entry := &dialog.entries[index]
		short := entry.Commit[:min(7, len(entry.Commit))]
		height := float32(rebaseDialogRowHeight)
		if dialog.rewordEditing && dialog.selected == index {
			height = rebaseRewordHeight
		}
		ui.Column(c).FillWidth().Height(height).Children(func() {
			ui.Row(c).FillWidth().Height(rebaseDialogRowHeight).Padding(0, gap).Gap(gap).AlignItems(ui.Center).Children(func() {
				ui.Text(c, entry.Action).Width(rebaseDialogActionWidth).Shrink(0).SingleLine()
				ui.Text(c, short).Width(rebaseDialogHashWidth).Shrink(0).Font("monospace").TextColor(p.theme.TextMuted).SingleLine()
				ui.Text(c, rebaseSubject(entry.Message)).Grow(1).SingleLine().Ellipsis("…").Tooltip(entry.Commit + " · " + rebaseSubject(entry.Message))
			})
			if dialog.rewordEditing && dialog.selected == index {
				editor := ui.TextArea(c, &entry.Message).Label("Reword message " + entry.Commit).Height(rebaseRewordHeight - 2*rebaseDialogRowHeight).FillWidth().Disabled(dialog.busy)
				if editor.Changed() {
					dialog.modified = true
					dialog.ack = false
				}
				editor.OnShortcut(ui.Ctrl, ui.KeyEnter, func() { dialog.rewordEditing = false })
				if dialog.rewordFocus {
					editor.Focus()
					dialog.rewordFocus = false
				}
				ui.Row(c).FillWidth().Height(rebaseDialogRowHeight).Padding(0, gap).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Press Ctrl+Enter to apply changes").FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
				})
			}
		})
	}).Grow(1).FillWidth().Label("Rebasing Commits final sequence")
	if list.FocusWithin() {
		a.markShortcutScope(application.KeymapList)
	}
	if list.Changed() {
		dialog.selectedFile = -1
		dialog.files = ui.ListState{}
		dialog.rewordFocus = false
		dialog.rewordEditing = false
	}
	if list.Submitted() && a.disabledFor(rebaseReword, commandTarget{}) == "" {
		a.run(rebaseReword, commandTarget{})
	}
}

func (a *Workspace) interactiveRebaseDescendants(c *ui.Context, p tokens, dialog *interactiveRebaseDialog) {
	if len(dialog.plan.Replay) == 0 {
		return
	}
	ui.Text(c, "Affected descendants · unchanged Pick steps").Padding(0, gap).FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
	dialog.descendants.Key = func(index int) any { return dialog.plan.Replay[index] }
	dialog.descendants.Label = func(index int) string { return "Affected descendant " + dialog.plan.Replay[index] }
	ui.List(c, &dialog.descendants, len(dialog.plan.Replay), func(index int) {
		commit := dialog.plan.Replay[index]
		message := dialog.plan.RebaseMessages[commit]
		ui.Row(c).FillWidth().Height(rebaseDialogRowHeight).Padding(0, gap).Gap(gap).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Pick").Width(rebaseDialogActionWidth).Shrink(0)
			ui.Text(c, commit[:min(7, len(commit))]).Width(rebaseDialogHashWidth).Shrink(0).Font("monospace").TextColor(p.theme.TextMuted)
			ui.Text(c, rebaseSubject(message)).Grow(1).SingleLine().Ellipsis("…").Tooltip(commit)
		})
	}).FillWidth().Height(min(float32(len(dialog.plan.Replay))*rebaseDialogRowHeight, 4*rebaseDialogRowHeight)).Label("Interactive Rebase affected descendants")
}

func rebaseSelectedCommit(dialog *interactiveRebaseDialog) (domain.Commit, bool) {
	if dialog.selected < 0 || dialog.selected >= len(dialog.entries) {
		return domain.Commit{}, false
	}
	hash := dialog.entries[dialog.selected].Commit
	for _, commit := range dialog.snapshot.History {
		if commit.Hash == hash {
			return commit, true
		}
	}
	return domain.Commit{Hash: hash, Subject: rebaseSubject(dialog.entries[dialog.selected].Message)}, false
}

func (a *Workspace) interactiveRebaseFiles(c *ui.Context, p tokens, dialog *interactiveRebaseDialog, commit domain.Commit) {
	ui.Column(c).Fill().Children(func() {
		logToolbarRow(c).Padding(0, gap).Label("Rebase Changed Files toolbar").Children(func() {
			ui.Text(c, "Changed Files").Bold()
			ui.Box(c).Grow(1)
			ui.Text(c, fileCount(len(commit.Files))).FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
		})
		divider(c, p)
		dialog.files.Selected = &dialog.selectedFile
		dialog.files.Key = func(index int) any { return commit.Files[index].Path }
		dialog.files.Label = func(index int) string { return "Rebase changed file " + commit.Files[index].Path }
		list := ui.List(c, &dialog.files, len(commit.Files), func(index int) {
			file := commit.Files[index]
			ui.Row(c).FillWidth().Height(rebaseDialogRowHeight).Padding(0, gap).Gap(gap).AlignItems(ui.Center).Children(func() {
				fileIcon(c, p, file.Path, file.Status)
				ui.Text(c, file.Path).Label("Rebase file " + file.Path).Tooltip(file.Path).SingleLine().Ellipsis("…").TextColor(fileStatusColor(p, &a.Layout.VersionControl.Colors, file.Status))
			})
		}).Grow(1).FillWidth().Label("Rebase Changed Files")
		if len(commit.Files) == 0 {
			list.Children(func() { ui.Text(c, "No changed files").Padding(inset).TextColor(p.theme.TextMuted) })
		}
	})
}

func (a *Workspace) interactiveRebaseDetails(c *ui.Context, p tokens, dialog *interactiveRebaseDialog, commit domain.Commit) {
	entry := &dialog.entries[dialog.selected]
	ui.Scroll(c).Fill().Label("Rebase Commit Details").Background(p.panel).Children(func() {
		ui.Column(c).FillWidth().Padding(inset).Gap(gap).Children(func() {
			ui.Text(c, rebaseSubject(entry.Message)).FillWidth().Bold().Selectable()
			if commit.Body != "" {
				ui.Text(c, commit.Body).FillWidth().Selectable()
			} else if message := strings.TrimPrefix(entry.Message, strings.SplitN(entry.Message, "\n", 2)[0]); strings.TrimSpace(message) != "" {
				ui.Text(c, strings.TrimSpace(message)).FillWidth().Selectable()
			}
			commitMetadata(c, p, commit, func() { a.run(copyHash, commandTarget{source: commit.Hash}) })
			commitReferenceLabels(c, p, commit.Refs, dialog.snapshot)
		})
	})
}

func (a *Workspace) interactiveRebaseContent(c *ui.Context, p tokens, dialog *interactiveRebaseDialog) {
	if dialog.request != nil {
		ui.Text(c, "Checking private commit range and remote-tracking refs…").Padding(inset)
		return
	}
	if dialog.plan.Version == "" {
		if dialog.problem != "" {
			ui.Text(c, dialog.problem).Padding(inset).FillWidth().TextColor(p.theme.Danger)
		}
		return
	}
	ui.SplitPercent(c, &dialog.split, func() {
		ui.Column(c).Fill().Children(func() {
			a.interactiveRebaseToolbar(c, p)
			a.interactiveRebaseEntries(c, p, dialog)
			ui.Text(c, fmt.Sprintf("Oldest first · %d selected commits · %d affected descendants replayed afterward", len(dialog.entries), len(dialog.plan.Replay))).Padding(gap).FillWidth().FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
			a.interactiveRebaseDescendants(c, p, dialog)
		})
	}, func() {
		commit, _ := rebaseSelectedCommit(dialog)
		ui.SplitVerticalPercent(c, &dialog.detailsSplit, func() {
			a.interactiveRebaseFiles(c, p, dialog, commit)
		}, func() {
			a.interactiveRebaseDetails(c, p, dialog, commit)
		}).SplitReset(rebaseDetailsSplit).Fill()
	}).SplitReset(rebaseDialogSplit).Grow(1).FillWidth()
}

func (a *Workspace) interactiveRebaseView(c *ui.Context, p tokens) {
	dialog := a.interactiveRebase
	open := true
	width, height := c.Size()
	dialog.list.Handle.OnShortcut(c, ui.Alt, ui.KeyUp, func() {
		if a.disabledFor(moveRebaseUp, commandTarget{}) == "" {
			a.run(moveRebaseUp, commandTarget{})
		}
	})
	dialog.list.Handle.OnShortcut(c, ui.Alt, ui.KeyDown, func() {
		if a.disabledFor(moveRebaseDown, commandTarget{}) == "" {
			a.run(moveRebaseDown, commandTarget{})
		}
	})
	ui.DialogBase(c, &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, .28))
		panel.Width(min(width-32, rebaseDialogWidth)).Height(min(height-48, rebaseDialogHeight)).Background(p.panel).Border(1, p.theme.Border).Radius(6).Column().Label("Rebasing Commits dialog").Children(func() {
			heading(c, p, "Rebasing Commits", dialog.snapshot.CurrentBranch)
			a.interactiveRebaseContent(c, p, dialog)
			divider(c, p)
			ui.Column(c).FillWidth().Padding(gap, inset).Gap(gap).Children(func() {
				ui.Text(c, "Git preserves authors and author dates. Cancellation does not promise rollback.").FillWidth().FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
				ui.Checkbox(c, &dialog.ack, "Rewrite this final sequence and its affected descendants").Disabled(dialog.busy || dialog.request != nil || dialog.plan.Version == "")
				startReason := a.disabledFor(confirmInteractiveRebase, commandTarget{})
				if dialog.problem != "" && dialog.plan.Version != "" {
					ui.Text(c, dialog.problem).FillWidth().TextColor(p.theme.Danger)
				} else if startReason == "Repository changed; preview again" {
					ui.Text(c, startReason).FillWidth().TextColor(p.theme.Danger)
				}
				ui.Row(c).FillWidth().Gap(gap).AlignItems(ui.Center).Children(func() {
					if dialog.request == nil && (dialog.plan.Version == "" || startReason == "Repository changed; preview again") {
						refreshReason := a.disabledFor(refreshInteractiveRebase, commandTarget{})
						ui.Button(c, "Refresh Preview").Height(controlHeight).Disabled(refreshReason != "").Tooltip(refreshReason).OnClick(func() { a.run(refreshInteractiveRebase, commandTarget{}) })
					}
					ui.Box(c).Grow(1)
					ui.PrimaryButton(c, "Start Rebasing").Label("Start Rebasing").Height(controlHeight).Disabled(startReason != "").Tooltip(startReason).OnClick(func() { a.run(confirmInteractiveRebase, commandTarget{}) })
					ui.Button(c, "Cancel").Height(controlHeight).OnClick(func() { a.run(cancelInteractiveRebase, commandTarget{}) })
				})
			})
		})
	})
	if !open {
		a.run(cancelInteractiveRebase, commandTarget{})
	}
	if dialog.discardOpen {
		choice := ui.AlertDialog(c, &dialog.discardOpen, "Cancel Rebase", "Discard changes and cancel rebase?", "Discard", "Continue Rebasing")
		if choice == 0 {
			stopRead(&dialog.request)
			a.interactiveRebase = nil
		}
	}
}
