package ui

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

type logPathEditorState struct {
	text, message string
}

type logPathChooserState struct {
	selected    map[string]bool
	children    map[string][]string
	directories map[string]bool
	outline     ui.OutlineState[string]
	index       int
}

func logPathsLabel(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	if len(paths) == 1 {
		return paths[0]
	}
	return paths[0] + " + " + strconv.Itoa(len(paths)-1)
}

func logPathSelected(scopes []string, name string) bool {
	return slices.ContainsFunc(scopes, func(scope string) bool {
		return name == scope || strings.HasPrefix(name, scope+"/")
	})
}

func (a *Workspace) selectLogPaths(values []string) {
	r := a.repo()
	r.logPaths = slices.Clone(values)
	if len(values) != 0 {
		r.logRecentPaths = rememberLogGroup(r.logRecentPaths, values)
	}
	a.applyMainLogFilterSelection()
}

func (a *Workspace) logPathsMenu(m *ui.Menu, button ui.Element) {
	r := a.repo()
	deferMenuAction := func(action func()) { button.SetChanged().OnChange(action) }
	if m.Item("Select…").Chosen() {
		deferMenuAction(a.openLogPathEditor)
	}
	if m.Item("Select in Tree…").Chosen() {
		deferMenuAction(a.openLogPathChooser)
	}
	if len(r.logRecentPaths) != 0 {
		m.Separator()
		m.Item("Recent").Disabled(true)
		for _, recent := range r.logRecentPaths {
			values := slices.Clone(recent)
			if m.Item(logPathsLabel(values)).Chosen() {
				deferMenuAction(func() { a.selectLogPaths(values) })
			}
		}
	}
}

func (a *Workspace) openLogPathEditor() {
	a.closeLogFilterPopups()
	a.repo().logPathEditor = &logPathEditorState{text: strings.Join(a.repo().logPaths, "\n")}
}

func parseLogPathEditor(text string) []string {
	var paths []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		line = strings.ReplaceAll(line, "\\", "/")
		if len(line) > 1 {
			line = strings.TrimSuffix(line, "/")
		}
		if !slices.Contains(paths, line) {
			paths = append(paths, line)
		}
	}
	return paths
}

func (a *Workspace) applyLogPathEditor() {
	r, editor := a.repo(), a.repo().logPathEditor
	if editor == nil {
		return
	}
	paths := parseLogPathEditor(editor.text)
	if err := application.ValidateCommitLogFilters(domain.CommitLogSnapshot{Paths: paths}); err != nil {
		editor.message = err.Error()
		return
	}
	r.logPathEditor = nil
	a.selectLogPaths(paths)
}

func (a *Workspace) logPathEditorPopover(c *ui.Context, p tokens, anchor ui.Element) {
	r, editor := a.repo(), a.repo().logPathEditor
	if editor == nil {
		return
	}
	open := true
	ui.PopoverBase(c, anchor, &open, func(panel ui.Element) {
		logFilterPopoverPanel(panel, p, logFilterPopupWidth, "Paths filter editor").Children(func() {
			ui.TextArea(c, &editor.text).Height(logFilterEditorHeight).FillWidth().Label("Filter by path").Placeholder("Repository-relative paths, one per line").AutoFocus()
			ui.Text(c, "One path per line · Ctrl+Enter to apply").FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
			if editor.message != "" {
				ui.Text(c, editor.message).FillWidth().TextColor(p.theme.Danger)
			}
			logFilterApplyButtons(c, "Paths", func() { r.logPathEditor = nil }, a.applyLogPathEditor)
			panel.OnShortcut(ui.Cmd, ui.KeyEnter, a.applyLogPathEditor)
		})
	})
	if !open {
		r.logPathEditor = nil
	}
}

func (a *Workspace) repositoryLogPaths() []string {
	r, repo := a.repo(), a.Model.Active().Repository
	paths := slices.Clone(r.logFilterData.Paths)
	for _, file := range repo.Project {
		paths = append(paths, file.Path)
	}
	paths = append(paths, repo.ProjectDirectories...)
	paths = append(paths, r.logFilePaths...)
	slices.Sort(paths)
	return slices.Compact(paths)
}

