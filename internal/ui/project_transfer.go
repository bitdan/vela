package ui

import (
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

const (
	commandProjectCopyTo commandID = "project.copy-to"
	commandProjectMoveTo commandID = "project.move-to"
)

func (a *Workspace) projectTransferMenu(m *ui.Menu, target commandTarget) {
	a.menuGroup(m, target, commandProjectCopyTo, commandProjectMoveTo)
}

type projectTransfer struct {
	directory string
	tree      projectTreeData
	folders   ui.OutlineState[string]
	selected  int
}

func newProjectTransfer(tree projectTreeData, directory string) *projectTransfer {
	s := &projectTransfer{directory: directory, tree: tree, selected: -1}
	s.folders.Generation = 1 // The dialog holds one immutable Project tree snapshot.
	s.folders.List.Selected = &s.selected
	s.folders.Open.Add(".")
	for dir := path.Dir(directory); dir != "."; dir = path.Dir(dir) {
		s.folders.Open.Add(dir)
	}
	return s
}

func (s *projectTransfer) destination(source domain.ProjectPathSnapshot) (string, string) {
	return projectTransferDestination(s.directory, source.Path, source.Directory)
}

func projectTransferDestination(directory, source string, folder bool) (string, string) {
	if directory == "" {
		return "", "Enter a destination directory"
	}
	dir := strings.TrimRight(filepath.ToSlash(directory), "/")
	if !fs.ValidPath(dir) || strings.ContainsAny(dir, "\\:\x00\r\n") {
		return "", "Enter a directory relative to the project root"
	}
	if strings.EqualFold(path.Dir(source), dir) {
		return "", "Choose a different destination directory"
	}
	if folder && projectPathContains(source, dir) {
		return "", "Choose a destination outside the source directory"
	}
	if dir == "." {
		return path.Base(source), ""
	}
	return dir + "/" + path.Base(source), ""
}

func (s *projectTransfer) children(dir string) []string {
	children := s.tree.children[dir]
	// The Project tree sorts directories ahead of files.
	for i, child := range children {
		if _, folder := s.tree.children[child]; !folder {
			children = children[:i]
			break
		}
	}
	if len(children) == 0 {
		return nil
	}
	return children
}

func (a *Workspace) projectTransferView(c *ui.Context, p tokens, s *projectFileDialog) {
	transfer := s.transfer
	w, h := c.Size()
	title := strings.TrimSuffix(commandLabel(s.id), "…")
	apply := func() { a.run(applyProjectFile, commandTarget{}) }
	ui.DialogBase(c, &s.open, func(_ ui.Element, panel ui.Element) {
		panel.Width(min(w-32, projectTransferDialogWidth)).Background(p.panel).Border(1, p.theme.Border).Radius(6).Column().
			Label("Project file action dialog").Children(func() {
			heading(c, p, title, "")
			ui.Column(c).FillWidth().Padding(inset).Gap(gap).Children(func() {
				if s.loading {
					ui.Text(c, "Inspecting project item…")
				} else if s.op.Source.Path != "" {
					ui.Text(c, "Source: "+s.op.Source.Path).FillWidth().SingleLine().Ellipsis("…").Tooltip(s.op.Source.Path)
				}
				ui.Text(c, "To directory")
				ui.TextInput(c, &transfer.directory).Label("Destination directory").FillWidth().AutoFocus().
					OnChange(func() { transfer.selected = -1 }).OnSubmit(apply)
				transfer.folderView(c, p, a.Model.Active().Repository.Name, min(h/3, projectTransferTreeHeight))
				reason := a.disabledFor(applyProjectFile, commandTarget{})
				message, color := "Enter a path relative to the project root. Use . for the root.", p.theme.TextMuted
				if s.message != "" {
					message, color = s.message, p.theme.Danger
				} else if reason != "" && !s.loading {
					message = reason
				}
				ui.Text(c, message).FillWidth().TextColor(color)
				ui.Row(c).FillWidth().Gap(gap).Justify(ui.End).Children(func() {
					ui.Button(c, "Cancel").OnClick(func() { a.run(closeProjectFile, commandTarget{}) })
					ui.PrimaryButton(c, title).Label("Apply project file action").Disabled(reason != "").Tooltip(reason).OnClick(apply)
				})
			})
		})
	})
	if !s.open && a.projectFile == s {
		a.cancelProjectFileDialog()
	}
}

func (s *projectTransfer) folderView(c *ui.Context, p tokens, repoName string, height float32) {
	folderPrefix(c, p, &s.folders)
	ui.Outline(c, &s.folders, []string{"."}, s.children, func(dir string) {
		name := path.Base(dir)
		if dir == "." {
			name = repoName
		}
		row := ui.Row(c).FillWidth().Height(rowHeight).Gap(gap).AlignItems(ui.Center).Children(func() {
			folderIcon(c, p, folderNode)
			ui.Text(c, name).Label("Destination folder " + dir).SingleLine().Ellipsis("…").Tooltip(dir)
		})
		if row.RowDoubleClicked() && len(s.children(dir)) != 0 {
			row.SetChanged().OnChange(func() {
				if s.folders.Open.Has(dir) {
					s.folders.Open.Remove(dir)
				} else {
					s.folders.Open.Add(dir)
				}
			})
		}
	}).FillWidth().Height(height).Background(p.editor).Border(1, p.theme.Border).Radius(p.theme.Radius).
		Label("Destination folders").OnChange(func() {
		if s.selected >= 0 && s.selected < s.folders.Rows() {
			s.directory = s.folders.Item(s.selected)
		}
	})
}
