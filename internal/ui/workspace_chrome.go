package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func (a *Workspace) toolbar(c *ui.Context, p tokens) {
	s := a.Model.Active()
	bar := c.TitleBar()
	ui.Row(c).Height(max(toolbarHeight, bar.Height)).FillWidth().
		Padding(0, bar.Right+inset, 0, bar.Left+inset).Gap(gap).AlignItems(ui.Center).
		Background(p.chrome).Children(func() {
		ui.Image(c, projectIcon).Size(projectIconSize, projectIconSize)
		menu := ui.ButtonBase(c.Key(string(toggleMainMenu))).Size(controlHeight, controlHeight).Center().Radius(5).
			Label(commandLabel(toggleMainMenu)).Role(ui.RoleDisclosure).Expanded(a.mainMenuExpanded).
			Children(func() { ui.Icon(c, mainMenuIcon).Size(16, 16).TextColor(p.theme.TextMuted) }).
			OnClick(func() { a.run(toggleMainMenu, commandTarget{}) })
		if a.mainMenuExpanded {
			menu.Background(p.theme.Accent)
			a.mainMenuBar(c, p)
		} else {
			if menu.Hovered() {
				menu.Background(p.theme.SurfaceHover)
			}
			name := s.Repository.Name
			if a.welcomeActive() {
				name = "Open Repository"
			}
			flatToolMenu(c, p, "Switch repository", name, nil, func(m *ui.Menu) {
				if a.PickRepositoryDirectory != nil && a.ReadRepository != nil {
					a.menu(m, openLocalRepository, commandTarget{})
					m.Separator()
				}
				for i, session := range a.Model.Sessions {
					if !a.canSelectSession(i) {
						continue
					}
					name := session.Repository.Name
					if root := session.Repository.Root; root != "" {
						name += " · " + root
					}
					if m.Item(name).ID(fmt.Sprint(i)).Radio(i == a.Model.Index).Chosen() {
						a.pending = func() { a.run(selectRepo, commandTarget{index: i}) }
					}
				}
				a.recentRepositoryMenu(m)
				m.Separator()
				a.menu(m, openDemo, commandTarget{})
				if a.demoActive() {
					a.menu(m, leaveDemo, commandTarget{})
				}
			})
			if a.demoActive() && a.Model.Production {
				ui.Text(c, "Demo Mode").TextColor(p.theme.TextMuted)
			}
			if !a.welcomeActive() {
				a.currentBranchPicker(c, p, s.Repository.CurrentBranch)
			}
		}
		ui.Box(c).Grow(1).FillHeight().DragWindow()
		commitIcon(c, logSearchIcon, "Search Everywhere").Tooltip("Search Everywhere  Double Shift").
			OnClick(func() { a.run(showSearch, commandTarget{}) })
		titleTool(c, "⚙", "Settings").OnClick(func() { a.run(showSettings, commandTarget{}) })
	})
}

var mainMenuIcon = changeIcon("M2 4h12M2 8h12M2 12h12")

func (a *Workspace) mainMenuBar(c *ui.Context, p tokens) {
	ui.Row(c.Key("main-menu-bar")).Gap(2).Role(ui.RoleMenuBar).Label("Main menu bar").Children(func() {
		for _, group := range []struct {
			name  string
			build func(*ui.Menu)
		}{
			{"View", func(m *ui.Menu) {
				a.menuGroup(m, commandTarget{}, openProject, showCommit, openShelf, showLog, toggleConsole, showTasks)
				m.Separator()
				a.menu(m, restoreLayout, commandTarget{})
			}},
			{"Git", a.mainGitMenu},
		} {
			button := ui.ButtonBase(c.Key(group.name)).Label(group.name+" menu").
				Height(controlHeight).Padding(0, inset).Radius(5).Center()
			open := ui.Local(button, flatMenuOpenKey{}, func() bool { return false })
			button.Children(func() { ui.Text(c, group.name) }).PopoverMenuButton(group.build, ui.PopoverMenuButtonOptions{Open: open})
			if *open {
				button.Background(p.theme.Accent)
			} else if button.Hovered() {
				button.Background(p.theme.SurfaceHover)
			}
		}
	})
}

func titleTool(c *ui.Context, glyph, label string) ui.Element {
	return ui.ButtonBase(c.Key(label)).Size(controlHeight, controlHeight).Center().
		Label(label).Tooltip(label).Children(func() { ui.Text(c, glyph).FontSize(16) })
}

func (a *Workspace) activity(c *ui.Context, p tokens) {
	ui.Column(c).Width(activityWidth).FillHeight().Padding(gap).Gap(gap).Background(p.chrome).Children(func() {
		page := a.repo().toolPage
		for _, id := range []commandID{openProject, showCommit} {
			sameTool := (page == commandLabel(openProject)) == (id == openProject)
			active := !a.Layout.HideCommit && sameTool
			label := commandLabel(id)
			if id == showCommit {
				label = "Commit tool window"
			}
			color := p.theme.TextMuted
			if active {
				color = p.theme.AccentText
			}
			button := ui.ButtonBase(c.Key(string(id))).Size(activityWidth-2*gap, activityWidth-2*gap).
				Center().Label(label).Tooltip(label).Role(ui.RoleToggleButton).Checked(active).Children(func() {
				ui.Icon(c, activityIcons[id]).Size(18, 18).TextColor(color)
			})
			if active {
				button.Background(p.theme.Accent).Radius(6)
			}
			button.OnClick(func() {
				if sameTool {
					a.run(toggleCommit, commandTarget{})
					return
				}
				a.run(id, commandTarget{})
			})
		}
		ui.Box(c).Grow(1)
		label := commandLabel(toggleGit)
		color := p.theme.TextMuted
		if !a.Layout.HideGit {
			color = p.theme.AccentText
		}
		button := ui.ButtonBase(c.Key(string(toggleGit))).Size(activityWidth-2*gap, activityWidth-2*gap).
			Center().Label(label).Tooltip(label).Role(ui.RoleToggleButton).Checked(!a.Layout.HideGit).Children(func() { ui.Icon(c, activityIcons[toggleGit]).Size(18, 18).TextColor(color) })
		if !a.Layout.HideGit {
			button.Background(p.theme.Accent).Radius(6)
		}
		button.OnClick(func() { a.run(toggleGit, commandTarget{}) })
	})
}

