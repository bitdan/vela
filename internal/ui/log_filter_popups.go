package ui

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

type logValueSelectorKind uint8

const (
	logBranchSelector logValueSelectorKind = iota
	logUserSelector
)

type logValueSelector struct {
	kind     logValueSelectorKind
	query    string
	selected map[string]bool
	list     ui.ListState
	index    int
}

type logFilterChoice struct {
	value, label, detail string
	favorite             bool
}

func (a *Workspace) closeLogFilterPopups() {
	r := a.repo()
	r.logSelector, r.logPathEditor, r.logPathChooser = nil, nil, nil
	r.datePicker.open, r.logText.goToOpen, r.logText.compactOpen = false, false, false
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

func logBranchValuesLabel(values []string) string {
	labels := make([]string, 0, len(values))
	for _, value := range values {
		labels = append(labels, displayBranch(value))
	}
	return strings.Join(labels, "|")
}

func logUserLabel(user domain.CommitLogUser) string {
	if user.Email == "" {
		return user.Name
	}
	return user.Name + " <" + user.Email + ">"
}

func logUsersLabel(users []domain.CommitLogUser) string {
	labels := make([]string, 0, len(users))
	for _, user := range users {
		labels = append(labels, logUserLabel(user))
	}
	return strings.Join(labels, "|")
}

func logUserKey(user domain.CommitLogUser) string {
	return user.Name + "\x00" + user.Email
}

func (a *Workspace) repositoryLogRefs() []string {
	r, repo := a.repo(), a.Model.Active().Repository
	values := slices.Clone(repo.Branches)
	for _, refs := range repo.LogSnapshot.Refs {
		values = append(values, refs...)
	}
	values = append(values, r.logRefs...)
	if repo.CurrentBranch != "" {
		values = append(values, repo.CurrentBranch)
	}
	slices.SortFunc(values, func(left, right string) int {
		return strings.Compare(strings.ToLower(displayBranch(left)), strings.ToLower(displayBranch(right)))
	})
	return slices.Compact(values)
}

func (a *Workspace) repositoryLogUsers() []domain.CommitLogUser {
	r := a.repo()
	users := slices.Clone(r.logFilterData.Users)
	if r.logFilterData.CurrentUser.Name != "" {
		users = append(users, r.logFilterData.CurrentUser)
	}
	for _, commit := range a.Model.Active().Repository.History {
		if commit.Author != "" {
			users = append(users, domain.CommitLogUser{Name: commit.Author, Email: commit.AuthorEmail})
		}
	}
	if a.Model.Active().Repository.Root == "" {
		users = append(users, domain.CommitLogUser{Name: "Lin", Email: "lin@example.test"})
	}
	slices.SortFunc(users, func(left, right domain.CommitLogUser) int {
		if byName := strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)); byName != 0 {
			return byName
		}
		return strings.Compare(left.Email, right.Email)
	})
	return slices.Compact(users)
}

func (a *Workspace) currentLogUser() domain.CommitLogUser {
	if a.Model.Active().Repository.Root == "" {
		return domain.CommitLogUser{Name: "Lin", Email: "lin@example.test"}
	}
	return a.repo().logFilterData.CurrentUser
}

func rememberLogGroup[T comparable](groups [][]T, values []T) [][]T {
	if len(values) == 0 {
		return groups
	}
	values = slices.Clone(values)
	groups = slices.DeleteFunc(groups, func(group []T) bool { return slices.Equal(group, values) })
	return append([][]T{values}, groups[:min(len(groups), 14)]...)
}

func (a *Workspace) selectLogBranches(values []string) {
	r := a.repo()
	r.logBranches, r.logExcludeRef = slices.Clone(values), ""
	if len(values) != 0 {
		r.logRecentBranches = rememberLogGroup(r.logRecentBranches, values)
	}
	a.applyMainLogFilterSelection()
}

func (a *Workspace) selectLogUsers(values []domain.CommitLogUser) {
	r := a.repo()
	r.logUsers = slices.Clone(values)
	if len(values) != 0 {
		r.logRecentUsers = rememberLogGroup(r.logRecentUsers, values)
	}
	a.applyMainLogFilterSelection()
}

