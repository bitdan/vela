package ui

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

type refPickerState struct {
	root, file, query, appliedQuery string
	session, selected               int
	refs                            []branchRef
	outline, searchOutline          folderOutline
	menuRef                         string
	choosePreferred                 bool
}

type refPickerOptions struct {
	flat, hideRecent, hideTags bool
	branchSize, fileSize       popupSize
}

func refPickerRecentCheckouts(previous []string, before, after domain.Repository) []string {
	if before.CurrentBranch == after.CurrentBranch {
		return previous
	}
	const refPopupRecentLimit = 50
	recent := make([]string, 0, min(len(previous)+2, refPopupRecentLimit))
	for _, name := range append([]string{after.CurrentBranch, before.CurrentBranch}, previous...) {
		if !slices.Contains(recent, name) && slices.Contains(after.Branches, name) && repoBranchGroup(after, name) == "Local" && name != "Detached HEAD" {
			recent = append(recent, name)
			if len(recent) == refPopupRecentLimit {
				break
			}
		}
	}
	return recent
}

func isCurrentComparisonRef(repo domain.Repository, name string) bool {
	return name != "" && (name == repo.CurrentBranch || name == "refs/heads/"+repo.CurrentBranch)
}

func comparisonRefOID(repo domain.Repository, name string) string {
	if repo.Root == "" {
		entry, _ := branchTip(repo.History, name)
		return entry.Hash
	}
	ref := operationRef(repo, name)
	if fixedObjectID(ref) {
		return ref
	}
	if oid := repo.Refs[ref]; fixedObjectID(oid) {
		return oid
	}
	return ""
}

func (a *Workspace) fileRefComparisonDisabled(target commandTarget) string {
	repo := a.Model.Active().Repository
	if target.file.Path == "" || target.source == "scratch" {
		return "Select a repository file"
	}
	if repo.Root != "" {
		if repo.Head == "" || a.ReadRepositoryFile == nil {
			return "Open a committed repository with a file reader"
		}
		if a.repositoryRead != nil || a.repositoryWrite != "" || a.repositoryOperation != nil {
			return "Wait for the current repository operation"
		}
	}
	if target.refOID != "" {
		if isCurrentComparisonRef(repo, target.source) {
			return "Already on the selected branch"
		}
		return ""
	}
	for _, name := range repo.Branches {
		if !isCurrentComparisonRef(repo, name) && comparisonRefOID(repo, name) != "" {
			return ""
		}
	}
	return "No other committed branches or tags"
}

func (a *Workspace) runFileRefComparison(target commandTarget) {
	if target.refOID == "" {
		a.openRefPicker(target.file.Path)
		return
	}
	if a.Model.Active().Repository.Root != "" {
		a.readFileForCommand(compareBranch, target)
		return
	}
	entry, _ := branchTip(a.Model.Active().Repository.History, target.source)
	revision, found := matchFile(entry.Files, target.file.Path)
	if !found || revision.Status == "D" {
		a.record(fileRefMissingMessage(target.source, target.file.Path))
		return
	}
	revision.Old, revision.New = revision.New, a.localFile(revision).New
	a.openFileRefDiff("local:"+target.refOID, target.source, revision)
}

func fileRefMissingMessage(ref, file string) string {
	kind := "branch"
	if branchGroup(ref) == "Tags" {
		kind = "tag"
	}
	return fmt.Sprintf("File %s doesn't exist in %s '%s'", file, kind, displayBranch(ref))
}

func (a *Workspace) openFileRefDiff(source, ref string, file domain.File) {
	a.openDiff(source, file)
	entry := a.activeDocument()
	entry.context = "Compare · " + displayBranch(ref) + " → Working Tree"
	if file.Status == "D" {
		entry.context += " · File deleted in Working Tree"
		entry.file.Status = ""
	} else if file.Old == file.New {
		entry.context += " · No differences"
		entry.diff.ExpandUnchanged = true
		a.status = "No differences · " + file.Path
		return
	}
	a.status = "Opened " + file.Path
}

