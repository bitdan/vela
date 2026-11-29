package ui

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

type logViewOptions struct {
	root, timestamps, refsLeft, hideTags, expandedRefs bool
	hideAuthor, hideDate, showHash                     bool
	noMyHighlight, noMergeHighlight, noBranchHighlight bool
}

const (
	logSortIcon   commandID = "history.sort"
	logViewIcon   commandID = "history.view"
	logSearchIcon commandID = "history.search"
)

func logToolbarRow(c *ui.Context) ui.Element {
	return ui.Row(c).FillWidth().Height(logToolbarHeight).Gap(logToolbarGap).AlignItems(ui.Center)
}

func logTextFilter(c *ui.Context, value *string, label string) ui.Element {
	return ui.TextInput(c, value).Label(label).Placeholder("Text or hash")
}

func logFilterLabel(title, value string) string {
	if value == "" {
		return title
	}
	return title + " •"
}

func logColumnsMenu(m *ui.Menu, v *logViewOptions) {
	m.Submenu("Columns", func(sub *ui.Menu) {
		logCheckInverted(sub, "Author", &v.hideAuthor)
		logCheckInverted(sub, "Date", &v.hideDate)
		logCheck(sub, "Hash", &v.showHash)
	})
}

func (a *Workspace) logFilters(c *ui.Context, p tokens, width float32) {
	r, repo := a.repo(), a.Model.Active().Repository
	var branchAnchor, userAnchor, pathsAnchor, goToAnchor ui.Element
	var latest time.Time
	if len(repo.History) != 0 {
		latest = repo.History[0].Timestamp
	}
	filters := []logFilterControl{
		{name: "Branch", value: logBranchValuesLabel(r.logBranches), menu: a.logBranchMenu, clear: func() { a.selectLogBranches(nil) }},
		{name: "User", value: logUsersLabel(r.logUsers), menu: func(m *ui.Menu, button ui.Element) { a.logUserMenu(m, button) }, clear: func() { a.selectLogUsers(nil) }},
		{name: "Date", value: r.logDate.preset, menu: func(m *ui.Menu, button ui.Element) { a.logDateMenu(m, button, latest) }, clear: func() {
			r.logDate = logDateRange{}
			a.applyMainLogFilterSelection()
		}, disabled: latest.IsZero(), tooltip: logDateTooltip(latest)},
		{name: "Paths", value: logPathsLabel(r.logPaths), menu: a.logPathsMenu, clear: func() { a.selectLogPaths(nil) }},
	}
	const rightWidth = 4*logActionSize + 3*logToolbarGap
	searchWidth := min(float32(logSearchMinWidth), width-logActionSize-logToolbarGap)
	compactSearch := searchWidth < logSearchNarrowWidth
	if compactSearch {
		searchWidth = 0
		if r.logSearchFocus {
			r.logText.compactOpen = true
		}
	} else {
		r.logText.compactOpen = false
	}
	showRight := width >= searchWidth+rightWidth+logActionSize+2*logToolbarGap
	room := width - searchWidth - logToolbarGap
	if showRight {
		room -= rightWidth + logToolbarGap
	}
	full := float32(logActionSize + logToolbarGap)
	for _, filter := range filters {
		full += filter.width(c) + logToolbarGap
	}
	shown := len(filters)
	overflow := compactSearch || !showRight || room < full
	if overflow {
		shown = 0
		room -= logActionSize + logToolbarGap
		for _, filter := range filters {
			needed := filter.width(c) + logToolbarGap
			if needed > room {
				break
			}
			room -= needed
			shown++
		}
	}
	showSort := !overflow || showRight && shown == len(filters) && room >= logActionSize+logToolbarGap
	menuOpen := false
	logToolbarRow(c).Label("Log toolbar").Children(func() {
		if !compactSearch {
			menuOpen = a.mainLogSearchField(c, p, searchWidth)
		}
		for _, filter := range filters[:shown] {
			button := filter.button(c, p)
			if filter.disabled {
				button.Disabled(true)
			}
			if filter.tooltip != "" {
				button.Tooltip(filter.tooltip)
			}
			if toolbarPopoverMenu(button, p, func(m *ui.Menu) {
				filter.clearMenu(m, button)
				filter.menu(m, button)
			}) {
				menuOpen = true
			}
			switch filter.name {
			case "Branch":
				branchAnchor = button
			case "User":
				userAnchor = button
			case "Paths":
				pathsAnchor = button
			}
		}
		if showSort {
			button := logToolbarIcon(c, logSortIcon, "Log Sort").Tooltip("Sort and graph options")
			menuOpen = toolbarPopoverMenu(button, p, func(m *ui.Menu) { a.logSortMenu(m, button) }) || menuOpen
		}
		if overflow {
			button := logCompactIcon(c, p, "More Log Actions", logOverflowGlyph).Tooltip("More Log Actions")
			if toolbarPopoverMenu(button, p, func(m *ui.Menu) {
				for _, filter := range filters[shown:] {
					if filter.disabled {
						m.Item(filter.name).Disabled(true).Tooltip(filter.tooltip)
						continue
					}
					m.Submenu(filter.name, func(sub *ui.Menu) {
						filter.clearMenu(sub, button)
						filter.menu(sub, button)
					})
				}
				if !showSort {
					m.Submenu("Log Sort", func(sub *ui.Menu) { a.logSortMenu(sub, button) })
				}
				if !showRight {
					a.menuNamed(m, refreshLog, commandTarget{}, "Refresh Log", "")
					a.menu(m, cherryPick, commandTarget{})
					m.Submenu("Log View Options", a.logViewMenu)
					a.menu(m, goToLogRef, commandTarget{})
				}
				a.menu(m, focusLogText, commandTarget{})
			}) {
				menuOpen = true
			}
			if !branchAnchor.Valid() {
				branchAnchor = button
			}
			if !userAnchor.Valid() {
				userAnchor = button
			}
			if !pathsAnchor.Valid() {
				pathsAnchor = button
			}
			goToAnchor = button
			if compactSearch {
				built := false
				ui.Popover(c, button, &r.logText.compactOpen, func() {
					a.mainLogSearchField(c, p, logSearchMinWidth)
					built = true
				})
				if !built {
					a.observeLogTextFocus(button, false)
				}
			}
		}
		ui.Box(c).MinWidth(0).Grow(1)
		if showRight {
			a.logToolbarAction(c, refreshLog, "Refresh Log", commandTarget{})
			a.logToolbarAction(c, cherryPick, "Cherry-Pick", commandTarget{})
			if toolbarPopoverMenu(logToolbarIcon(c, logViewIcon, "Log View Options").Tooltip("Log View Options"), p, a.logViewMenu) {
				menuOpen = true
			}
			goToAnchor = logToolbarIcon(c, logSearchIcon, commandLabel(goToLogRef)).Tooltip(commandLabel(goToLogRef)).
				OnClick(func() { a.run(goToLogRef, commandTarget{}) })
		}
		if menuOpen {
			a.closeLogFilterPopups()
		}
		selectorAnchor := branchAnchor
		if r.logSelector != nil && r.logSelector.kind == logUserSelector {
			selectorAnchor = userAnchor
		}
		a.logValueSelectorPopover(c, p, selectorAnchor)
		a.logPathEditorPopover(c, p, pathsAnchor)
		a.logPathChooserDialog(c, p)
		a.logDateDialog(c, p, latest)
		a.logGoToPopover(c, goToAnchor)
	})
}

