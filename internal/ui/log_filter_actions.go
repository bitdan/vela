package ui

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"vela/internal/domain"
)

func logBranchName(ref string) string {
	return displayBranch(strings.TrimPrefix(ref, "refs/heads/"))
}

func logBranchValuesLabel(values []string) string {
	labels := make([]string, 0, len(values))
	for _, value := range values {
		labels = append(labels, logBranchName(value))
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

func (a *Workspace) repositoryLogRefs() []string {
	r, repo := a.repo(), a.Model.Active().Repository
	var values []string
	if repo.Root == "" {
		values = append(slices.Clone(repo.Branches), r.logRefs...)
		values = append(values, repo.CurrentBranch)
	} else {
		for _, tip := range repo.LogSnapshot.Tips {
			values = append(values, repo.LogSnapshot.Refs[tip]...)
		}
	}
	values = slices.DeleteFunc(values, func(ref string) bool {
		return ref == "" || ref == "HEAD" || ref == "Detached HEAD" || branchGroup(ref) == "Tags"
	})
	slices.SortFunc(values, func(left, right string) int {
		if byName := comparePopupRefNames(logBranchName(left), logBranchName(right)); byName != 0 {
			return byName
		}
		return strings.Compare(left, right)
	})
	return slices.Compact(values)
}

// Keep numeric runs in ref names in natural order without converting them
// to integers. Branch suffixes need not fit into an integer.
func comparePopupRefNames(left, right string) int {
	left, right = strings.ToLower(left), strings.ToLower(right)
	for len(left) != 0 && len(right) != 0 {
		if decimalByte(left[0]) && decimalByte(right[0]) {
			l, r := decimalPrefix(left), decimalPrefix(right)
			if order := cmp.Compare(len(l), len(r)); order != 0 {
				return order
			}
			if order := strings.Compare(l, r); order != 0 {
				return order
			}
			left, right = left[len(l):], right[len(r):]
			continue
		}
		if left[0] != right[0] {
			return cmp.Compare(left[0], right[0])
		}
		left, right = left[1:], right[1:]
	}
	return cmp.Compare(len(left), len(right))
}

func decimalByte(ch byte) bool { return ch >= '0' && ch <= '9' }

func decimalPrefix(value string) string {
	i := 0
	for i < len(value) && decimalByte(value[i]) {
		i++
	}
	return value[:i]
}

func (a *Workspace) logHeadRef() string {
	repo := a.Model.Active().Repository
	if repo.Root == "" || logSnapshotRef(repo.LogSnapshot, repo.CurrentBranch) != "" {
		return repo.CurrentBranch
	}
	if fixedObjectID(repo.Head) && logSnapshotRef(repo.LogSnapshot, repo.Head) != "" {
		return repo.Head
	}
	return ""
}

func (a *Workspace) repositoryLogUsers() []domain.CommitLogUser {
	r := a.repo()
	users := append(slices.Clone(r.logFilterData.Users), r.logUsers...)
	if current := a.currentLogUser(); current.Name != "" {
		users = append(users, current)
	}
	for _, commit := range a.Model.Active().Repository.History {
		if commit.Author != "" {
			users = append(users, domain.CommitLogUser{Name: commit.Author, Email: commit.AuthorEmail})
		}
	}
	slices.SortFunc(users, func(left, right domain.CommitLogUser) int {
		if byName := strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)); byName != 0 {
			return byName
		}
		if byEmail := strings.Compare(left.Email, right.Email); byEmail != 0 {
			return byEmail
		}
		return strings.Compare(left.Name, right.Name)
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
	groups = slices.DeleteFunc(groups, func(group []T) bool {
		return sameLogGroup(group, values)
	})
	return append([][]T{values}, groups[:min(len(groups), 14)]...)
}

func sameLogGroup[T comparable](left, right []T) bool {
	return len(left) == len(right) && !slices.ContainsFunc(left, func(value T) bool { return !slices.Contains(right, value) })
}

func (a *Workspace) selectLogBranches(values []string) {
	a.applyLogBranches(values, true)
}

func (a *Workspace) applyLogBranches(values []string, remember bool) {
	r := a.repo()
	r.logBranches, r.logExcludeRef = slices.Clone(values), ""
	if remember {
		r.logRecentBranches = rememberLogGroup(r.logRecentBranches, values)
	}
	a.applyMainLogFilterSelection()
}

func (a *Workspace) selectLogUsers(values []domain.CommitLogUser) {
	r := a.repo()
	r.logUsers = slices.Clone(values)
	r.logRecentUsers = rememberLogGroup(r.logRecentUsers, values)
	a.applyMainLogFilterSelection()
}

func (a *Workspace) logFilterActions(kind logFilterKind, searching bool, latest time.Time) []logFilterAction {
	if kind == logDateFilter {
		return a.logDateActions(latest)
	}
	actions := []logFilterAction{{label: "Select…", apply: func() { a.openLogFilterEditor(kind) }}}
	switch kind {
	case logBranchFilter:
		return append(actions, a.logBranchActions(searching)...)
	case logUserFilter:
		return append(actions, a.logUserActions(searching)...)
	case logPathsFilter:
		actions = append(actions, logFilterAction{label: "Select in Tree…", apply: a.openLogPathChooser})
		r := a.repo()
		if len(r.logRecentPaths) != 0 {
			actions = append(actions, logFilterAction{label: "Recent", heading: true})
			for _, paths := range r.logRecentPaths {
				actions = append(actions, logFilterAction{
					label: logPathsLabel(paths), tooltip: strings.Join(paths, ", "),
					checkable: true, checked: sameLogGroup(paths, r.logPaths),
					apply: func() { a.selectLogPaths(paths) },
				})
			}
		}
	}
	return actions
}

func (a *Workspace) logBranchActions(searching bool) []logFilterAction {
	r, repo := a.repo(), a.Model.Active().Repository
	refs, head := a.repositoryLogRefs(), a.logHeadRef()
	var actions, recents, favorites []logFilterAction
	var favoriteRefs []string
	groups := make(map[string][]logFilterAction)
	if head != "" {
		favorites = append(favorites, logFilterAction{label: "HEAD", ref: head, apply: func() { a.selectLogBranches([]string{head}) }})
		favoriteRefs = append(favoriteRefs, head)
	}
	for _, ref := range refs {
		name := logBranchName(ref)
		row := logFilterAction{label: name, tooltip: name, ref: ref, apply: func() { a.selectLogBranches([]string{ref}) }}
		if r.logFavorites[ref] {
			favorites = append(favorites, row)
			if ref != head {
				favoriteRefs = append(favoriteRefs, ref)
			}
			if searching {
				continue
			}
		}
		group := "Local"
		if repoBranchGroup(repo, ref) == "Remote" || strings.HasPrefix(ref, "refs/remotes/") {
			remote, _, _ := strings.Cut(name, "/")
			group = remote + "/..."
		}
		groups[group] = append(groups[group], row)
	}
	for _, values := range r.logRecentBranches {
		if slices.ContainsFunc(values, func(ref string) bool { return ref != head && !slices.Contains(refs, ref) }) {
			continue
		}
		label := logBranchValuesLabel(values)
		recents = append(recents, logFilterAction{label: shortenLogGroup(label), tooltip: label, apply: func() { a.selectLogBranches(values) }})
	}
	if len(recents) != 0 && !searching {
		actions = append(actions, logFilterAction{label: "Recent", children: recents})
	}
	if len(favorites) > 1 {
		actions = append(actions, logFilterAction{label: "Favorites", tooltip: logBranchValuesLabel(favoriteRefs), apply: func() { a.applyLogBranches(favoriteRefs, false) }})
	}
	actions = append(actions, favorites...)
	if len(recents) != 0 && searching {
		actions = append(actions, logFilterAction{label: "Recent", heading: true})
		actions = append(actions, recents...)
	}
	if len(groups) != 0 && !searching {
		actions = append(actions, logFilterAction{heading: true})
	}
	for _, group := range slices.Sorted(maps.Keys(groups)) {
		if searching {
			actions = append(actions, logFilterAction{label: group, heading: true})
			actions = append(actions, groups[group]...)
		} else {
			actions = append(actions, logFilterAction{label: group, children: groups[group]})
		}
	}
	return actions
}

func (a *Workspace) logUserActions(searching bool) []logFilterAction {
	var actions, recents []logFilterAction
	if current := a.currentLogUser(); current.Name != "" {
		actions = append(actions, logFilterAction{label: "me", tooltip: logUserLabel(current), apply: func() { a.selectLogUsers([]domain.CommitLogUser{current}) }})
	}
	for _, users := range a.repo().logRecentUsers {
		if searching && len(users) == 1 {
			continue
		}
		names := make([]string, 0, len(users))
		for _, user := range users {
			names = append(names, user.Name)
		}
		recents = append(recents, logFilterAction{label: shortenLogGroup(strings.Join(names, "|")), tooltip: logUsersLabel(users), apply: func() { a.selectLogUsers(users) }})
	}
	if len(recents) != 0 {
		actions = append(actions, logFilterAction{label: "Recent", heading: true})
		actions = append(actions, recents...)
	}
	if searching {
		users := a.repositoryLogUsers()
		counts := make(map[string]int, len(users))
		for _, user := range users {
			counts[user.Name]++
		}
		if len(users) != 0 {
			actions = append(actions, logFilterAction{heading: true})
		}
		for _, user := range users {
			label := user.Name
			if counts[user.Name] > 1 {
				label = logUserLabel(user)
			}
			actions = append(actions, logFilterAction{label: label, tooltip: logUserLabel(user), apply: func() { a.selectLogUsers([]domain.CommitLogUser{user}) }})
		}
	}
	return actions
}
