package ui

import (
	"fmt"
	"path"
	"strings"

	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

type refPickerState struct {
	root, file, query, appliedQuery string
	session, selected               int
	refs                            []refPickerChoice
	outline                         folderOutline
	menuRef                         string
	choosePreferred, focusSearch    bool
	directories, showTags           bool
}

type refPickerChoice struct {
	name, group, oid string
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
	repo := a.Model.Active().Repository
	state := &refPickerState{
		root: repo.Root, session: a.Model.Index, file: file, selected: -1,
		choosePreferred: true, directories: true, showTags: true,
	}
	for _, name := range repo.Branches {
		if file != "" && isCurrentComparisonRef(repo, name) {
			continue
		}
		state.refs = append(state.refs, refPickerChoice{name, repoBranchGroup(repo, name), comparisonRefOID(repo, name)})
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
	if !branchSearch {
		width, height, label = fileRefPickerWidth, fileRefPickerHeight, "Select Branch to Compare"
	}
	windowWidth, windowHeight := c.Size()
	open := true
	ui.PopoverBase(c.Key(state), anchor, &open, func(panel ui.Element) {
		if !branchSearch {
			panel.AttachTo(anchor, ui.AnchorCenter, ui.AnchorCenter)
		}
		panel.Size(min(width, windowWidth-2*inset), min(height, windowHeight-2*inset)).
			Padding(gap).Gap(logToolbarGap).Background(p.panel).Border(logSearchContentInset, p.theme.Border).
			Radius(logToolbarRadius).Label(label).Column().Children(func() {
			if !branchSearch {
				ui.Text(c, label).Bold().Padding(0, gap).Height(comparisonDirectionHeight)
			}
			a.refPickerContents(c, p, state)
		})
	})
	if !open && a.refPicker == state {
		a.refPicker = nil
		if branchSearch {
			anchor.Focus()
		}
	}
}

func (a *Workspace) refPickerContents(c *ui.Context, p tokens, state *refPickerState) {
	repo := a.Model.Active().Repository
	words := strings.Fields(state.query)
	if state.appliedQuery != state.query {
		state.appliedQuery, state.choosePreferred, state.menuRef = state.query, true, ""
		state.outline.resetOpen(true)
	}
	tree := newFolderTree()
	choices, matches := make(map[string]refPickerChoice), make(map[string][]int)
	for _, group := range []string{"Local", "Remote", "Tags"} {
		if group == "Tags" && !state.showTags {
			continue
		}
		for _, choice := range state.refs {
			if choice.group != group {
				continue
			}
			hit := branchMatch(displayBranch(choice.name), words)
			if len(words) != 0 && len(hit) == 0 {
				continue
			}
			addBranchTreeRef(&tree, choice.name, group, state.directories)
			choices[choice.name], matches[choice.name] = choice, hit
		}
	}
	outline := &state.outline
	outline.prepare(c, p, tree)
	outline.List.Selected = &state.selected
	outline.List.Label = func(index int) string {
		name := outline.Item(index)
		if folder, ok := tree.folders[name]; ok {
			return folder.name
		}
		if reason := pickerRefDisabled(repo, state, choices[name]); reason != "" {
			return displayBranch(name) + " — " + reason
		}
		return displayBranch(name)
	}
	selected := func() refPickerChoice {
		if state.selected >= 0 && state.selected < outline.Rows() {
			return choices[outline.Item(state.selected)]
		}
		return refPickerChoice{}
	}
	choose := func() { a.choosePickerRef(state, selected()) }
	var search, list ui.Element
	logToolbarRow(c).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			placeholder := "Search for branches"
			if state.file != "" && state.showTags {
				placeholder += " and tags"
			}
			search = logSearchField(c, p, &state.query, placeholder, placeholder, "Clear ref search",
				func() { state.query = "" }, func() {
					ui.Icon(c, commitIcons[logSearchIcon]).Size(logToolbarIconSize, logToolbarIconSize).TextColor(p.theme.TextMuted)
				}, nil).AutoFocus().OnSubmit(choose).OnShortcut(0, ui.KeyDown, func() { list.Focus() })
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
		settings := logCompactIcon(c, p, "Branch Popup Settings", logOverflowGlyph).Tooltip("Branch Popup Settings")
		toolbarPopoverMenu(settings, p, func(m *ui.Menu) {
			logCheck(m, "Group by Directory", &state.directories)
			logCheck(m, "Show Tags", &state.showTags)
		})
	})
	if state.focusSearch {
		search.Focus()
		state.focusSearch = false
	}
	divider(c, p)
	list = ui.Outline(c, &outline.OutlineState, tree.roots, func(name string) []string { return tree.children[name] }, func(name string) {
		if folder, ok := tree.folders[name]; ok {
			ui.Row(c).Grow(1).Height(rowHeight).Gap(gap).AlignItems(ui.Center).Children(func() {
				if tree.parent[name] != "" {
					folderIcon(c, p, folder.kind)
				}
				ui.Text(c, folder.name).SingleLine().Ellipsis("…").TextColor(p.theme.TextMuted)
			})
			return
		}
		a.refPickerRow(c, p, state, repo, choices[name], matches[name])
	}).Grow(1).FillWidth().Label("Reference choices").OnSubmit(choose).
		HandleInput(func(event ui.InputEvent) bool {
			if event.Kind != ui.InputText || strings.TrimSpace(event.Text) == "" {
				return false
			}
			state.query += event.Text
			state.focusSearch = true
			return true
		})
	if state.file == "" {
		list.ContextMenu(func(m *ui.Menu) { a.refPickerBranchMenu(m, state, selected()) })
	}
	if len(choices) == 0 {
		text := "No branches or tags"
		if len(words) != 0 {
			text = fmt.Sprintf("'%s' not found", strings.TrimSpace(state.query))
		}
		list.Children(func() { ui.Text(c, text).Padding(inset).TextColor(p.theme.TextMuted) })
	}
	if state.choosePreferred {
		state.choosePreferred, state.selected = false, -1
		for index := 0; index < outline.Rows(); index++ {
			choice, ok := choices[outline.Item(index)]
			if !ok || pickerRefDisabled(repo, state, choice) != "" {
				continue
			}
			if state.selected == -1 || state.file == "" && len(words) == 0 && isCurrentComparisonRef(repo, choice.name) {
				state.selected = index
			}
		}
		if state.selected >= 0 {
			outline.List.ScrollIntoView(state.selected)
		}
		c.AnimationFrame()
	}
}

