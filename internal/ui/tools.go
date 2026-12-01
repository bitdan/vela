package ui

import (
	"cmp"
	"fmt"
	"path"
	"slices"

	"github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

var branchIcon = changeIcon("M4 5v6m0-2c4 0 8-2 8-4M6 3a2 2 0 1 1-4 0 2 2 0 0 1 4 0zm0 10a2 2 0 1 1-4 0 2 2 0 0 1 4 0zm8-10a2 2 0 1 1-4 0 2 2 0 0 1 4 0z")
var tagIcon = changeIcon("M2 2h6l6 6-6 6-6-6zM5 5h.1")
var favoriteIcon = changeIcon("M8 1.5 10 5.5l4.5.5-3.3 3 1 4.5L8 11.3l-4.2 2.2 1-4.5L1.5 6 6 5.5z")

var activityIcons = map[commandID]*ui.SVG{
	toggleGit:   branchIcon,
	openProject: changeIcon("M1.5 4.5A1 1 0 0 1 2.5 3.5H6L8 5.5h5.5a1 1 0 0 1 1 1v5a1 1 0 0 1-1 1h-11a1 1 0 0 1-1-1z"),
	showCommit:  changeIcon("M1.5 8H5m6 0h3.5M11 8a3 3 0 1 1-6 0 3 3 0 0 1 6 0z"),
}

func toolUnderline(e ui.Element, p tokens) {
	e.Draw(func(painter *ui.Painter, box ui.Rect) {
		painter.Fill(ui.Rect{X: box.X + 2, Y: box.Y + box.H - 2, W: max(0, box.W-4), H: 2}, p.selectionLine, 1)
	})
}

func toolTab(c *ui.Context, p tokens, label string, active bool, clicked func()) ui.Element {
	button := ui.ButtonBase(c.Key(label)).Height(headerHeight+4).Padding(0, inset).Center().Label(label).Role(ui.RoleTab).AccessSelected(active).
		Children(func() { ui.Text(c, label) })
	if active {
		toolUnderline(button, p)
	}
	return button.OnClick(clicked)
}

type flatMenuOpenKey struct{}

func flatToolMenu(c *ui.Context, p tokens, label, text string, icon *ui.SVG, build func(*ui.Menu)) ui.Element {
	button, _ := flatToolMenuState(c, p, label, text, icon, build)
	return button
}

func flatToolMenuState(c *ui.Context, p tokens, label, text string, icon *ui.SVG, build func(*ui.Menu)) (ui.Element, bool) {
	button := flatToolButton(c, p, label, text, icon)
	return button, toolbarPopoverMenu(button, p, build)
}

func flatToolButton(c *ui.Context, p tokens, label, text string, icon *ui.SVG) ui.Element {
	button := flatToolButtonBase(c, label).Height(controlHeight).Gap(4)
	button.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14).TextColor(p.theme.TextMuted)
		}
		ui.Text(c, text).SingleLine()
		ui.Text(c, "⌄").TextColor(p.theme.TextMuted)
	})
	return button
}

func flatToolButtonBase(c *ui.Context, label string) ui.Element {
	return ui.ButtonBase(c.Key(label)).Padding(0, gap).Row().AlignItems(ui.Center).Label(label).Radius(logToolbarRadius)
}

func toolbarPopoverMenu(button ui.Element, p tokens, build func(*ui.Menu)) bool {
	open := ui.Local(button, flatMenuOpenKey{}, func() bool { return false })
	button.PopoverMenuButton(build, ui.PopoverMenuButtonOptions{Open: open})
	if *open {
		button.Background(p.theme.Accent)
	}
	return *open
}

func (a *Workspace) panelAction(c *ui.Context, id commandID, glyph string) {
	label := commandLabel(id)
	reason := a.disabledFor(id, commandTarget{})
	tip := label
	if reason != "" {
		tip = reason
	}
	titleTool(c, glyph, label).Tooltip(tip).Disabled(reason != "").OnClick(func() { a.run(id, commandTarget{}) })
}

