package ui

import (
	"github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

const logSearchOptionsIcon commandID = "history.search-options"

const (
	comparisonSearchOptions = iota
	comparisonUserFilter
	comparisonDateFilter
	comparisonPathsFilter
	comparisonFilterCount
)

func (a *Workspace) applyComparisonSideFilter(s *branchComparisonDialog, side *comparisonSide, index int, clear bool) {
	filter := side.draft
	if clear {
		filter = domain.ComparisonLogFilter{}
	}
	if err := application.ValidateComparisonLogFilter(filter); err != nil {
		side.filterMessage = "Filters not applied · " + err.Error()
		return
	}
	stopRead(&side.request)
	stopRead(&side.details)
	s.filters[index], side.comparison.Filter, side.draft = filter, filter, filter
	side.filterPopovers = [comparisonFilterCount]bool{}
	side.filterMessage, side.message, side.detailMessage, side.revision = "", "", "", ""
	side.commits, side.graph, side.files = nil, nil, nil
	side.chosen.Clear()
	side.groups, side.fileSources, side.restore = nil, nil, nil
	side.restoreFile, side.restoreSource = "", ""
	side.closedGroups = nil
	side.list, side.fileList = ui.ListState{}, ui.ListState{}
	side.selected, side.file, side.parent = -1, -1, 0
	side.more, side.filesReady = true, false
	a.loadComparisonSide(s, side)
}

func (a *Workspace) comparisonFilterControls(c *ui.Context, p tokens, side *comparisonSide, target commandTarget, label string) {
	apply := func() { a.run(applyComparisonFilters, target) }
	logTextFilter(c, &side.draft.Message, "Comparison message filter "+label).
		Width(logSearchMinWidth).Height(logToolbarHeight).
		Tooltip("Commit message · Enter to apply · Open Search Options to enter a hash").OnSubmit(apply)
	input := func(field, placeholder string, value *string) ui.Element {
		return ui.TextInput(c, value).Label("Comparison " + field + " " + label).
			Placeholder(placeholder).FillWidth().OnSubmit(apply)
	}
	options := logToolbarIcon(c, logSearchOptionsIcon, "Comparison search options "+label).Tooltip("Search Options")
	a.comparisonFilterPopover(c, p, side, target, label, comparisonSearchOptions, options, func() ui.Element {
		first := input("hash filter", "Hash (4–64 hex digits)", &side.draft.Hash)
		ui.Checkbox(c, &side.draft.Regex, "Regex").Label("Comparison regex " + label)
		ui.Checkbox(c, &side.draft.CaseSensitive, "Match case").Label("Comparison match case " + label)
		return first
	})
	filter := side.comparison.Filter
	filterButton := func(name, value string) ui.Element {
		return flatToolButton(c, p, name+" "+label, logFilterLabel(name, value), nil).Height(logActionSize)
	}
	a.comparisonFilterPopover(c, p, side, target, label, comparisonUserFilter, filterButton("User", filter.Author), func() ui.Element {
		return input("author filter", "Author or email", &side.draft.Author)
	})
	a.comparisonFilterPopover(c, p, side, target, label, comparisonDateFilter, filterButton("Date", filter.Since+filter.Until), func() ui.Element {
		first := input("start date", "From YYYY-MM-DD", &side.draft.Since).Tooltip("Inclusive committer date, UTC")
		input("end date", "To YYYY-MM-DD", &side.draft.Until).Tooltip("Inclusive committer date, UTC")
		return first
	})
	a.comparisonFilterPopover(c, p, side, target, label, comparisonPathsFilter, filterButton("Paths", filter.Path), func() ui.Element {
		return input("path filter", "File or folder", &side.draft.Path).
			Tooltip("Literal repository-relative file or directory")
	})
}

func (a *Workspace) comparisonFilterPopover(c *ui.Context, p tokens, side *comparisonSide, target commandTarget, label string, index int, anchor ui.Element, fields func() ui.Element) {
	open := &side.filterPopovers[index]
	anchor.Role(ui.RoleDisclosure).Expanded(*open).OnClick(func() {
		next := !*open
		side.filterPopovers = [comparisonFilterCount]bool{}
		*open = next
	})
	if *open {
		anchor.Background(p.theme.Accent)
	}
	var first ui.Element
	ui.Popover(c, anchor, open, func() {
		ui.Column(c).Width(logFilterPopupWidth).Gap(gap).Children(func() {
			first = fields()
			if side.filterMessage != "" {
				ui.Text(c, side.filterMessage).FillWidth().TextColor(p.theme.Danger)
			}
			ui.Row(c).FillWidth().Gap(gap).Children(func() {
				for _, button := range []struct {
					id   commandID
					text string
				}{{applyComparisonFilters, "Apply"}, {clearComparisonFilters, "Clear Filters"}} {
					ui.Button(c.Key(string(button.id)), button.text).Height(controlHeight).
						Label(commandLabel(button.id) + " " + label).OnClick(func() { a.run(button.id, target) })
				}
			})
		})
	})
	// Let MyGo record the opener before focus moves into the overlay.
	first.AutoFocus()
}