func pickerRefDisabled(repo domain.Repository, state *refPickerState, choice refPickerChoice) string {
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

func (a *Workspace) choosePickerRef(state *refPickerState, choice refPickerChoice) {
	if a.refPicker != state || choice.name == "" || pickerRefDisabled(a.Model.Active().Repository, state, choice) != "" {
		return
	}
	if state.file != "" {
		a.run(compareBranch, commandTarget{source: choice.name, refOID: choice.oid, file: domain.File{Path: state.file}})
		return
	}
	state.menuRef = choice.name
	state.outline.List.ScrollIntoView(state.selected)
}

func (a *Workspace) refPickerBranchMenu(m *ui.Menu, state *refPickerState, choice refPickerChoice) {
	if a.refPicker == state && choice.name != "" && pickerRefDisabled(a.Model.Active().Repository, state, choice) == "" {
		a.branchRefMenu(m, commandTarget{source: choice.name, refOID: choice.oid})
	}
}

func (a *Workspace) refPickerRow(c *ui.Context, p tokens, state *refPickerState, repo domain.Repository, choice refPickerChoice, matches []int) {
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
	if state.directories {
		text = path.Base(display)
	}
	row := ui.Row(c).Grow(1).Height(rowHeight).AlignItems(ui.Center)
	menu := func(m *ui.Menu) { a.refPickerBranchMenu(m, state, choice) }
	if state.file == "" && reason == "" {
		row.ContextMenu(menu)
	}
	row.Children(func() {
		control := ui.ButtonBase(c).Grow(1).MinWidth(0).FillHeight().Row().AlignItems(ui.Center).
			Justify(ui.Start).Gap(logToolbarGap).Label(label).Tooltip(tip).TabStop(false).Disabled(reason != "")
		control.Children(func() {
			ui.Icon(c, icon).Size(logToolbarIconSize, logToolbarIconSize).Shrink(0).TextColor(color)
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
