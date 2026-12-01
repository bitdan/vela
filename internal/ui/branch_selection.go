package ui

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

type branchPair struct {
	root, firstRef, secondRef string
}

type branchTreeSelection struct {
	chosen ui.Selection[string]
	order  []string
}

func (r *repoView) selectedBranches() *branchTreeSelection {
	if strings.TrimSpace(r.branchQuery) != "" {
		return &r.branchResultSelection
	}
	return &r.branchSelection
}

// MyGo holds the selection as a set. Retain the order in which rows were added
// and visit newly selected range rows in tree order. Drop filtered or collapsed rows.
func (s *branchTreeSelection) update(outline *folderOutline, tree folderTree) {
	for item := range s.chosen.All() {
		parent, visible := tree.parent[item]
		for parent != "" && visible {
			visible = outline.Open.Has(parent)
			parent = tree.parent[parent]
		}
		if !visible {
			s.chosen.Remove(item)
		}
	}
	s.order = slices.DeleteFunc(s.order, func(item string) bool { return !s.chosen.Has(item) })
	if len(s.order) == s.chosen.Len() {
		return
	}
	known := make(map[string]bool, len(s.order))
	for _, item := range s.order {
		known[item] = true
	}
	for i := range outline.Rows() {
		item := outline.Item(i)
		if s.chosen.Has(item) && !known[item] {
			s.order = append(s.order, item)
		}
	}
}

func branchPairForSelection(repo domain.Repository, names []string) branchPair {
	if len(names) != 2 {
		return branchPair{}
	}
	first, second := names[0], names[1]
	if first == headBranchNode {
		first, second = second, first
	}
	ref := func(name string) string {
		switch {
		case name == headBranchNode:
			if repo.Head != "" && repo.CurrentBranch != "" && repo.CurrentBranch != "Detached HEAD" {
				return "refs/heads/" + repo.CurrentBranch
			}
		case repoBranchGroup(repo, name) == "Local":
			return "refs/heads/" + name
		case repoBranchGroup(repo, name) == "Remote":
			return "refs/remotes/" + strings.TrimPrefix(name, "refs/remotes/")
		}
		return ""
	}
	return branchPair{root: repo.Root, firstRef: ref(first), secondRef: ref(second)}
}