type logFilterControl struct {
	name, value string
	menu        func(*ui.Menu, ui.Element)
	clear       func()
	disabled    bool
	tooltip     string
}

func (f logFilterControl) title() string {
	if f.value != "" {
		return f.name + ":"
	}
	return f.name
}

func logTextWidth(c *ui.Context, text string) float32 {
	width, _ := c.MeasureText(0, ui.Span{Text: text})
	return float32(math.Ceil(float64(width)))
}

func (f logFilterControl) valueWidth(c *ui.Context) float32 {
	return min(logFilterValueWidth, logTextWidth(c, f.value))
}

func (f logFilterControl) width(c *ui.Context) float32 {
	width := logTextWidth(c, f.title()) + 2*gap
	if f.value == "" {
		return width + logToolbarGap + logToolbarIconSize
	}
	return width + logToolbarGap + f.valueWidth(c) + logActionSize
}

func (f logFilterControl) button(c *ui.Context, p tokens) ui.Element {
	var button ui.Element
	ui.Row(c.Key(f.name)).Height(logActionSize).Width(f.width(c)).Shrink(0).AlignItems(ui.Center).Children(func() {
		button = flatToolButtonBase(c, f.name).Height(logActionSize).Gap(logToolbarGap).Grow(1).MinWidth(0).
			Children(func() {
				ui.Text(c, f.title()).SingleLine().Shrink(0)
				if f.value == "" {
					ui.Icon(c, logChevronGlyph).Size(logToolbarIconSize, logToolbarIconSize).TextColor(p.theme.TextMuted)
				} else {
					ui.Text(c, f.value).Label("Active " + f.name + " filter").Width(f.valueWidth(c)).
						SingleLine().Ellipsis("…").Tooltip(f.value)
				}
			})
		if f.value != "" {
			logCompactIcon(c, p, "Clear "+f.name+" filter", logClearGlyph).Tooltip("Clear " + f.name + " filter").OnClick(f.clear)
		}
	})
	return button
}