func (a *Workspace) changeTools(c *ui.Context, p tokens) {
	page := a.repo().toolPage
	panel := ui.Column(c).Fill().Background(p.panel).Children(func() {
		if page == commandLabel(openProject) {
			a.projectPanel(c, p)
			return
		}
		ui.Row(c).Height(headerHeight+4).FillWidth().Padding(0, gap).Gap(gap).AlignItems(ui.Center).Background(p.chrome).Children(func() {
			for _, id := range []commandID{showCommit, openShelf} {
				label := commandLabel(id)
				active := page == label || (page == "" && id == showCommit)
				toolTab(c, p, label, active, func() { a.run(id, commandTarget{}) })
			}
			ui.Box(c).Grow(1)
			a.panelAction(c, toggleCommit, "−")
		})
		divider(c, p)
		switch page {
		case commandLabel(openShelf):
			a.shelfPanel(c, p)
		default:
			a.commit(c, p)
		}
	})
	if panel.FocusWithin() {
		a.markShortcutScope(application.KeymapToolWindow)
	}
}

func projectFiles(repo domain.Repository) []domain.File {
	if repo.Root != "" {
		return repo.Project
	}
	files := make(map[string]domain.File)
	for _, file := range repo.Staged {
		files[file.Path] = file
	}
	for _, file := range repo.Working {
		files[file.Path] = file
	}
	result := make([]domain.File, 0, len(files))
	for _, file := range files {
		result = append(result, file)
	}
	slices.SortFunc(result, func(a, b domain.File) int { return cmp.Compare(a.Path, b.Path) })
	return result
}

type projectTreeData struct {
	children map[string][]string
	byPath   map[string]domain.File
	compact  compactProjectTree
}

func buildProjectTree(files []domain.File, directories ...string) projectTreeData {
	children := make(map[string][]string)
	byPath := make(map[string]domain.File, len(files))
	seen := make(map[string]bool)
	for _, directory := range directories {
		if directory == "" || directory == "." {
			continue
		}
		for item := directory; item != "."; item = path.Dir(item) {
			if _, exists := children[item]; !exists {
				children[item] = nil
			}
			if seen[item] {
				break
			}
			seen[item] = true
			parent := path.Dir(item)
			children[parent] = append(children[parent], item)
		}
	}
	for _, file := range files {
		byPath[file.Path] = file
		for item := file.Path; item != "."; {
			if seen[item] {
				break
			}
			seen[item] = true
			parent := path.Dir(item)
			children[parent] = append(children[parent], item)
			item = parent
		}
	}
	for _, items := range children {
		slices.SortStableFunc(items, func(a, b string) int {
			_, aDirectory := children[a]
			_, bDirectory := children[b]
			switch {
			case aDirectory && !bDirectory:
				return -1
			case bDirectory && !aDirectory:
				return 1
			default:
				return cmp.Compare(path.Base(a), path.Base(b))
			}
		})
	}
	tree := projectTreeData{children: children, byPath: byPath}
	tree.compact = tree.compactDirectories()
	return tree
}

func (a *Workspace) projectTree() projectTreeData {
	repo := a.Model.Active().Repository
	if repo.Root == "" {
		return buildProjectTree(projectFiles(repo))
	}
	return a.repo().projectTree
}

