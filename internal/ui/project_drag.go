package ui

import (
	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

type projectDrag struct {
	root, source         string
	repositoryNavigation uint64
	folder               bool
}

func (a *Workspace) projectDragRows(r *repoView, root string) func([]int) any {
	navigation := a.repositoryNavigation
	return func(rows []int) any {
		if len(rows) != 1 || navigation != a.repositoryNavigation || root != a.Model.Active().Repository.Root {
			return nil
		}
		// Crossing the drag threshold supersedes the second press, even if
		// Move is disabled or the double-click has yet to reach OnSubmit.
		r.projectPointerDragged, r.projectPointerItem = true, ""
		source := r.project.Item(rows[0])
		target := commandTarget{source: "project", file: domain.File{Path: source}}
		if a.disabledFor(commandProjectMoveTo, target) != "" {
			return nil
		}
		_, folder := r.projectTree.children[source]
		return projectDrag{root: root, source: source, repositoryNavigation: navigation, folder: folder}
	}
}

func (a *Workspace) projectDropFolder(row ui.Element, p tokens, directory string) {
	if drag, over := ui.DragOver[projectDrag](row); over {
		if target, valid := a.projectDropTarget(drag, directory); valid && a.disabledFor(commandProjectMoveTo, target) == "" {
			row.Border(1, p.theme.Focus)
		}
	}
	if drag, dropped := ui.Drop[projectDrag](row); dropped {
		row.SetChanged().OnChange(func() {
			if target, valid := a.projectDropTarget(drag, directory); valid {
				a.run(commandProjectMoveTo, target)
			}
		})
	}
}

func (a *Workspace) projectDropTarget(drag projectDrag, directory string) (commandTarget, bool) {
	if drag.root != a.Model.Active().Repository.Root || drag.repositoryNavigation != a.repositoryNavigation {
		return commandTarget{}, false
	}
	tree := a.repo().projectTree
	_, sourceFolder := tree.children[drag.source]
	_, sourceFile := tree.byPath[drag.source]
	if _, targetFolder := tree.children[directory]; !targetFolder || sourceFolder != drag.folder || (!sourceFolder && !sourceFile) {
		return commandTarget{}, false
	}
	if _, reason := projectTransferDestination(directory, drag.source, sourceFolder); reason != "" {
		return commandTarget{}, false
	}
	return commandTarget{source: "project", file: domain.File{Path: drag.source}, projectMoveDirectory: directory}, true
}
