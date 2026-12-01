package ui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type logFilterKind uint8

const (
	logBranchFilter logFilterKind = iota
	logUserFilter
	logDateFilter
	logPathsFilter
	logFilterCount
)

func (kind logFilterKind) title() string {
	return [...]string{"Branch", "User", "Date", "Paths"}[kind]
}

type logFilterAction struct {
	label, tooltip     string
	ref                string
	heading            bool
	checkable, checked bool
	children           []logFilterAction
	apply              func()
}

var logFilterCheckIcon = changeIcon("M3 8l3 3 7-7")

type logFilterRow struct {
	logFilterAction
	hit speedSearchHit
}

func (row logFilterRow) height() float32 {
	if !row.heading {
		return rowHeight
	}
	if row.label == "" {
		return popupSeparatorHeight
	}
	return popupSectionHeight
}

type logFilterMenuPage struct {
	query, appliedQuery string
	selected            int
	list                ui.ListState
}

type logFilterMenuState struct {
	kind       logFilterKind
	main       logFilterMenuPage
	childLabel string
	child      *logFilterMenuPage
}

func (a *Workspace) closeLogFilterPopups() {
	r := a.repo()
	r.logFilterMenu, r.logFilterEditor, r.logPathChooser = nil, nil, nil
	r.datePicker.open, r.logText.goToOpen, r.logText.compactOpen = false, false, false
}

func (a *Workspace) openLogFilterMenu(kind logFilterKind) {
	wasOpen := a.repo().logFilterMenu != nil && a.repo().logFilterMenu.kind == kind
	a.closeLogFilterPopups()
	if wasOpen {
		return
	}
	a.repo().logFilterMenu = &logFilterMenuState{kind: kind, main: logFilterMenuPage{selected: -1}}
	if kind == logUserFilter {
		a.ensureLogFilterData()
	}
}

func (a *Workspace) applyMainLogFilterSelection() {
	r := a.repo()
	r.log.ScrollTo(0, ui.Start)
	if a.Model.Active().Repository.Root != "" {
		a.restartLogTextQuery()
	} else {
		r.lastQuery = ""
	}
}

func logFilterPopoverPanel(panel ui.Element, p tokens, width float32, label string) ui.Element {
	return panel.Width(width).Padding(popupInset).Column().Background(p.panel).
		Border(popupBorder, p.theme.Border).Radius(logToolbarRadius).Label(label)
}

func (a *Workspace) logFilterDataFeedback(c *ui.Context, p tokens) {
	r := a.repo()
	switch {
	case r.logFilterDataMessage != "":
		ui.Text(c, r.logFilterDataMessage).FillWidth().Padding(popupInset).TextColor(p.theme.Danger)
		ui.Button(c, "Retry").Height(logActionSize).Label("Retry Log filter choices").KeepFocus().OnClick(a.ensureLogFilterData)
	case r.logFilterDataRead != nil:
		ui.Text(c, "Loading Log filter choices…").Padding(popupInset).TextColor(p.theme.TextMuted)
	}
}

func (a *Workspace) logFilterMenuPopover(c *ui.Context, p tokens, anchor ui.Element, filter logFilterControl, latest time.Time) {
	r, state := a.repo(), a.repo().logFilterMenu
	open := true
	popover := ui.PopoverBase(c.Key(state), anchor, &open, func(panel ui.Element) {
		var width float32
		switch state.kind {
		case logBranchFilter:
			width = logBranchMenuWidth
		case logUserFilter:
			width = logUserMenuWidth
		}
		a.logFilterMenuPage(c, p, panel, state, &state.main, width, state.kind.title()+" filter actions",
			a.logFilterActions(state.kind, state.main.query != "", latest), filter)
	})
	if !open && r.logFilterMenu == state {
		r.logFilterMenu = nil
		if !popover.PressedOutside() {
			anchor.Focus()
		}
	}
}

func filterLogActions(actions []logFilterAction, query string) []logFilterRow {
	var rows []logFilterRow
	var heading *logFilterAction
	for _, action := range actions {
		if action.heading {
			heading = &action
			continue
		}
		hit := matchPopupSpeedSearch(action.label, query)
		if !hit.found {
			continue
		}
		if heading != nil {
			rows = append(rows, logFilterRow{logFilterAction: *heading})
			heading = nil
		}
		rows = append(rows, logFilterRow{action, hit})
	}
	return rows
}