func (a *Workspace) projectPanel(c *ui.Context, p tokens) {
	r, repo := a.repo(), a.Model.Active().Repository
	tree := a.projectTree()
	children, byPath := tree.children, tree.byPath
	var compact compactProjectTree
	if r.projectCompact {
		compact = tree.compact
	}
	canLocate := false
	if entry := a.activeDocument(); entry != nil {
		_, canLocate = byPath[entry.path]
	}
	a.projectToolbar(c, p, children, canLocate)
	if len(byPath) == 0 && len(children["."]) == 0 {
		r.projectFocus = false
		ui.Text(c, "No project files").Padding(inset).TextColor(p.theme.TextMuted)
		return
	}
	if r.projectLocate != "" {
		r.project.Open.Add(".")
		for folder := path.Dir(compact.row(r.projectLocate)); folder != "."; folder = path.Dir(folder) {
			r.project.Open.Add(folder)
		}
	}
	if !r.projectReady {
		if repo.Root != "" {
			r.project.Open.Add(".")
		} else {
			for folder := range children {
				r.project.Open.Add(folder)
			}
		}
		r.projectReady = true
	}
	r.project.List.Selected = &r.projectIndex
	r.project.List.DragRows = a.projectDragRows(r, repo.Root)
	folderPrefix(c, p, &r.project)
	selectedItem := r.selectedProjectItem
	selectedFile := func() (domain.File, bool) {
		f, ok := byPath[selectedItem()]
		return f, ok
	}
	list := ui.Outline(c, &r.project, []string{"."}, func(item string) []string {
		if projected := compact.children[item]; projected != nil {
			return projected
		}
		return children[item]
	}, func(item string) {
		if file, ok := byPath[item]; ok {
			label := path.Base(item)
			if r.projectShowPaths {
				label = item
			}
			row := ui.Row(c).Height(rowHeight).Grow(1).Gap(gap).AlignItems(ui.Center).
				ContextMenu(func(m *ui.Menu) { a.fileMenu(m, "project", file) }).Children(func() {
				fileIcon(c, p, item, file.Status)
				ui.Text(c, label).Label(item).Tooltip(item).SingleLine().Ellipsis("…").
					TextColor(fileStatusColor(p, &a.Layout.VersionControl.Colors, file.Status))
			})
			if row.RowClicked() && !row.RowDoubleClicked() {
				row.SetChanged().OnChange(func() { a.run(previewProjectFile, commandTarget{source: "project", file: file}) })
			}
		} else {
			label, kind := compact.label(item), folderNode
			if item == "." {
				label = repo.Name
			}
			if tree.isModule(item) {
				kind = moduleNode
			}
			row := ui.Row(c).Height(rowHeight).Grow(1).Gap(gap).AlignItems(ui.Center).ContextMenu(func(m *ui.Menu) {
				a.projectMenu(m, commandTarget{source: "project", file: domain.File{Path: item}}, true)
			}).Children(func() {
				folderIcon(c, p, kind)
				if item == "." && repo.Root != "" {
					ui.RichText(c,
						ui.Span{Text: label, Weight: 700},
						ui.Span{Text: "  " + repo.Root, Color: p.theme.TextMuted},
					).Label("Project folder " + label).SingleLine().Ellipsis("…").MinWidth(0).Tooltip(repo.Root)
					return
				}
				name := ui.Text(c, label).Label("Project folder " + label).SingleLine().Ellipsis("…")
				if compact.starts[item] != "" {
					name.Tooltip(item)
				}
				if kind == moduleNode {
					name.Bold()
				}
			})
			a.projectDropFolder(row, p, item)
		}
	}).Grow(1).FillWidth().Label("Project tree").ContextMenu(func(m *ui.Menu) {
		if file, ok := selectedFile(); ok {
			a.fileMenu(m, "project", file)
		} else if r.projectIndex >= 0 && r.projectIndex < r.project.Rows() {
			a.projectMenu(m, commandTarget{source: "project", file: domain.File{Path: r.project.Item(r.projectIndex)}}, true)
		}
	})
	openSelectedFile := func() {
		if file, ok := selectedFile(); ok {
			a.run(openCode, commandTarget{source: "project", file: file, focusEditor: true})
		}
	}
	activateSelected := func() {
		item := selectedItem()
		if file, ok := byPath[item]; ok {
			a.run(openCode, commandTarget{source: "project", file: file, focusEditor: true})
		} else if item != "" {
			a.run(toggleProjectFolder, commandTarget{source: "project", file: domain.File{Path: item}})
		}
	}
	// MyGo submits a double-click on press, then focuses the list when the
	// row handles release. Wait for release so the press can become a drag.
	list.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind == ui.InputPointerDown || ev.Kind == ui.InputKeyDown {
			r.projectNavigation++
			r.projectLocate = ""
		}
		switch {
		case ev.Kind == ui.InputPointerDown && ev.Button == 0:
			r.projectPointerDown, r.projectPointerDragged, r.projectPointerItem = true, false, ""
		case ev.Kind == ui.InputPointerUp && ev.Button == 0:
			r.projectPointerDown = false
			if ev.Canceled {
				r.projectPointerItem = ""
			}
		case ev.Kind == ui.InputKeyDown:
			r.projectPointerDown, r.projectPointerDragged, r.projectPointerItem = false, false, ""
		}
	}).OnSubmit(func() {
		if r.projectPointerDragged {
			return
		}
		if !r.projectPointerDown {
			activateSelected()
		} else {
			r.projectPointerItem = selectedItem()
		}
	}).OnShortcut(0, ui.KeyF4, openSelectedFile)
	if !r.projectPointerDown && r.projectPointerItem != "" {
		list.SetChanged().OnChange(func() {
			item := r.projectPointerItem
			r.projectPointerItem = ""
			if selectedItem() == item {
				activateSelected()
			}
		})
	}
	if list.FocusWithin() {
		a.markShortcutScope(application.KeymapList)
	}
	if r.projectFocus {
		if r.projectIndex < 0 {
			r.projectIndex = 0
		}
		list.Focus()
		r.projectFocus = false
	}
	if r.projectLocate != "" {
		item := compact.row(r.projectLocate)
		for i := range r.project.Rows() {
			if r.project.Item(i) == item {
				r.project.List.Choose(i)
				r.project.List.ScrollTo(i, ui.Center)
				break
			}
		}
		r.projectLocate = ""
	}
	if file, ok := selectedFile(); ok {
		target := commandTarget{source: "project", file: file}
		if r.project.List.Shortcut(c, ui.Shift, ui.KeyEnter) {
			a.run(openRightSplit, target)
		}
		if r.project.List.Shortcut(c, ui.Cmd, ui.KeyD) {
			a.run(previewDiff, target)
		}
	}
	if r.projectIndex >= 0 && r.projectIndex < r.project.Rows() {
		target := commandTarget{source: "project", file: domain.File{Path: r.project.Item(r.projectIndex)}}
		list.OnShortcut(0, ui.KeyF5, func() { a.run(commandProjectCopyTo, target) }).
			OnShortcut(0, ui.KeyF6, func() { a.run(commandProjectMoveTo, target) })
		for _, binding := range []struct {
			id   commandID
			mods ui.Modifiers
			key  ui.Key
		}{
			{cutProjectFile, ui.Ctrl, ui.KeyX}, {copyProjectFile, ui.Ctrl, ui.KeyC}, {pasteProjectFile, ui.Ctrl, ui.KeyV},
			{copyProjectAbsolutePath, ui.Cmd | ui.Shift, ui.KeyC},
			{renameFile, ui.Shift, ui.KeyF6}, {deleteFile, 0, ui.KeyDelete},
		} {
			if r.project.List.Shortcut(c, binding.mods, binding.key) {
				a.run(binding.id, target)
			}
		}
	}
}