func (a *Workspace) openRefPicker(file string) {
	a.closeLogFilterPopups()
	repo := a.Model.Active().Repository
	state := &refPickerState{
		root: repo.Root, session: a.Model.Index, file: file, selected: -1,
		choosePreferred: true,
	}
	for _, ref := range repositoryBranchRefs(repo) {
		if file != "" && isCurrentComparisonRef(repo, ref.name) {
			continue
		}
		ref.oid = comparisonRefOID(repo, ref.name)
		state.refs = append(state.refs, ref)
	}
	a.refPicker = state
}

func (a *Workspace) currentBranchPicker(c *ui.Context, p tokens, current string) {
	state := a.refPicker
	open := state != nil && state.file == "" && state.session == a.Model.Index
	button := flatToolButton(c, p, "Current branch", current, branchIcon).Expanded(open).Role(ui.RoleDisclosure)
	button.OnClick(func() {
		if open {
			a.refPicker = nil
		} else {
			a.openRefPicker("")
		}
	})
	if open {
		button.Background(p.theme.Accent)
		a.refPickerPopover(c, p, state, button)
	}
}

func (a *Workspace) fileRefPicker(c *ui.Context, p tokens) {
	if state := a.refPicker; state != nil && state.file != "" && state.session == a.Model.Index {
		width, height := c.Size()
		ui.Overlay(c, func() {
			anchor := ui.Box(c.Key("file-ref-anchor")).Absolute().Left(width/2).Top(height/2).Size(0, 0)
			a.refPickerPopover(c, p, state, anchor)
		})
	}
}

func (a *Workspace) refPickerPopover(c *ui.Context, p tokens, state *refPickerState, anchor ui.Element) {
	if state.root != a.Model.Active().Repository.Root {
		a.refPicker = nil
		return
	}
	branchSearch := state.file == ""
	width, height, label := float32(branchPopupWidth), float32(branchPopupHeight), "Current Branch Popup"
	size := &a.refPickerOptions.branchSize
	if !branchSearch {
		width, height, label = fileRefPickerWidth, fileRefPickerHeight, "Select Branch to Compare"
		size = &a.refPickerOptions.fileSize
	}
	minWidth, minHeight := width, height
	width, height = size.constrained(c, width, height)
	open := true
	popover := ui.PopoverBase(c.Key(state), anchor, &open, func(panel ui.Element) {
		if !branchSearch {
			panel.AttachTo(anchor, ui.AnchorCenter, ui.AnchorCenter)
		}
		panel.Size(width, height).Padding(refPopupHeaderTop, popupInset, popupInset, popupInset).Gap(logToolbarGap).Background(p.panel).Border(popupBorder, p.theme.Border).
			Radius(logToolbarRadius).Label(label).Column().Children(func() {
			if !branchSearch {
				ui.Text(c, label).Bold().Padding(0, refPopupHeaderInset).Height(rowHeight)
			}
			a.refPickerContents(c, p, panel, state, size)
			size.grip(c, width, height, minWidth, minHeight)
		})
	})
	if !open && a.refPicker == state {
		a.refPicker = nil
		if branchSearch && !popover.PressedOutside() {
			anchor.Focus()
		}
	}
}

type refPickerMatch struct {
	ref    branchRef
	hit    speedSearchHit
	recent bool
}