func (a *Workspace) logFilterMenuPage(c *ui.Context, p tokens, panel ui.Element, state *logFilterMenuState, page *logFilterMenuPage, minWidth float32, label string, actions []logFilterAction, filter logFilterControl) {
	main := page == &state.main
	rows := filterLogActions(actions, page.query)
	if page.appliedQuery != page.query || page.selected < 0 || page.selected >= len(rows) {
		page.appliedQuery, page.selected = page.query, -1
		page.list = ui.ListState{}
		prefix := strings.ToLower(page.query)
		best := -1
		for index, row := range rows {
			if row.heading {
				continue
			}
			label := strings.ToLower(row.label)
			if label == prefix {
				page.selected = index
				break
			}
			rank := 0
			if strings.HasPrefix(label, prefix) {
				rank = 1
			}
			if rank > best {
				best, page.selected = rank, index
			}
		}
		if page.selected >= 0 {
			page.list.ScrollIntoView(page.selected)
		}
	}
	width, height := minWidth, float32(0)
	rowInset := float32(2*(popupInset+popupBorder+popupRowInset) + gap)
	r := a.repo()
	pathIcons := state.kind == logPathsFilter && len(r.logRecentPaths) != 0
	if state.kind == logBranchFilter {
		rowInset += 2 * logActionSize
	} else if pathIcons {
		rowInset += logActionSize
	}
	for _, row := range rows {
		if width < logFilterMenuMaxWidth {
			width = max(width, logTextWidth(c, row.label)+rowInset)
		}
		height += row.height()
	}
	const clearHint = "Press Delete to clear the filter"
	if main && filter.value != "" {
		width = max(width, logTextWidth(c, clearHint)+rowInset)
	}
	if len(rows) == 0 {
		width = max(width, logTextWidth(c, "No matching actions")+rowInset)
		height = rowHeight
	}
	windowWidth, windowHeight := c.Size()
	width = min(width, logFilterMenuMaxWidth, windowWidth-2*popupInset)
	choose := func(row logFilterRow) {
		if r.logFilterMenu != state {
			return
		}
		if len(row.children) != 0 {
			state.childLabel, state.child = row.label, &logFilterMenuPage{selected: -1}
		} else if row.apply != nil {
			r.logFilterMenu = nil
			row.apply()
		}
	}
	activate := func(submenuOnly bool) {
		if page.selected < 0 || page.selected >= len(rows) {
			return
		}
		row := rows[page.selected]
		if !submenuOnly || len(row.children) != 0 {
			choose(row)
		}
	}
	logFilterPopoverPanel(panel, p, width, label).Children(func() {
		if page.query != "" {
			color := p.theme.Text
			if len(rows) == 0 {
				color = p.theme.Danger
			}
			ui.Row(c).FillWidth().Height(logToolbarHeight).Padding(0, popupRowInset).Gap(gap).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, commitIcons[logSearchIcon]).Size(logToolbarIconSize, logToolbarIconSize).TextColor(p.theme.TextMuted).Shrink(0)
				ui.Text(c, page.query).Label("Filter speed search").TextColor(color).MinWidth(0).SingleLine().Ellipsis("…")
			})
			divider(c, p)
		}
		page.list.Selected = &page.selected
		page.list.Header = func(i int) bool { return rows[i].heading }
		page.list.Key = func(i int) any { return i }
		list := ui.List(c.Key(page), &page.list, len(rows), func(i int) {
			row := rows[i]
			if row.heading {
				ui.Row(c).Height(row.height()).FillWidth().Padding(0, popupRowInset).Gap(gap).Background(p.panel).AlignItems(ui.Center).Children(func() {
					if row.label != "" {
						ui.Text(c, row.label).FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
					}
					ui.Box(c).Height(popupBorder).Grow(1).Background(p.theme.Border)
				})
				return
			}
			a.logFilterActionRow(c, p, state, row, filter, pathIcons, func() {
				page.selected = i
				choose(row)
			})
		}).FillWidth().Height(min(height, popupRowLimit*rowHeight, windowHeight/2)).
			Label(label).AutoFocus().OnSubmit(func() { activate(false) }).
			OnShortcut(0, ui.KeyRight, func() { activate(true) }).
			HandleInput(func(event ui.InputEvent) bool {
				if event.Kind != ui.InputText {
					return false
				}
				return appendPopupSearch(&page.query, event.Text)
			})
		if len(rows) == 0 {
			list.Children(func() {
				ui.Row(c).Height(rowHeight).Padding(0, popupRowInset).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "No matching actions").TextColor(p.theme.TextMuted)
				})
			})
		}
		if page.query != "" {
			list.OnShortcut(0, ui.KeyBackspace, func() { backspacePopupSearch(&page.query) }).
				OnShortcut(0, ui.KeyEscape, func() { page.query = "" })
		} else if !main {
			list.OnShortcut(0, ui.KeyLeft, func() { state.child = nil })
		}
		if main && state.kind == logUserFilter {
			a.logFilterDataFeedback(c, p)
		}
		if main && filter.value != "" {
			divider(c, p)
			ui.Text(c, clearHint).Padding(popupInset).FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
		}
		panel.OnShortcut(0, ui.KeyDelete, func() {
			if r.logFilterMenu == state && filter.value != "" {
				r.logFilterMenu = nil
				filter.clear()
			}
		})
	})
}