func (a *Workspace) statusBar(c *ui.Context, p tokens) {
	s, r := a.Model.Active(), a.repo()
	entry := r.preview
	if entry == nil && len(r.tabs) > 0 {
		entry = &r.tabs[r.active]
	}
	ui.Row(c).Height(statusHeight).FillWidth().Padding(0, inset).Gap(inset).AlignItems(ui.Center).Background(p.chrome).Children(func() {
		context := s.Repository.Name
		if a.Model.Production && a.demoActive() {
			context = "Demo Mode · " + context
		}
		if entry != nil {
			context += " › " + strings.ReplaceAll(entry.path, "/", " › ")
		}
		ui.Text(c, context).FontSize(p.textSize(smallText)).SingleLine().Ellipsis("…")
		if a.chord.first.Key != "" {
			ui.Text(c, "Waiting for second key: "+a.chord.first.String()+" · Esc to cancel").Label("Shortcut chord waiting").FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted).Grow(1).SingleLine().Ellipsis("…")
		} else {
			status := a.annotationStatus()
			if status == "" && a.inlineBlame.enabled {
				status = a.inlineBlame.status
			}
			if status == "" {
				status = a.status
			}
			ui.Text(c, status).FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted).Grow(1).SingleLine().Ellipsis("…")
		}
		if s.Repository.Rebase.Editing() && (a.Layout.HideCommit || r.toolPage != commandLabel(showCommit)) {
			title := rebaseEditStopTitle(s.Repository.Rebase)
			ui.ButtonBase(c.Key("rebase-edit-status")).Height(statusHeight-2).MaxWidth(420).Padding(0, gap).Center().Label("Show Rebase Edit controls").Tooltip(title).Children(func() {
				ui.Text(c, title).FontSize(p.textSize(smallText)).SingleLine().Ellipsis("…")
			}).OnClick(func() { a.run(showCommit, commandTarget{}) })
		}
		if !s.Repository.Rebase.Editing() && len(s.Repository.Conflicts) > 0 && (len(s.Repository.MergeHeads) > 0 || s.Repository.Rebase.Active()) && (a.Layout.HideCommit || r.toolPage != commandLabel(showCommit)) {
			title, label := "Merge stopped due to conflicts", "Show Merge conflict controls"
			if s.Repository.Rebase.Active() {
				title, label = "Rebase stopped due to conflicts", "Show Rebase conflict controls"
			}
			ui.ButtonBase(c.Key("operation-conflict-status")).Height(statusHeight-2).MaxWidth(420).Padding(0, gap).Center().Label(label).Tooltip(title).Children(func() {
				ui.Text(c, title).FontSize(p.textSize(smallText)).SingleLine().Ellipsis("…")
			}).OnClick(func() { a.run(showCommit, commandTarget{}) })
		}
		ui.ButtonBase(c.Key("task-center")).Height(statusHeight-2).Padding(0, gap).Center().Label("Task Center").Children(func() {
			ui.Text(c, fmt.Sprintf("Tasks (%d)", a.Tasks.ActiveCount())).FontSize(p.textSize(smallText))
		}).OnClick(func() { a.run(showTasks, commandTarget{}) })
		if a.background.task != "" {
			ui.Text(c, a.background.task).FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted).Tooltip(a.background.message)
		} else if a.background.message != "" {
			ui.Text(c, a.background.message).Width(220).SingleLine().Ellipsis("…").FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted).Tooltip(a.background.message)
		}
		if a.repositoryWriteCancel != nil || a.patchCopyRead != nil || a.background.refresh != nil || a.background.remote != nil || a.activeCancellableTask() != 0 {
			ui.ButtonBase(c.Key("cancel-git-task")).Height(statusHeight-2).Padding(0, gap).Center().Label("Cancel Git Task").Tooltip("Cancel Git task in " + a.repositoryWrite).
				Disabled(a.repositoryCancelRequested).Children(func() { ui.Text(c, "Cancel Task").FontSize(p.textSize(smallText)) }).OnClick(func() { a.run(cancelGitTask, commandTarget{}) })
		}
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, branchIcon).Size(13, 13).TextColor(p.theme.TextMuted)
			ui.Text(c, s.Repository.CurrentBranch).FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
		})
		if entry == nil {
			return
		}
		buffer := entry.diff
		var text *editor.Buffer
		var pos editor.Pos
		if entry.code != nil {
			text, pos = entry.code.Buffer, entry.code.CursorPos()
		} else if buffer != nil {
			text, pos = buffer.New, buffer.CursorPos()
		}
		if text == nil {
			return
		}
		ending := "LF"
		if text.LineEnding() == "\r\n" {
			ending = "CRLF"
		}
		indent := "Spaces: 4"
		if strings.Contains(entry.file.New, "\n\t") || strings.HasPrefix(entry.file.New, "\t") {
			indent = "Tabs: 4"
		}
		language := "Plain Text"
		if lang := text.Language(); lang != nil && lang.Name != "" {
			language = lang.Name
		}
		for _, label := range []string{fmt.Sprintf("%d:%d", pos.Line+1, pos.Col+1), ending, "UTF-8", indent, language} {
			ui.Text(c, label).FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted).SingleLine()
		}
	})
}
