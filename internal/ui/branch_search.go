package ui

import (
	"path"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

const headBranchNode = "\x00HEAD"

type branchRef struct {
	name, group, oid string
}

type branchTreeMatch struct {
	ref       branchRef
	positions []int
}

func repositoryBranchRefs(repo domain.Repository) []branchRef {
	refs := make([]branchRef, 0, len(repo.Branches))
	for _, name := range repo.Branches {
		refs = append(refs, branchRef{name: name, group: repoBranchGroup(repo, name)})
	}
	return refs
}

func (a *Workspace) branchRows(c *ui.Context, p tokens) {
	s, r := a.Model.Active(), a.repo()
	clear := func() { r.branchQuery = "" }
	ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
		logToolbarRow(c).Children(func() {
			ui.Column(c).FillWidth().MinWidth(0).Children(func() {
				search := logSearchField(c, p, &r.branchQuery, "Filter branches", "Branch or tag", "Clear branch search", clear, func() {
					ui.Icon(c, commitIcons[logSearchIcon]).Size(logToolbarIconSize, logToolbarIconSize).Shrink(0).TextColor(p.theme.TextMuted)
				}, nil)
				search.OnShortcut(0, ui.KeyEscape, clear)
				if r.branchSearchFocus {
					search.Focus()
					r.branchSearchFocus = false
				}
			})
		})
		divider(c, p)
		words := strings.Fields(r.branchQuery)
		searching := len(words) != 0
		outline := r.branchOutline()
		tree := newFolderTree()
		head := "HEAD"
		attached := s.Repository.CurrentBranch != "" && s.Repository.CurrentBranch != "Detached HEAD"
		if attached {
			head = "HEAD (Current Branch)"
		}
		headMatch := branchMatch(head, words)
		if !searching || len(headMatch) != 0 {
			tree.add("", headBranchNode)
		}
		matches := addMatchingBranchRefs(&tree, repositoryBranchRefs(s.Repository), words, true, true)
		outline.prepare(c, p, tree)
		selection := r.selectedBranches()
		outline.List.Selected = &r.branchIndex
		if searching {
			outline.List.Selected = &r.branchResultIndex
		}
		outline.List.Selection = &selection.chosen
		// IDEA leaves a multi-selection intact when right-clicking anywhere in the tree.
		outline.List.MenuKeepsSelection = selection.chosen.Len() > 1
		outline.List.Label = func(i int) string {
			item := outline.Item(i)
			if item == headBranchNode {
				return head
			}
			if group, ok := tree.folders[item]; ok {
				return group.name
			}
			return displayBranch(item)
		}
		contextMenu := func(m *ui.Menu) {
			for _, name := range selection.order {
				if _, isGroup := tree.folders[name]; isGroup {
					return
				}
			}
			switch len(selection.order) {
			case 1:
				name := selection.order[0]
				if name != headBranchNode {
					a.branchMenu(m, name)
				} else if attached {
					a.branchMenu(m, s.Repository.CurrentBranch)
				} else if s.Repository.Head != "" {
					a.menu(m, copyHash, commandTarget{source: s.Repository.Head})
				}
			case 2:
				pair := branchPairForSelection(s.Repository, selection.order)
				if pair.firstRef != "" && pair.secondRef != "" {
					a.menuGroup(m, commandTarget{branchPair: pair}, compareBranches, showBranchFilesDiff)
				}
			}
		}
		list := ui.Outline(c.Key(searching), &outline.OutlineState, tree.roots, func(item string) []string { return tree.children[item] }, func(name string) {
			if group, ok := tree.folders[name]; ok {
				ui.Row(c).Grow(1).Height(rowHeight).Gap(gap).AlignItems(ui.Center).Children(func() {
					if tree.parent[name] != "" {
						folderIcon(c, p, folderNode)
					}
					branchMatchLabel(c, p, group.name, "Branch folder "+strings.ReplaceAll(strings.TrimPrefix(name, "\x00"), "\x00", "/"), group.name, branchMatch(group.name, words), 0)
				})
				return
			}
			icon, color := branchIcon, p.theme.TextMuted
			if branchGroup(name) == "Tags" {
				icon = tagIcon
			}
			if name == s.Repository.CurrentBranch || name == headBranchNode {
				icon, color = favoriteIcon, p.favorite
			}
			ui.Row(c).Grow(1).Height(rowHeight).Gap(logToolbarRadius).AlignItems(ui.Center).
				Children(func() {
					ui.Icon(c, icon).Size(logToolbarIconSize, logToolbarIconSize).TextColor(color)
					if name == headBranchNode {
						branchMatchLabel(c, p, head, head, s.Repository.CurrentBranch, headMatch, 0)
					} else {
						display := displayBranch(name)
						base := path.Base(display)
						branchMatchLabel(c, p, base, display, display, matches[name].positions, len([]rune(display))-len([]rune(base)))
					}
				})
		}).Grow(1).FillWidth().Label("Branches list").ContextMenu(contextMenu).HandleInput(func(event ui.InputEvent) bool {
			if event.Kind != ui.InputText || strings.TrimSpace(event.Text) == "" {
				return false
			}
			r.branchQuery += event.Text
			r.branchSearchFocus = true
			return true
		})
		changed := list.Changed()
		if changed && c.Modifiers()&(ui.Shift|ui.Cmd) == ui.Shift {
			// A Shift interval is ordered by its rows, even when extended up.
			selection.order = selection.order[:0]
		}
		selection.update(outline, tree)
		if changed && len(selection.order) == 1 {
			name := selection.order[0]
			if name == headBranchNode {
				name = s.Repository.CurrentBranch
			}
			if _, isGroup := tree.folders[name]; name != "" && !isGroup {
				a.run(selectBranch, commandTarget{source: name})
			}
		}
		if len(tree.roots) == 0 {
			list.Children(func() { ui.Text(c, "No matching branches").Padding(inset).TextColor(p.theme.TextMuted) })
		}
	})
}

