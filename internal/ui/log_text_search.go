package ui

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

const (
	focusLogText commandID = "history.focus-text"
	goToLogRef   commandID = "history.go-to-ref"
)

type mainLogTextSearch struct {
	filter               domain.CommitLogTextFilter
	appliedDraft         string
	focused, applyOnBlur bool
	recent               []string
	commits              []domain.Commit
	children             [][]int
	graph                []graphRow
	graphWidth           float32
	selected, historical string
	more, pending        bool
	compactOpen          bool
	goToOpen             bool
	goToText, goToError  string
}

var (
	logClearGlyph    = changeIcon("M4 4l8 8m0-8-8 8")
	logChevronGlyph  = changeIcon("m4 6 4 4 4-4")
	logOverflowGlyph = changeIcon("m3 8 3 3-3 3m5-6 3 3-3 3")
)

func logCompactIcon(c *ui.Context, p tokens, label string, glyph *ui.SVG) ui.Element {
	return ui.ButtonBase(c.Key(label)).Size(logActionSize, logActionSize).Shrink(0).Center().Radius(logToolbarRadius).
		Label(label).Children(func() { ui.Icon(c, glyph).Size(logToolbarIconSize, logToolbarIconSize).TextColor(p.theme.TextMuted) })
}

func logSearchField(c *ui.Context, p tokens, draft *string, label, placeholder, clearLabel string, onClear func(), leading, trailing func()) ui.Element {
	var input ui.Element
	field := ui.Row(c).Height(logToolbarHeight).MinWidth(0).
		Padding(0, logSearchContentInset).AlignItems(ui.Center).Background(p.theme.Surface).
		Radius(p.theme.Radius).Border(logSearchContentInset, p.theme.Border)
	field.Children(func() {
		if leading != nil {
			leading()
		}
		input = ui.TextInputBase(c, draft).Height(logToolbarHeight).Grow(1).MinWidth(0).Padding(0, logSearchPadding).
			Search().Label(label).Placeholder(placeholder)
		if *draft != "" {
			logCompactIcon(c, p, clearLabel, logClearGlyph).Tooltip(clearLabel).KeepFocus().TabStop(false).
				OnClick(onClear)
		}
		if trailing != nil {
			trailing()
		}
	})
	if input.Focused() {
		field.Border(logSearchContentInset, p.theme.Focus)
	}
	return input
}

func (a *Workspace) mainLogSearchField(c *ui.Context, p tokens, width float32) (open bool) {
	r, s := a.repo(), &a.repo().logText
	clear := func() {
		r.logQuery = ""
		a.applyLogText(false)
	}
	ui.Column(c).Width(width).Shrink(0).Children(func() {
		input := logSearchField(c, p, &r.logQuery, "Filter commits", "Text or hash", "Clear text filter", clear, func() {
			button := logCompactIcon(c, p, "Log Search History", commitIcons[logSearchIcon]).Tooltip("Recent searches").KeepFocus()
			open = toolbarPopoverMenu(button, p, func(m *ui.Menu) {
				if len(s.recent) == 0 {
					m.Item("No recent searches").Disabled(true)
				}
				for _, text := range s.recent {
					if m.Item(text).Chosen() {
						button.SetChanged().OnChange(func() {
							r.logQuery = text
							a.applyLogText(true)
						})
					}
				}
			})
		}, func() {
			button := logToolbarIcon(c, logSearchOptionsIcon, "Log Search Options").Tooltip("Search Options").KeepFocus()
			optionsOpen := toolbarPopoverMenu(button, p, func(m *ui.Menu) {
				for _, option := range []struct {
					name   string
					on     bool
					toggle func(*domain.CommitLogTextFilter)
				}{
					{"Regex", s.filter.Regex, func(f *domain.CommitLogTextFilter) { f.Regex = !f.Regex }},
					{"Match Case", s.filter.MatchCase, func(f *domain.CommitLogTextFilter) { f.MatchCase = !f.MatchCase }},
				} {
					if m.Item(option.name).Checked(option.on).Chosen() {
						button.SetChanged().OnChange(func() {
							filter := s.filter
							option.toggle(&filter)
							a.replaceLogTextFilter(filter)
						})
					}
				}
			})
			open = open || optionsOpen
		})
		if r.logSearchFocus {
			input.Focus()
			r.logSearchFocus = false
		}
		a.observeLogTextFocus(input, input.Focused())
		input.OnSubmit(func() { s.applyOnBlur = false; a.applyLogText(true) }).
			OnShortcut(0, ui.KeyEscape, clear)
	})
	return open
}