func (a *Workspace) openLogPathChooser() {
	a.closeLogFilterPopups()
	a.ensureLogFilterData()
	paths := a.repositoryLogPaths()
	chooser := &logPathChooserState{selected: make(map[string]bool), children: make(map[string][]string), directories: make(map[string]bool), index: -1}
	for _, selected := range a.repo().logPaths {
		chooser.selected[selected] = true
	}
	addChild := func(parent, child string) {
		if !slices.Contains(chooser.children[parent], child) {
			chooser.children[parent] = append(chooser.children[parent], child)
		}
	}
	for _, name := range paths {
		if !application.ValidProjectSearchPath(name) {
			continue
		}
		parts := strings.Split(name, "/")
		parent := "."
		for index, part := range parts {
			node := part
			if parent != "." {
				node = parent + "/" + part
			}
			addChild(parent, node)
			if index < len(parts)-1 {
				chooser.directories[node] = true
			}
			parent = node
		}
	}
	for parent := range chooser.children {
		slices.SortFunc(chooser.children[parent], func(left, right string) int {
			if chooser.directories[left] != chooser.directories[right] {
				if chooser.directories[left] {
					return -1
				}
				return 1
			}
			return strings.Compare(strings.ToLower(path.Base(left)), strings.ToLower(path.Base(right)))
		})
	}
	for directory := range chooser.directories {
		if !strings.Contains(directory, "/") || slices.ContainsFunc(a.repo().logPaths, func(selected string) bool {
			return selected == directory || strings.HasPrefix(selected, directory+"/")
		}) {
			chooser.outline.Open.Add(directory)
		}
	}
	a.repo().logPathChooser = chooser
}

func logPathCheckState(chooser *logPathChooserState, name string) ui.CheckState {
	for selected := range chooser.selected {
		if name == selected || strings.HasPrefix(name, selected+"/") {
			return ui.CheckOn
		}
	}
	if chooser.directories[name] {
		for selected := range chooser.selected {
			if strings.HasPrefix(selected, name+"/") {
				return ui.CheckMixed
			}
		}
	}
	return ui.CheckOff
}

func setLogPathChecked(chooser *logPathChooserState, name string, checked bool) {
	if checked {
		for selected := range chooser.selected {
			if strings.HasPrefix(selected, name+"/") || strings.HasPrefix(name, selected+"/") {
				delete(chooser.selected, selected)
			}
		}
		chooser.selected[name] = true
		return
	}
	for selected := range chooser.selected {
		if selected == name || strings.HasPrefix(selected, name+"/") || strings.HasPrefix(name, selected+"/") {
			delete(chooser.selected, selected)
		}
	}
}

func (a *Workspace) logPathChooserDialog(c *ui.Context, p tokens) {
	r, chooser := a.repo(), a.repo().logPathChooser
	if chooser == nil {
		return
	}
	open := true
	ui.DialogBase(c, &open, func(_, panel ui.Element) {
		panel.Width(logPathChooserWidth).Column().Background(p.panel).Border(logSearchContentInset, p.theme.Border).
			Radius(logToolbarRadius).Label("Select Paths to Filter by").Children(func() {
			heading(c, p, "Select Paths to Filter by", "")
			ui.Column(c).FillWidth().Padding(gap).Gap(gap).Children(func() {
				chooser.outline.List.Selected = &chooser.index
				ui.Outline(c, &chooser.outline, chooser.children["."], func(name string) []string {
					if chooser.directories[name] {
						return chooser.children[name]
					}
					return nil
				}, func(name string) {
					state := logPathCheckState(chooser, name)
					ui.CheckboxState(c.Key("checked"), &state, path.Base(name)).Label("Select path " + name).Grow(1).
						Tooltip(name).OnChange(func() { setLogPathChecked(chooser, name, state == ui.CheckOn) })
				}).Height(logPathChooserHeight).FillWidth().Label("Log path tree")
				ui.Text(c, strconv.Itoa(len(chooser.selected))+" selected").FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
				ui.Row(c).FillWidth().Gap(gap).Justify(ui.End).Children(func() {
					ui.Button(c, "Cancel").Label("Cancel path tree filter").OnClick(func() { r.logPathChooser = nil })
					ui.PrimaryButton(c, "OK").Label("Apply path tree filter").Disabled(len(chooser.selected) == 0).OnClick(func() {
						var paths []string
						for selected := range chooser.selected {
							paths = append(paths, selected)
						}
						slices.Sort(paths)
						r.logPathChooser = nil
						a.selectLogPaths(paths)
					})
				})
			})
		})
	})
	if !open {
		r.logPathChooser = nil
	}
}