func addMatchingBranchRefs(tree *folderTree, refs []branchRef, words []string, directories, showTags bool) map[string]branchTreeMatch {
	matches := make(map[string]branchTreeMatch)
	for _, group := range []string{"Local", "Remote", "Tags"} {
		if group == "Tags" && !showTags {
			continue
		}
		for _, ref := range refs {
			if ref.group != group {
				continue
			}
			positions := branchMatch(displayBranch(ref.name), words)
			if len(words) != 0 && len(positions) == 0 {
				continue
			}
			addBranchTreeRef(tree, ref.name, group, directories)
			matches[ref.name] = branchTreeMatch{ref: ref, positions: positions}
		}
	}
	return matches
}

func addBranchTreeRef(tree *folderTree, name, group string, directories bool) {
	parent := tree.folder("", group, folderNode)
	if dir := path.Dir(displayBranch(name)); directories && dir != "." {
		for segment := range strings.SplitSeq(dir, "/") {
			parent = tree.folder(parent, segment, folderNode)
		}
	}
	tree.add(parent, name)
}

// Prefer a contiguous fragment, then try the letters in order. Like the
// IDEA branch matcher, a multiword query highlights its longest matching word.
func branchMatch(name string, words []string) []int {
	if len(words) == 0 {
		return nil
	}
	label := []rune(strings.ToLower(name))
	var best []int
	for _, word := range words {
		pattern := []rune(strings.ToLower(word))
		if len(pattern) <= len(best) || len(pattern) > len(label) {
			continue
		}
		for i := 0; i+len(pattern) <= len(label); i++ {
			if slices.Equal(label[i:i+len(pattern)], pattern) {
				best = make([]int, len(pattern))
				for j := range best {
					best[j] = i + j
				}
				break
			}
		}
		if len(best) == len(pattern) {
			continue
		}
		var candidate []int
		for i, ch := range label {
			if ch == pattern[len(candidate)] {
				candidate = append(candidate, i)
				if len(candidate) == len(pattern) {
					best = candidate
					break
				}
			}
		}
	}
	return best
}

func branchMatchLabel(c *ui.Context, p tokens, text, label, tip string, matches []int, offset int) {
	for len(matches) != 0 && matches[0] < offset {
		matches = matches[1:]
	}
	if len(matches) == 0 {
		ui.Text(c, text).Label(label).Tooltip(tip).SingleLine().Ellipsis("…")
		return
	}
	runes := []rune(text)
	var spans []ui.Span
	start := 0
	for len(matches) != 0 {
		from, to := matches[0]-offset, matches[0]-offset+1
		matches = matches[1:]
		for len(matches) != 0 && matches[0]-offset == to {
			to++
			matches = matches[1:]
		}
		if from > start {
			spans = append(spans, ui.Span{Text: string(runes[start:from])})
		}
		spans = append(spans, ui.Span{Text: string(runes[from:to]), Background: p.branchSearchMatch})
		start = to
	}
	spans = append(spans, ui.Span{Text: string(runes[start:])})
	ui.RichText(c, spans...).Label(label).Tooltip(tip).SingleLine().Ellipsis("…")
}