func (a *Workspace) refPickerTree(state *refPickerState, repo domain.Repository, query string) (folderTree, map[string]refPickerMatch) {
	options, r := a.refPickerOptions, a.repo()
	tree := newFolderTree()
	matches := make(map[string]refPickerMatch, len(state.refs))
	var local, remote, tags []string
	for _, ref := range state.refs {
		hit := matchPopupSpeedSearch(displayBranch(ref.name), query)
		if !hit.found || ref.group == "Tags" && options.hideTags {
			continue
		}
		matches[ref.name] = refPickerMatch{ref: ref, hit: hit}
		switch ref.group {
		case "Local":
			local = append(local, ref.name)
		case "Remote":
			remote = append(remote, ref.name)
		case "Tags":
			tags = append(tags, ref.name)
		}
	}
	if !options.hideRecent {
		for _, name := range r.recentCheckouts {
			if match, ok := matches[name]; ok && match.ref.group == "Local" {
				match.recent = true
				matches[name] = match
				addBranchTreeRef(&tree, name, "Recent", !options.flat)
				local = slices.DeleteFunc(local, func(ref string) bool { return ref == name })
			}
		}
	}
	for _, group := range []struct {
		title string
		refs  []string
	}{{"Local Branches", local}, {"Remote Branches", remote}, {"Tags", tags}} {
		slices.SortStableFunc(group.refs, func(left, right string) int {
			for _, preferred := range []func(string) bool{
				func(name string) bool { return isCurrentComparisonRef(repo, name) },
				func(name string) bool { return r.logFavorites[name] },
			} {
				if preferred(left) != preferred(right) {
					if preferred(left) {
						return -1
					}
					return 1
				}
			}
			return comparePopupRefNames(displayBranch(left), displayBranch(right))
		})
		for _, ref := range group.refs {
			addBranchTreeRef(&tree, ref, group.title, !options.flat)
		}
	}
	return tree, matches
}

