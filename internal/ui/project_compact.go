package ui

import (
	"path"
	"slices"
	"strings"
)

type compactProjectTree struct {
	children map[string][]string // Only parents with a compacted child need an override.
	ends     map[string]string   // Hidden directory path to the row that represents it.
	starts   map[string]string   // Compacted row to its first directory path.
}

func (tree projectTreeData) compactDirectories() compactProjectTree {
	compact := compactProjectTree{
		children: make(map[string][]string),
		ends:     make(map[string]string),
		starts:   make(map[string]string),
	}
	var visit func(string)
	visit = func(parent string) {
		items := tree.children[parent]
		var projected []string
		for i, start := range items {
			end := start
			for len(tree.children[end]) == 1 {
				child := tree.children[end][0]
				if _, directory := tree.children[child]; !directory || tree.isModule(child) {
					break
				}
				end = child
			}
			if end != start {
				if projected == nil {
					projected = slices.Clone(items)
				}
				projected[i] = end
				compact.starts[end] = start
				for hidden := path.Dir(end); ; hidden = path.Dir(hidden) {
					compact.ends[hidden] = end
					if hidden == start {
						break
					}
				}
			}
			if len(tree.children[end]) != 0 {
				visit(end)
			}
		}
		if projected != nil {
			compact.children[parent] = projected
		}
	}
	visit(".")
	return compact
}

func (tree projectTreeData) isModule(item string) bool {
	_, hasGoMod := tree.byPath[path.Join(item, "go.mod")]
	return item == "." || hasGoMod
}

func (tree compactProjectTree) row(item string) string {
	if end := tree.ends[item]; end != "" {
		return end
	}
	return item
}

func (tree compactProjectTree) label(item string) string {
	if start := tree.starts[item]; start != "" {
		name := path.Base(start) + strings.TrimPrefix(item, start)
		return strings.ReplaceAll(name, "/", ".")
	}
	return path.Base(item)
}

func (r *repoView) selectedProjectItem() string {
	if r.projectIndex >= 0 && r.projectIndex < r.project.Rows() {
		return r.project.Item(r.projectIndex)
	}
	return ""
}

func (r *repoView) toggleProjectCompaction(tree projectTreeData) {
	if r.projectCompact {
		r.unfoldProjectExpansion(tree.compact)
	} else {
		r.foldProjectExpansion(tree.compact)
	}
	r.projectNavigation++
	r.projectLocate = r.selectedProjectItem()
	r.projectCompact = !r.projectCompact
}

// Propagate the compacted row's expansion to the intermediate directories
// before switching to a tree that may show those directories separately.
func (r *repoView) unfoldProjectExpansion(tree compactProjectTree) {
	for end, start := range tree.starts {
		open := r.project.Open.Has(end)
		for item, parent := path.Dir(end), path.Dir(start); item != parent; item = path.Dir(item) {
			if open {
				r.project.Open.Add(item)
			} else {
				r.project.Open.Remove(item)
			}
		}
	}
}

// A compacted row is initially open only if every directory it represents
// was open. An outer collapsed directory still hides the contents.
func (r *repoView) foldProjectExpansion(tree compactProjectTree) {
	for end, start := range tree.starts {
		if !r.project.Open.Has(end) {
			continue
		}
		for item, parent := path.Dir(end), path.Dir(start); item != parent; item = path.Dir(item) {
			if !r.project.Open.Has(item) {
				r.project.Open.Remove(end)
				break
			}
		}
	}
}

func (r *repoView) reconcileProjectCompaction(previous compactProjectTree) {
	if !r.projectCompact {
		return
	}
	r.unfoldProjectExpansion(previous)
	compact := r.projectTree.compact
	r.foldProjectExpansion(compact)
	if selected := r.selectedProjectItem(); r.projectLocate == "" && selected != compact.row(selected) {
		r.projectLocate = selected
	}
}