func (a *Workspace) logBranchMenu(m *ui.Menu, button ui.Element) {
	r, repo := a.repo(), a.Model.Active().Repository
	deferMenuAction := func(action func()) { button.SetChanged().OnChange(action) }
	if m.Item("Select…").Chosen() {
		deferMenuAction(func() { a.openLogValueSelector(logBranchSelector) })
	}
	m.Separator()
	if repo.CurrentBranch != "" {
		label := repo.CurrentBranch
		if repo.Root == "" {
			label = "HEAD"
		}
		if m.Item(label).Checked(slices.Equal(r.logBranches, []string{repo.CurrentBranch})).Chosen() {
			deferMenuAction(func() { a.selectLogBranches([]string{repo.CurrentBranch}) })
		}
	}
	if len(r.logRecentBranches) != 0 {
		m.Submenu("Recent", func(sub *ui.Menu) {
			for _, recent := range r.logRecentBranches {
				values := slices.Clone(recent)
				if sub.Item(logBranchValuesLabel(values)).Chosen() {
					deferMenuAction(func() { a.selectLogBranches(values) })
				}
			}
		})
	}
	favorites := slices.DeleteFunc(a.repositoryLogRefs(), func(ref string) bool { return !r.logFavorites[ref] })
	if len(favorites) != 0 {
		m.Submenu("Favorites", func(sub *ui.Menu) {
			for _, ref := range favorites {
				if sub.Item(displayBranch(ref)).Chosen() {
					deferMenuAction(func() { a.selectLogBranches([]string{ref}) })
				}
			}
		})
	}
	m.Separator()
	refs := a.repositoryLogRefs()
	for _, group := range []string{"Local", "Remote", "Tags"} {
		m.Submenu(group, func(sub *ui.Menu) {
			for _, ref := range refs {
				if repoBranchGroup(repo, ref) == group {
					if sub.Item(displayBranch(ref)).Checked(slices.Equal(r.logBranches, []string{ref})).Chosen() {
						deferMenuAction(func() { a.selectLogBranches([]string{ref}) })
					}
				}
			}
		})
	}
}

func (a *Workspace) logUserMenu(m *ui.Menu, button ui.Element) {
	r := a.repo()
	deferMenuAction := func(action func()) { button.SetChanged().OnChange(action) }
	if m.Item("Select…").Chosen() {
		deferMenuAction(func() { a.openLogValueSelector(logUserSelector) })
	}
	current := a.currentLogUser()
	if current.Name != "" {
		if m.Item("me").Tooltip(logUserLabel(current)).Chosen() {
			deferMenuAction(func() { a.selectLogUsers([]domain.CommitLogUser{current}) })
		}
	} else if r.logFilterDataRead != nil {
		m.Item("Loading Git identity…").Disabled(true)
	}
	if len(r.logRecentUsers) != 0 {
		m.Separator()
		m.Item("Recent").Disabled(true)
		for _, recent := range r.logRecentUsers {
			values := slices.Clone(recent)
			if m.Item(logUsersLabel(values)).Chosen() {
				deferMenuAction(func() { a.selectLogUsers(values) })
			}
		}
	}
}

func (a *Workspace) openLogValueSelector(kind logValueSelectorKind) {
	a.closeLogFilterPopups()
	r := a.repo()
	selected := make(map[string]bool)
	if kind == logBranchSelector {
		for _, value := range r.logBranches {
			selected[value] = true
		}
	} else {
		for _, value := range r.logUsers {
			selected[logUserKey(value)] = true
		}
	}
	r.logSelector = &logValueSelector{kind: kind, selected: selected, index: -1}
	a.ensureLogFilterData()
}

func (a *Workspace) logSelectorChoices() []logFilterChoice {
	r, selector := a.repo(), a.repo().logSelector
	if selector.kind == logBranchSelector {
		choices := make([]logFilterChoice, 0, len(a.repositoryLogRefs()))
		for _, ref := range a.repositoryLogRefs() {
			choices = append(choices, logFilterChoice{value: ref, label: displayBranch(ref), detail: repoBranchGroup(a.Model.Active().Repository, ref), favorite: r.logFavorites[ref]})
		}
		slices.SortStableFunc(choices, func(left, right logFilterChoice) int {
			if left.favorite != right.favorite {
				if left.favorite {
					return -1
				}
				return 1
			}
			return strings.Compare(strings.ToLower(left.label), strings.ToLower(right.label))
		})
		return choices
	}
	users := a.repositoryLogUsers()
	choices := make([]logFilterChoice, 0, len(users))
	for _, user := range users {
		label, detail := user.Name, user.Email
		if user == a.currentLogUser() {
			label = "me · " + user.Name
		}
		choices = append(choices, logFilterChoice{value: logUserKey(user), label: label, detail: detail})
	}
	return choices
}

func logFilterPopoverPanel(panel ui.Element, p tokens, width float32, label string) ui.Element {
	return panel.Width(width).Padding(gap).Gap(gap).Background(p.panel).
		Border(logSearchContentInset, p.theme.Border).Radius(logToolbarRadius).Label(label).Column()
}