func (a *Workspace) refPickerContents(c *ui.Context, p tokens, panel ui.Element, state *refPickerState, size *popupSize) {
	repo, options := a.Model.Active().Repository, &a.refPickerOptions
	query := strings.TrimSpace(state.query)
	searching := query != "" && query != "/"
	if state.appliedQuery != state.query {
		state.appliedQuery, state.choosePreferred, state.menuRef = state.query, true, ""
		state.searchOutline.resetOpen(true)
	}
	matchQuery := ""
	if searching {
		matchQuery = query
	}
	tree, matches := a.refPickerTree(state, repo, matchQuery)
	outline := &state.outline
	if searching {
		outline = &state.searchOutline
	}
	outline.prepare(c, p, tree)
	outline.List.Selected = &state.selected
	outline.List.Label = func(index int) string {
		name := outline.Item(index)
		if folder, ok := tree.folders[name]; ok {
			return folder.name
		}
		if reason := pickerRefDisabled(repo, state, matches[name].ref); reason != "" {
			return displayBranch(name) + " — " + reason
		}
		return displayBranch(name)
	}
	selected := func() branchRef {
		if state.selected >= 0 && state.selected < outline.Rows() {
			return matches[outline.Item(state.selected)].ref
		}
		return branchRef{}
	}
	choose := func() {
		if choice := selected(); choice.name != "" {
			outline.List.ScrollIntoView(state.selected)
			a.choosePickerRef(state, choice)
		}
	}
	var search, list ui.Element
	ui.Row(c).FillWidth().Height(logToolbarHeight).Padding(0, refPopupHeaderInset).Gap(gap).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			placeholder := "Search for branches"
			if state.file != "" && !options.hideTags {
				placeholder += " and tags"
			}
			search = logSearchField(c, p, &state.query, placeholder, placeholder, "Clear ref search",
				func() { state.query = "" }, func() {
					ui.Icon(c, commitIcons[logSearchIcon]).Size(logToolbarIconSize, logToolbarIconSize).TextColor(p.theme.TextMuted)
				}, nil).OnSubmit(choose).
				OnShortcut(0, ui.KeyDown, func() { list.Focus() }).OnShortcut(0, ui.KeyUp, func() { list.Focus() })
		})
		if state.file == "" {
			reason := a.disabledFor(fetch, commandTarget{})
			tip := commandLabel(fetch)
			if reason != "" {
				tip += " — " + reason
			}
			logCompactIcon(c, p, commandLabel(fetch), commitIcons[refreshChanges]).Tooltip(tip).
				Disabled(reason != "").OnClick(func() { a.refPicker = nil; a.run(fetch, commandTarget{}) })
		}
		settings := logCompactIcon(c, p, "Branch Popup Settings", commitIcons[logSearchOptionsIcon]).Tooltip("Branch Popup Settings")
		toolbarPopoverMenu(settings, p, func(m *ui.Menu) {
			for _, setting := range []struct {
				name string
				off  *bool
			}{{"Group by Directory", &options.flat}, {"Show Recent Branches", &options.hideRecent}, {"Show Tags", &options.hideTags}} {
				if m.Item(setting.name).Checked(!*setting.off).Chosen() {
					*setting.off = !*setting.off
					state.choosePreferred = true
				}
			}
			if m.Item("Restore Popup Size").Disabled(size.width == 0).Chosen() {
				*size = popupSize{}
			}
		})
	})
	panel.OnShortcut(ui.Cmd, ui.KeyF, func() { search.Focus() })
	divider(c, p)
	list = ui.Outline(c, &outline.OutlineState, tree.roots, func(name string) []string { return tree.children[name] }, func(name string) {
		if folder, ok := tree.folders[name]; ok {
			ui.ButtonBase(c).Grow(1).Height(rowHeight).MinWidth(0).Row().Gap(gap).AlignItems(ui.Center).Justify(ui.Start).
				Label("Toggle " + folder.name).Role(ui.RoleDisclosure).Expanded(outline.Open.Has(name)).KeepFocus().TabStop(false).OnClick(func() {
				if outline.Open.Has(name) {
					outline.Open.Remove(name)
				} else {
					outline.Open.Add(name)
				}
			}).Children(func() {
				if tree.parent[name] != "" {
					folderIcon(c, p, folder.kind)
				}
				ui.Text(c, folder.name).SingleLine().Ellipsis("…").TextColor(p.theme.TextMuted)
			})
			return
		}
		match := matches[name]
		a.refPickerRow(c, p, state, repo, match.ref, match.hit.positions)
	}).Grow(1).FillWidth().Label("Reference choices").AutoFocus().OnSubmit(choose).
		HandleInput(func(event ui.InputEvent) bool {
			return event.Kind == ui.InputText && appendPopupSearch(&state.query, event.Text)
		})
	if state.query != "" && state.menuRef == "" {
		clear := func() { state.query = "" }
		search.OnShortcut(0, ui.KeyEscape, clear)
		list.OnShortcut(0, ui.KeyEscape, clear).OnShortcut(0, ui.KeyBackspace, func() { backspacePopupSearch(&state.query) })
	}
	if state.file == "" {
		list.ContextMenu(func(m *ui.Menu) { a.refPickerBranchMenu(m, state, selected()) }).OnShortcut(0, ui.KeySpace, func() {
			if choice := selected(); choice.name != "" && pickerRefDisabled(repo, state, choice) == "" {
				a.toggleBranchFavorite(choice.name)
			}
		})
	}
	if len(matches) == 0 {
		text := "No branches or tags"
		if searching {
			if state.file == "" {
				text = "Branch not found"
			} else {
				text = fmt.Sprintf("'%s' not found", query)
			}
		}
		list.Children(func() { ui.Text(c, text).Padding(inset).TextColor(p.theme.TextMuted) })
	}
	if state.choosePreferred {
		state.choosePreferred, state.selected = false, -1
		preferred := repo.CurrentBranch
		if !searching {
			for _, name := range a.repo().recentCheckouts {
				if match, ok := matches[name]; ok && !isCurrentComparisonRef(repo, name) && pickerRefDisabled(repo, state, match.ref) == "" {
					preferred = name
					break
				}
			}
		}
		var best refPickerMatch
		for index := 0; index < outline.Rows(); index++ {
			match, ok := matches[outline.Item(index)]
			if !ok || pickerRefDisabled(repo, state, match.ref) != "" {
				continue
			}
			sameGroup := best.recent == match.recent && best.ref.group == match.ref.group
			if state.selected < 0 || searching && sameGroup && match.hit.rank > best.hit.rank {
				state.selected, best = index, match
			}
			if !searching && match.ref.name == preferred {
				state.selected = index
				break
			}
		}
		if state.selected >= 0 {
			outline.List.ScrollIntoView(state.selected)
		}
		c.AnimationFrame()
	}
}