func (a *Workspace) observeLogTextFocus(element ui.Element, focused bool) {
	r, s := a.repo(), &a.repo().logText
	if s.focused && !focused && r.logQuery != s.appliedDraft {
		// MyGo has no blur callback. Deliver the transition through its
		// post-build input actions, just as for submit and click.
		s.applyOnBlur = true
		element.SetChanged().OnChange(func() {
			if s.applyOnBlur && a.repo() == r {
				s.applyOnBlur = false
				a.applyLogText(false)
			}
		})
	}
	s.focused = focused
}

func (a *Workspace) searchingMainLog() bool {
	return mainLogQueryActive(a.Model.Active().Repository.Root, a.repo())
}

func mainLogQueryActive(root string, r *repoView) bool {
	return root != "" && (r.logText.filter.Text != "" || len(r.logBranches) != 0 || len(r.logUsers) != 0 ||
		r.logDate.preset != "" || len(r.logPaths) != 0 || r.logExcludeRef != "" || r.logFirstParent)
}

func (a *Workspace) loadPendingLogText() {
	if a.searchingMainLog() && a.repo().logText.pending {
		a.loadMoreCommits()
	}
}

func (a *Workspace) mainLogHistory() ([]domain.Commit, int, [][]int) {
	s, r := a.Model.Active(), a.repo()
	if !a.searchingMainLog() {
		return s.Repository.History, s.Commit, r.children
	}
	selected := r.logText.selected
	if selected == "" && s.Commit >= 0 && s.Commit < len(s.Repository.History) {
		selected = s.Repository.History[s.Commit].Hash
	}
	i := slices.IndexFunc(r.logText.commits, func(c domain.Commit) bool { return c.Hash == selected })
	return r.logText.commits, i, r.logText.children
}

func (a *Workspace) mainLogHistorical() *string {
	if a.searchingMainLog() {
		return &a.repo().logText.historical
	}
	return &a.Model.Active().Historical
}

func (a *Workspace) selectMainLogCommit(index int) {
	history, previous, _ := a.mainLogHistory()
	if index < 0 || index >= len(history) || index == previous {
		return
	}
	r := a.repo()
	stopRead(&a.repositoryFileRead)
	if a.searchingMainLog() {
		r.logText.selected = history[index].Hash
	} else {
		a.Model.Active().Commit = index
	}
	*a.mainLogHistorical(), r.fileIndex = "", -1
	r.files.List = ui.ListState{}
}

func (a *Workspace) applyLogText(remember bool) {
	r := a.repo()
	text := r.logQuery
	r.logText.appliedDraft = text
	if strings.TrimSpace(text) == "" {
		text = ""
	}
	if remember && text != "" {
		recent := slices.DeleteFunc(r.logText.recent, func(value string) bool { return value == text })
		r.logText.recent = append([]string{text}, recent[:min(len(recent), 14)]...)
	}
	filter := r.logText.filter
	filter.Text, filter.HashOnly = text, false
	a.replaceLogTextFilter(filter)
}

func (a *Workspace) replaceLogTextFilter(filter domain.CommitLogTextFilter) {
	r := a.repo()
	if r.logText.filter == filter {
		return
	}
	wasEmpty := r.logText.filter.Text == ""
	r.logText.filter = filter
	if !wasEmpty || filter.Text != "" {
		a.restartLogTextQuery()
	}
}

func (a *Workspace) restartLogTextQuery() {
	r := a.repo()
	r.logText.commits, r.logText.children, r.logText.graph = nil, nil, nil
	r.logText.more = false
	r.logText.graphWidth = 0
	r.detailsBranches.index = -1
	r.fileIndex = -1
	r.logText.pending = a.searchingMainLog()
	if !a.searchingMainLog() {
		r.logText.selected, r.logText.historical = "", ""
	}
	stopRead(&a.logRead)
	r.logError, r.lastQuery = "", ""
	r.log.ScrollTo(0, ui.Start)
	if r.logText.pending {
		a.loadMoreCommits()
	}
}

func logSnapshotRef(snapshot domain.CommitLogSnapshot, ref string) string {
	for _, tip := range snapshot.Tips {
		if tip == ref || slices.Contains(snapshot.Refs[tip], ref) {
			return tip
		}
	}
	return ""
}