func logFilterApplyButtons(c *ui.Context, title string, cancel, apply func()) {
	ui.Row(c).FillWidth().Gap(gap).Justify(ui.End).Children(func() {
		ui.Button(c, "Cancel").Label("Cancel " + title + " filter").OnClick(cancel)
		ui.PrimaryButton(c, "Apply").Label("Apply " + title + " filter").OnClick(apply)
	})
}

func (a *Workspace) logValueSelectorPopover(c *ui.Context, p tokens, anchor ui.Element) {
	r, selector := a.repo(), a.repo().logSelector
	if selector == nil {
		return
	}
	title, searchLabel, listLabel := "Branch", "Search branches", "Branch choices"
	if selector.kind == logUserSelector {
		title, searchLabel, listLabel = "User", "Search users", "User choices"
	}
	open := true
	ui.PopoverBase(c, anchor, &open, func(panel ui.Element) {
		logFilterPopoverPanel(panel, p, logFilterSelectorWidth, title+" filter selector").Children(func() {
			var list ui.Element
			input := ui.TextInput(c, &selector.query).Height(logToolbarHeight).FillWidth().Label(searchLabel).Placeholder(searchLabel).AutoFocus()
			input.OnShortcut(0, ui.KeyDown, func() {
				if selector.index < 0 {
					selector.index = 0
				}
				list.Focus()
			})
			choices := a.logSelectorChoices()
			query := strings.ToLower(strings.TrimSpace(selector.query))
			if query != "" {
				choices = slices.DeleteFunc(choices, func(choice logFilterChoice) bool {
					return !strings.Contains(strings.ToLower(choice.label+" "+choice.detail), query)
				})
			}
			if selector.index >= len(choices) {
				selector.index = len(choices) - 1
			}
			selector.list.Selected = &selector.index
			selector.list.Key = func(index int) any { return choices[index].value }
			selector.list.Label = func(index int) string { return choices[index].label }
			list = ui.List(c, &selector.list, len(choices), func(index int) {
				choice := choices[index]
				checked := selector.selected[choice.value]
				ui.Row(c).Height(logActionSize).FillWidth().Gap(gap).AlignItems(ui.Center).Children(func() {
					ui.Checkbox(c.Key("selected"), &checked, choice.label).Label("Select " + title + " " + choice.label).
						Grow(1).MinWidth(0).OnChange(func() { selector.selected[choice.value] = checked })
					if choice.detail != "" && choice.detail != choice.label {
						ui.Text(c, choice.detail).FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted).SingleLine()
					}
					if selector.kind == logBranchSelector {
						label, glyph := "Add "+choice.label+" to favorites", "☆"
						if choice.favorite {
							label, glyph = "Remove "+choice.label+" from favorites", "★"
						}
						ui.Button(c.Key("favorite"), glyph).Size(logActionSize, logActionSize).Label(label).Tooltip(label).
							OnClick(func() {
								if r.logFavorites == nil {
									r.logFavorites = make(map[string]bool)
								}
								r.logFavorites[choice.value] = !r.logFavorites[choice.value]
							})
					}
				})
			}).Height(logFilterChoiceListHeight).FillWidth().Label(listLabel)
			if len(choices) == 0 {
				list.Children(func() { ui.Text(c, "No matching choices").Padding(gap).TextColor(p.theme.TextMuted) })
			}
			if list.Shortcut(0, ui.KeySpace) && selector.index >= 0 && selector.index < len(choices) {
				value := choices[selector.index].value
				selector.selected[value] = !selector.selected[value]
			}
			if r.logFilterDataMessage != "" {
				ui.Text(c, r.logFilterDataMessage).FillWidth().TextColor(p.theme.Danger)
				ui.Button(c, "Retry").Label("Retry Log filter choices").OnClick(a.ensureLogFilterData)
			}
			logFilterApplyButtons(c, title, func() { r.logSelector = nil }, a.applyLogValueSelector)
			panel.OnShortcut(ui.Cmd, ui.KeyEnter, a.applyLogValueSelector)
		})
	})
	if !open {
		r.logSelector = nil
	}
}

func (a *Workspace) applyLogValueSelector() {
	r, selector := a.repo(), a.repo().logSelector
	if selector == nil {
		return
	}
	choices := a.logSelectorChoices()
	if selector.kind == logBranchSelector {
		var values []string
		for _, choice := range choices {
			if selector.selected[choice.value] {
				values = append(values, choice.value)
			}
		}
		r.logSelector = nil
		a.selectLogBranches(values)
		return
	}
	byKey := make(map[string]domain.CommitLogUser, len(choices))
	for _, user := range a.repositoryLogUsers() {
		byKey[logUserKey(user)] = user
	}
	var values []domain.CommitLogUser
	for _, choice := range choices {
		if selector.selected[choice.value] {
			values = append(values, byKey[choice.value])
		}
	}
	r.logSelector = nil
	a.selectLogUsers(values)
}
