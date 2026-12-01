package ui

import "fmt"

const (
	previewProjectFile commandID = "project.preview-file"
	keepProjectPreview commandID = "editor.keep-preview-tab"
)

type projectPreviewOpen struct {
	path string
	keep bool
}

func (a *Workspace) projectPreviewDisabled(t commandTarget) string {
	if _, ok := a.projectTree().byPath[t.file.Path]; t.source != "project" || !ok {
		return "Select a Project file"
	}
	if a.Model.Active().Repository.Root != "" && a.ReadRepositoryFile == nil {
		return "Project file reader is unavailable"
	}
	return ""
}

func (a *Workspace) openProjectTreePreview(t commandTarget) {
	if a.activateProjectTreeFile(t, false) {
		return
	}
	if a.Model.Active().Repository.Root != "" {
		a.readFileForCommand(previewProjectFile, t)
		return
	}
	a.openProjectPreviewCode(t.file)
}

func (a *Workspace) activateProjectTreeFile(t commandTarget, keep bool) bool {
	if request := a.repositoryFileRead; request != nil && request.projectPreview != nil && request.projectPreview.path == t.file.Path {
		request.projectPreview.keep = request.projectPreview.keep || keep
		return true
	}
	if !a.activateProjectCode(t.file.Path, keep) {
		return false
	}
	a.cancelSessionNavigation()
	stopRead(&a.repositoryFileRead)
	if keep {
		a.focusProjectTreeFileEditor()
	}
	a.status = fmt.Sprintf("Opened %s", t.file.Path)
	return true
}

func (a *Workspace) focusProjectTreeFileEditor() {
	if entry := a.activeDocument(); entry != nil {
		a.searchFocus = entry.code
	}
}

func (a *Workspace) cancelProjectTreePreview() {
	if request := a.repositoryFileRead; request != nil && request.projectPreview != nil {
		if a.status == "Loading "+request.projectPreview.path+"…" {
			a.status = "File preview canceled"
		}
		stopRead(&a.repositoryFileRead)
	}
}
