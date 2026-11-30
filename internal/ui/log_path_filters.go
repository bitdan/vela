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

type logPathChooserState struct {
	selected    map[string]bool
	children    map[string][]string
	directories map[string]bool
	outline     ui.OutlineState[string]
	index       int
	message     string
}

func logPathsLabel(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	if len(paths) == 1 {
		return paths[0]
	}
	return slices.Min(paths) + " + " + strconv.Itoa(len(paths)-1)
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
	chooser := &logPathChooserState{selected: make(map[string]bool), index: 0}
	for _, selected := range a.repo().logPaths {
		chooser.selected[selected] = true
	}
	a.repo().logPathChooser = chooser
	chooser.loadPaths(a.repositoryLogPaths())
	a.ensureLogFilterData()
}

func (chooser *logPathChooserState) loadPaths(paths []string) {
	previous := chooser.directories
	chooser.children, chooser.directories = make(map[string][]string), make(map[string]bool)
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
		if previous[directory] {
			continue
		}
		open := !strings.Contains(directory, "/")
		for selected := range chooser.selected {
			open = open || selected == directory || strings.HasPrefix(selected, directory+"/")
		}
		if open {
			chooser.outline.Open.Add(directory)
		}
	}
}

func logPathCheckState(chooser *logPathChooserState, name string) (state ui.CheckState, covered bool) {
	for selected := range chooser.selected {
		if strings.HasPrefix(name, selected+"/") {
			return ui.CheckOn, true
		}
	}
	if chooser.selected[name] {
		return ui.CheckOn, false
	}
	if chooser.directories[name] {
		for selected := range chooser.selected {
			if strings.HasPrefix(selected, name+"/") {
				return ui.CheckMixed, false
			}
		}
	}
	return ui.CheckOff, false
}

func setLogPathChecked(chooser *logPathChooserState, name string, checked bool) {
	chooser.message = ""
	for selected := range chooser.selected {
		if strings.HasPrefix(selected, name+"/") {
			delete(chooser.selected, selected)
		}
	}
	if checked {
		chooser.selected[name] = true
	} else {
		delete(chooser.selected, name)
	}
}

func (a *Workspace) logPathChooserDialog(c *ui.Context, p tokens) {
	r, chooser := a.repo(), a.repo().logPathChooser
	if chooser == nil {
		return
	}
	apply := func() {
		if r.logPathChooser != chooser || len(chooser.selected) == 0 {
			return
		}
		var paths []string
		for selected := range chooser.selected {
			paths = append(paths, selected)
		}
		slices.Sort(paths)
		if err := application.ValidateCommitLogFilters(domain.CommitLogSnapshot{Paths: paths}); err != nil {
			chooser.message = err.Error()
			return
		}
		r.logPathChooser = nil
		a.selectLogPaths(paths)
	}
	open := true
	ui.DialogBase(c.Key(chooser), &open, func(_, panel ui.Element) {
		panel.Width(logPathTreeWidth+2*inset).Column().Background(p.panel).Border(popupBorder, p.theme.Border).
			Radius(logToolbarRadius).Label("Select Paths to Filter by").Children(func() {
			heading(c, p, "Select Paths to Filter by", "")
			ui.Column(c).FillWidth().Padding(inset).Gap(gap).Children(func() {
				chooser.outline.List.Selected = &chooser.index
				list := ui.Outline(c, &chooser.outline, chooser.children["."], func(name string) []string {
					if chooser.directories[name] {
						return chooser.children[name]
					}
					return nil
				}, func(name string) {
					ui.Row(c).Height(rowHeight).Grow(1).MinWidth(0).Gap(gap).AlignItems(ui.Center).Children(func() {
						state, covered := logPathCheckState(chooser, name)
						ui.CheckboxState(c.Key("checked"), &state, "").Label("Select path " + name).Shrink(0).TabStop(false).KeepFocus().
							Tooltip(name).Disabled(covered).OnChange(func() { setLogPathChecked(chooser, name, state == ui.CheckOn) })
						if chooser.directories[name] {
							folderIcon(c, p, folderNode)
						} else {
							fileIcon(c, p, name, "")
						}
						ui.Text(c, path.Base(name)).Tooltip(name).SingleLine().Ellipsis("…")
					})
				}).Height(logPathTreeHeight).FillWidth().Label("Log path tree").AutoFocus().OnSubmit(apply).
					OnShortcut(0, ui.KeySpace, func() {
						if chooser.index >= 0 && chooser.index < chooser.outline.Rows() {
							name := chooser.outline.Item(chooser.index)
							if state, covered := logPathCheckState(chooser, name); !covered {
								setLogPathChecked(chooser, name, state != ui.CheckOn)
							}
						}
					})
				if len(chooser.children["."]) == 0 && r.logFilterDataRead == nil && r.logFilterDataMessage == "" {
					list.Children(func() { ui.Text(c, "No paths to select").Padding(popupRowInset).TextColor(p.theme.TextMuted) })
				}
				a.logFilterDataFeedback(c, p)
				if chooser.message != "" {
					ui.Text(c, chooser.message).FillWidth().TextColor(p.theme.Danger)
				}
				ui.Row(c).FillWidth().Gap(gap).Justify(ui.End).Children(func() {
					ui.Button(c, "Cancel").Size(filterDialogButtonWidth, controlHeight).Label("Cancel path tree filter").OnClick(func() { r.logPathChooser = nil })
					ui.PrimaryButton(c, "OK").Size(filterDialogButtonWidth, controlHeight).Label("Apply path tree filter").Disabled(len(chooser.selected) == 0).OnClick(apply)
				})
			})
		})
	})
	if !open {
		r.logPathChooser = nil
	}
}