type shelfRow struct {
	entry int
	file  *domain.File
}

func (a *Workspace) shelfPanel(c *ui.Context, p tokens) {
	shelves, r := a.Model.Active().Repository.Shelf, a.repo()
	heading(c, p, "Shelved Changes", fmt.Sprintf("%d entries", len(shelves)))
	a.shelfPrompts(c)
	ui.Row(c).FillWidth().Height(headerHeight).Padding(0, gap).Gap(gap).Children(func() { a.shelfGroupToolbar(c, p) })
	ui.Row(c).Height(headerHeight).Padding(0, gap).Gap(2).AlignItems(ui.Center).Children(func() {
		commitIcon(c, expandChanges, "Expand All Shelves").Tooltip("Expand All Shelves").OnClick(func() {
			for i := range shelves {
				r.shelfExpanded[i] = true
			}
		})
		commitIcon(c, collapseChanges, "Collapse All Shelves").Tooltip("Collapse All Shelves").OnClick(func() { clear(r.shelfExpanded) })
		commitIcon(c, viewChangeOptions, "Shelf View Options").Tooltip("Shelf View Options").Menu(func(m *ui.Menu) {
			if m.Item("Show Recently Deleted").Checked(!r.hideDeletedShelf).Chosen() {
				r.hideDeletedShelf = !r.hideDeletedShelf
				r.shelfIndex = -1
			}
		})
	})
	var rows []shelfRow
	for _, deleted := range []bool{false, true} {
		if deleted && r.hideDeletedShelf {
			continue
		}
		start := len(rows)
		for i, entry := range shelves {
			if entry.Deleted != deleted || !a.shelfInGroup(entry) {
				continue
			}
			rows = append(rows, shelfRow{entry: i})
			if r.shelfExpanded[i] && !deleted {
				for j := range entry.Files {
					rows = append(rows, shelfRow{entry: i, file: &entry.Files[j]})
				}
			}
		}
		if deleted && len(rows) > start {
			rows = slices.Insert(rows, start, shelfRow{entry: -1})
		}
	}
	if len(rows) == 0 {
		ui.Text(c, "No shelved changes").Padding(inset).TextColor(p.theme.TextMuted)
		return
	}
	r.shelf.Selected = &r.shelfIndex
	r.shelf.Key = func(i int) any {
		row := rows[i]
		if row.file != nil {
			return fmt.Sprintf("%d:%s", row.entry, row.file.Path)
		}
		return row.entry
	}
	r.shelf.Header = func(i int) bool { return rows[i].entry < 0 }
	menu := func(m *ui.Menu, row shelfRow) {
		if row.entry < 0 {
			return
		}
		if row.file != nil {
			t := commandTarget{source: "shelf", file: *row.file, index: row.entry}
			t.shelfID, t.shelfOID = shelves[row.entry].ID, shelves[row.entry].OID
			a.menuGroup(m, t, previewDiff, openDiff, compareLocal, copyPath)
			if a.Model.Active().Repository.Root != "" {
				a.menu(m, previewShelfIndex, t)
			}
			m.Separator()
			partial := t
			partial.source = "shelf-file"
			a.menu(m, unshelve, partial)
			a.menu(m, createPatch, t)
			return
		}
		entry := shelves[row.entry]
		t := commandTarget{source: "shelf", index: row.entry}
		t.shelfID, t.shelfOID = entry.ID, entry.OID
		if len(entry.Files) > 0 {
			t.file = entry.Files[0]
		}
		a.shelfMenu(m, t)
	}
	list := ui.List(c, &r.shelf, len(rows), func(i int) {
		row := rows[i]
		if row.entry < 0 {
			ui.Text(c, "Recently Deleted").Height(rowHeight).Padding(0, inset).Bold().Background(p.panel)
			return
		}
		entry := shelves[row.entry]
		ui.Row(c).Height(rowHeight).Padding(0, inset, 0, gap).Gap(gap).FillWidth().AlignItems(ui.Center).
			ContextMenu(func(m *ui.Menu) { menu(m, row) }).Children(func() {
			if row.file != nil {
				ui.Box(c).Width(2 * folderIndent).Shrink(0)
				ui.Text(c, row.file.Path).Grow(1).Ellipsis("…")
				return
			}
			if entry.Deleted || len(entry.Files) == 0 {
				ui.Box(c).Width(folderIndent).Shrink(0)
			} else {
				expanded := r.shelfExpanded[row.entry]
				action := "Expand "
				if expanded {
					action = "Collapse "
				}
				arrow := ui.ButtonBase(c).Size(folderIndent, rowHeight).Center().Label(action + entry.Title).
					Role(ui.RoleDisclosure).Expanded(expanded).OnClick(func() {
					r.shelfExpanded[row.entry] = !expanded
					r.shelfIndex = i
				})
				treeChevron(c, p, arrow, expanded)
			}
			ui.Text(c, entry.Title).Grow(1).Ellipsis("…")
			if group := r.shelfGroups.Assignments[entry.ID]; group != "" {
				ui.Text(c, r.shelfGroups.Name(group)).SingleLine().Ellipsis("…").TextColor(p.theme.TextMuted)
			}
		})
	}).Grow(1).FillWidth().Label("Shelf list").ContextMenu(func(m *ui.Menu) {
		if r.shelfIndex >= 0 && r.shelfIndex < len(rows) {
			menu(m, rows[r.shelfIndex])
		}
	})
	if r.shelfIndex >= 0 && r.shelfIndex < len(rows) {
		row := rows[r.shelfIndex]
		if row.entry < 0 {
			return
		}
		t := commandTarget{source: "shelf", index: row.entry}
		t.shelfID, t.shelfOID = shelves[row.entry].ID, shelves[row.entry].OID
		if row.file != nil {
			t.source, t.file = "shelf-file", *row.file
		}
		if r.shelf.Shortcut(c, ui.Ctrl|ui.Shift, ui.KeyU) {
			a.run(unshelve, t)
		}
		if row.file == nil && r.shelf.Shortcut(c, 0, ui.KeyF2) {
			a.run(renameShelf, t)
		}
		if row.file == nil && r.shelf.Shortcut(c, 0, ui.KeyDelete) {
			a.run(deleteShelf, t)
		}
		if list.Submitted() {
			if row.file != nil {
				a.run(previewDiff, t)
			} else if entry := shelves[row.entry]; !entry.Deleted && len(entry.Files) > 0 {
				r.shelfExpanded[row.entry] = !r.shelfExpanded[row.entry]
			}
		}
		if row.file != nil && r.shelf.Shortcut(c, ui.Cmd, ui.KeyD) {
			a.run(previewDiff, t)
		}
	}
}

func (a *Workspace) consolePanel(c *ui.Context, p tokens) {
	r := a.repo()
	heading(c, p, "Mock task output", a.Model.Active().Repository.Name)
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).Padding(inset).Gap(gap).FillWidth().Children(func() {
			if len(r.console) == 0 {
				ui.Text(c, "No mock tasks recorded").TextColor(p.theme.TextMuted)
			}
			for _, line := range r.console {
				ui.Text(c, line).FontSize(p.textSize(smallText))
			}
		})
	})
}