func (f logFilterControl) clearMenu(m *ui.Menu, button ui.Element) {
	if f.value != "" && m.Item("Clear "+f.name+" filter").Chosen() {
		button.SetChanged().OnChange(f.clear)
	}
}

func (a *Workspace) logToolbarAction(c *ui.Context, id commandID, label string, target commandTarget) {
	reason := a.disabledFor(id, target)
	tip := label
	if reason != "" {
		tip += " — " + reason
	}
	logToolbarIcon(c, id, label).Disabled(reason != "").Tooltip(tip).Shrink(0).
		OnClick(func() { a.run(id, target) })
}

func (a *Workspace) logSortMenu(m *ui.Menu, button ui.Element) {
	r := a.repo()
	m.Item("Sort").Disabled(true)
	logRadioSort := func(label string, topological bool) {
		if m.Item(label).Radio(r.logTopo == topological).Chosen() {
			r.logTopo = topological
		}
	}
	logRadioSort("By Commit Date", false)
	logRadioSort("Topologically", true)
	m.Separator()
	m.Item("Options").Disabled(true)
	if m.Item("First Parent").Checked(r.logFirstParent).Chosen() {
		button.SetChanged().OnChange(func() {
			r.logFirstParent = !r.logFirstParent
			if a.Model.Active().Repository.Root != "" {
				a.restartLogTextQuery()
			}
		})
	}
	logCheck(m, "No Merges", &r.logNoMerges)
}

func (a *Workspace) logViewMenu(m *ui.Menu) {
	v := &a.repo().logView
	m.Item("Show").Disabled(true)
	logCheck(m, "Root Names", &v.root)
	logCheckInverted(m, "Compact References View", &v.expandedRefs)
	logCheckInverted(m, "Tag Names", &v.hideTags)
	m.Item("Long Edges").Disabled(true).Tooltip("Available with the full history graph")
	logCheck(m, "Commit Timestamp", &v.timestamps)
	logCheck(m, "References on the Left", &v.refsLeft)
	logColumnsMenu(m, v)
	m.Separator()
	m.Item("Highlight").Disabled(true)
	logCheckInverted(m, "My Commits", &v.noMyHighlight)
	logCheckInverted(m, "Merge Commits", &v.noMergeHighlight)
	logCheckInverted(m, "Current Branch", &v.noBranchHighlight)
	m.Item("Not Cherry-Picked Commits").Disabled(true).Tooltip("Requires real commit ancestry")
}

func (a *Workspace) logGoToPopover(c *ui.Context, anchor ui.Element) {
	s := &a.repo().logText
	ui.Popover(c, anchor, &s.goToOpen, func() {
		ui.Column(c).Width(logFilterPopupWidth).Gap(logToolbarGap).Children(func() {
			ui.Text(c, "Enter hash or branch/tag name:").Bold()
			ui.TextInput(c, &s.goToText).FillWidth().Label("Hash, branch or tag").AutoFocus().
				OnSubmit(func() { a.navigateLogRef(s.goToText) })
			if s.goToError != "" {
				ui.Text(c, s.goToError).FillWidth()
			}
		})
	})
}
func logCheck(m *ui.Menu, label string, target *bool) {
	if m.Item(label).Checked(*target).Chosen() {
		*target = !*target
	}
}

func logCheckInverted(m *ui.Menu, label string, target *bool) {
	if m.Item(label).Checked(!*target).Chosen() {
		*target = !*target
	}
}

func addLogValue(values []string, value string) []string {
	if value != "" && !slices.Contains(values, value) {
		return append(values, value)
	}
	return values
}