func (a *Workspace) logFilterActionRow(c *ui.Context, p tokens, state *logFilterMenuState, row logFilterRow, filter logFilterControl, pathIcons bool, choose func()) {
	control := ui.Row(c).Height(rowHeight).FillWidth().AlignItems(ui.Center).Padding(0, popupRowInset)
	control.Children(func() {
		if state.kind == logBranchFilter {
			if row.ref == "" || row.label == "HEAD" {
				ui.Box(c).Size(logActionSize, logActionSize).Shrink(0).Center().Children(func() {
					if row.label == "HEAD" {
						ui.Icon(c, favoriteIcon).Size(logToolbarIconSize, logToolbarIconSize).TextColor(p.favorite)
					}
				})
			} else {
				a.branchFavoriteButton(c, p, row.ref, row.label, control.Hovered(), nil, p.theme.TextMuted)
			}
		}
		action := ui.ButtonBase(c).FillHeight().Grow(1).MinWidth(0).Row().AlignItems(ui.Center).Justify(ui.Start).TabStop(false).KeepFocus().
			Label(row.label).Tooltip(row.tooltip).OnClick(choose)
		if row.checkable {
			action.Role(ui.RoleMenuItemCheckBox).Checked(row.checked)
		}
		action.Children(func() {
			if pathIcons {
				icon := ui.Box(c).Size(logActionSize, logActionSize).Shrink(0).Center()
				if row.checked {
					icon.Children(func() {
						ui.Icon(c, logFilterCheckIcon).Size(logToolbarIconSize, logToolbarIconSize).TextColor(p.theme.Text)
					})
				}
			}
			branchMatchLabel(c, p, row.label, row.label, row.tooltip, row.hit.positions, 0)
			if len(row.children) != 0 {
				ui.Box(c).Grow(1)
				ui.Icon(c, chevronRightIcon).Size(logToolbarIconSize, logToolbarIconSize).TextColor(p.theme.TextMuted).Shrink(0)
			}
		})
	})
	if child := state.child; child != nil && state.childLabel == row.label && len(row.children) != 0 {
		open := true
		popover := ui.PopoverBase(c.Key(child), control, &open, func(panel ui.Element) {
			panel.AttachTo(control, ui.AnchorTopEnd, ui.AnchorTopStart)
			a.logFilterMenuPage(c, p, panel, state, child, logUserMenuWidth, row.label+" filter actions", row.children, filter)
		})
		if !open && state.child == child {
			state.child = nil
			if !popover.PressedOutside() {
				state.main.list.Focus(c)
			}
		}
	}
}

func (a *Workspace) branchFavoriteButton(c *ui.Context, p tokens, ref, label string, hovered bool, icon *ui.SVG, color ui.Color) {
	favorite := a.repo().logFavorites[ref]
	verb, suffix := "Add ", " to favorites"
	if favorite {
		verb, suffix = "Remove ", " from favorites"
	}
	tip := verb + label + suffix
	button := ui.ButtonBase(c.Key("favorite")).Size(logActionSize, logActionSize).Shrink(0).Center().KeepFocus().TabStop(false).
		Label(tip).Tooltip(tip).OnClick(func() { a.toggleBranchFavorite(ref) })
	if hovered || button.Hovered() || favorite {
		icon = favoriteIcon
		if favorite {
			color = p.favorite
		}
	}
	if icon != nil {
		button.Children(func() { ui.Icon(c, icon).Size(logToolbarIconSize, logToolbarIconSize).TextColor(color) })
	}
}

func (a *Workspace) toggleBranchFavorite(ref string) {
	r := a.repo()
	if r.logFavorites == nil {
		r.logFavorites = make(map[string]bool)
	}
	if r.logFavorites[ref] {
		delete(r.logFavorites, ref)
	} else {
		r.logFavorites[ref] = true
	}
}

func shortenLogGroup(label string) string {
	const recentLabelRunes = 40
	if runes := []rune(label); len(runes) > recentLabelRunes {
		return string(runes[:recentLabelRunes-1]) + "…"
	}
	return strings.TrimSpace(label)
}