func pickerRefDisabled(repo domain.Repository, state *refPickerState, choice branchRef) string {
	if choice.oid == "" {
		return "Reference has no committed revision"
	}
	if comparisonRefOID(repo, choice.name) != choice.oid {
		return "Reference changed. Reopen the selector to refresh it"
	}
	if state.file != "" && isCurrentComparisonRef(repo, choice.name) {
		return "Already on the selected branch"
	}
	return ""
}

func (a *Workspace) choosePickerRef(state *refPickerState, choice branchRef) {
	if a.refPicker != state || choice.name == "" || pickerRefDisabled(a.Model.Active().Repository, state, choice) != "" {
		return
	}
	if state.file != "" {
		a.run(compareBranch, commandTarget{source: choice.name, refOID: choice.oid, file: domain.File{Path: state.file}})
		return
	}
	state.menuRef = choice.name
}

func (a *Workspace) refPickerBranchMenu(m *ui.Menu, state *refPickerState, choice branchRef) {
	if a.refPicker == state && choice.name != "" && pickerRefDisabled(a.Model.Active().Repository, state, choice) == "" {
		a.branchRefMenu(m, commandTarget{source: choice.name, refOID: choice.oid})
	}
}

func (a *Workspace) refPickerRow(c *ui.Context, p tokens, state *refPickerState, repo domain.Repository, choice branchRef, matches []int) {
	display := displayBranch(choice.name)
	label, tip := "Reference "+display, display
	reason := pickerRefDisabled(repo, state, choice)
	if reason != "" {
		tip += " — " + reason
	}
	icon, color := branchIcon, p.theme.TextMuted
	if choice.group == "Tags" {
		icon = tagIcon
	}
	if isCurrentComparisonRef(repo, choice.name) {
		icon, color = favoriteIcon, p.favorite
	}
	text := display
	if !a.refPickerOptions.flat {
		text = path.Base(display)
	}
	row := ui.Row(c).Grow(1).Height(rowHeight).AlignItems(ui.Center)
	menu := func(m *ui.Menu) { a.refPickerBranchMenu(m, state, choice) }
	if state.file == "" && reason == "" {
		row.ContextMenu(menu)
	}
	row.Children(func() {
		if state.file == "" && reason == "" {
			a.branchFavoriteButton(c, p, choice.name, display, row.Hovered(), icon, color)
		}
		control := ui.ButtonBase(c).Grow(1).MinWidth(0).FillHeight().Row().AlignItems(ui.Center).
			Justify(ui.Start).Gap(logToolbarGap).Label(label).Tooltip(tip).TabStop(false).Disabled(reason != "")
		control.Children(func() {
			if state.file != "" || reason != "" {
				ui.Icon(c, icon).Size(logToolbarIconSize, logToolbarIconSize).Shrink(0).TextColor(color)
			}
			branchMatchLabel(c, p, text, label, tip, matches, len([]rune(display))-len([]rune(text)))
			if state.file == "" {
				ui.Box(c).Grow(1)
				ui.Icon(c, chevronRightIcon).Size(logToolbarIconSize, logToolbarIconSize).TextColor(p.theme.TextMuted)
			}
		})
		if state.file != "" {
			control.OnClick(func() { a.choosePickerRef(state, choice) })
			return
		}
		open := state.menuRef == choice.name
		control.PopoverMenuButton(menu, ui.PopoverMenuButtonOptions{At: ui.AnchorTopEnd, Self: ui.AnchorTopStart, Open: &open})
		if open {
			state.menuRef = choice.name
		} else if state.menuRef == choice.name {
			state.menuRef = ""
		}
	})
}