func logNavigationRef(snapshot domain.CommitLogSnapshot, text string) string {
	if tip := logSnapshotRef(snapshot, text); tip != "" {
		return tip
	}
	match := ""
	for _, tip := range snapshot.Tips {
		for _, ref := range snapshot.Refs[tip] {
			if displayBranch(ref) != text && ref != strings.TrimPrefix(text, "refs/heads/") &&
				ref != strings.TrimPrefix(text, "refs/remotes/") {
				continue
			}
			if match != "" && tip != match {
				return ""
			}
			match = tip
		}
	}
	return match
}

func (a *Workspace) mainLogSnapshot(repo domain.Repository) domain.CommitLogSnapshot {
	r := a.repo()
	snapshot := repo.LogSnapshot
	snapshot.Text = r.logText.filter
	snapshot.Authors = slices.Clone(r.logUsers)
	snapshot.Paths = slices.Clone(r.logPaths)
	if r.logDate.preset != "" {
		latest := time.Time{}
		if len(repo.History) != 0 {
			latest = repo.History[0].Timestamp
		}
		snapshot.After = r.logDate.start
		snapshot.Before = r.logDate.endTime(latest).Add(time.Minute)
	}
	refs := r.logBranches
	if len(refs) == 0 && r.logFirstParent {
		refs = []string{repo.CurrentBranch}
	}
	if len(refs) != 0 {
		snapshot.Tips = nil
		for _, ref := range refs {
			tip := logSnapshotRef(repo.LogSnapshot, ref)
			if tip == "" && fixedObjectID(ref) {
				// History Up to Here may refer to an older commit inside the
				// active snapshot, rather than a named tip.
				tip = ref
			}
			if tip != "" && !slices.Contains(snapshot.Tips, tip) {
				snapshot.Tips = append(snapshot.Tips, tip)
			}
		}
	}
	if r.logExcludeRef != "" {
		snapshot.ExcludeTip = logSnapshotRef(repo.LogSnapshot, r.logExcludeRef)
	}
	snapshot.FirstParent = r.logFirstParent
	return snapshot
}

func demoLogTextMatcher(filter domain.CommitLogTextFilter) func(domain.Commit) bool {
	if filter.Text == "" {
		return func(domain.Commit) bool { return true }
	}
	pattern := filter.Text
	if !filter.Regex {
		pattern = regexp.QuoteMeta(pattern)
	}
	if !filter.MatchCase {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	return func(entry domain.Commit) bool {
		return err == nil && (re.MatchString(entry.Subject) || re.MatchString(entry.Body) ||
			!filter.Regex && strings.HasPrefix(strings.ToLower(entry.Hash), strings.ToLower(filter.Text)))
	}
}

func (a *Workspace) navigateLogRef(text string) {
	s, r := a.Model.Active(), a.repo()
	text = strings.TrimSpace(text)
	tip := text
	if text == "HEAD" {
		tip = s.Repository.Head
	} else if ref := logNavigationRef(s.Repository.LogSnapshot, text); ref != "" {
		tip = ref
	}
	if tip != "" {
		history, _, _ := a.mainLogHistory()
		i := slices.IndexFunc(history, func(c domain.Commit) bool {
			return c.Hash == tip || s.Repository.Root == "" && slices.ContainsFunc(c.Refs, func(ref string) bool { return ref == text || displayBranch(ref) == text })
		})
		if i < 0 && len(tip) >= 4 {
			for index, commit := range history {
				if strings.HasPrefix(commit.Hash, strings.ToLower(tip)) {
					if i >= 0 {
						i = -1
						break
					}
					i = index
				}
			}
		}
		if i >= 0 && (!a.mainLogHasLocalFilters() || slices.Contains(r.filteredLog, i)) {
			a.selectMainLogCommit(i)
			r.logScroll, r.logText.goToOpen = true, false
			return
		}
	}
	if s.Repository.Root == "" || len(tip) < 4 || len(tip) > 64 || strings.Trim(strings.ToLower(tip), "0123456789abcdef") != "" {
		r.logText.goToError = "Enter a commit hash or a known branch or tag"
		return
	}
	a.run(clearLogFilters, commandTarget{})
	r.logQuery, r.logText.goToOpen = text, false
	r.logText.appliedDraft = text
	filter := r.logText.filter
	filter.Text, filter.HashOnly = tip, true
	a.replaceLogTextFilter(filter)
}
