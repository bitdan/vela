package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	native "github.com/egoist/mygo/ui"
	"vela/internal/adapters/gitcli"
	"vela/internal/application"
)

const (
	projectCompactOption = "Compact Middle Packages"
	projectCompactFolder = "Project folder dest.deep.leaf"
	projectCompactChild  = "dest/deep/leaf/existing.txt"
)

func openProjectCompactOption(t *testing.T, tt *native.Tester, checked bool) {
	t.Helper()
	clickProjectTreeLabel(t, tt, "Project View Options")
	if option, ok := tt.AccessByRole(native.RoleMenuItemCheckBox, projectCompactOption); !ok || option.Checked != checked || option.Disabled {
		t.Fatalf("Project compact option = %+v, want checked %t and enabled", option, checked)
	}
}

func TestProjectCompactToggleAndExpand(t *testing.T) {
	app, tt, repo := newProjectFileResultTesterWithFiles(t, true,
		projectTreeFile, projectCompactChild,
		"mixed/nested/view.txt", "mixed/readme.txt", "modules/backend/go.mod",
	)
	checkVisible := func(label string, want bool) {
		t.Helper()
		if _, visible := tt.Find(label); visible != want {
			t.Fatalf("visibility of %q = %t, want %t", label, visible, want)
		}
	}
	checkVisible("Project folder "+repo.Name, true)
	checkVisible(projectTreeFolder, true)
	checkVisible("Project folder mixed", true)
	checkVisible("Project folder modules", true)
	checkVisible(projectCompactFolder, true)
	checkVisible("Project folder dest", false)
	checkVisible("Project folder deep", false)

	checkSelection := func(path, label string, childVisible bool) {
		t.Helper()
		checkProjectFileResultSelection(t, app, tt, path, label)
		checkVisible(projectCompactChild, childVisible)
		if !tt.Focused("Project tree") {
			t.Fatal("Project tree lost keyboard focus")
		}
	}
	clickProjectTreeLabel(t, tt, projectCompactFolder)
	checkSelection("dest/deep/leaf", projectCompactFolder, false)
	clickProjectTreeLabel(t, tt, projectCompactFolder)
	checkSelection("dest/deep/leaf", projectCompactFolder, true)
	tt.Advance(time.Second)
	clickProjectTreeLabel(t, tt, projectCompactFolder)
	clickProjectTreeLabel(t, tt, projectCompactFolder)
	checkSelection("dest/deep/leaf", projectCompactFolder, false)
	tt.Key(0, native.KeyEnter)
	checkSelection("dest/deep/leaf", projectCompactFolder, true)
	tt.Key(0, native.KeyRight)
	checkSelection(projectCompactChild, projectCompactChild, true)
	tt.Key(0, native.KeyLeft)
	checkSelection("dest/deep/leaf", projectCompactFolder, true)
	if app.activeDocument() != nil {
		t.Fatal("compacted directory navigation opened an editor tab")
	}

	openProjectCompactOption(t, tt, true)
	chooseProjectFileResultMenu(t, tt, projectCompactOption)
	checkVisible("Project folder dest", true)
	checkVisible("Project folder deep", true)
	checkVisible(projectCompactFolder, false)
	checkVisible(projectCompactChild, true)
	checkProjectFileResultSelection(t, app, tt, "dest/deep/leaf", "Project folder leaf")
	clickProjectTreeLabel(t, tt, "Project folder dest")
	openProjectCompactOption(t, tt, false)
	chooseProjectFileResultMenu(t, tt, projectCompactOption)
	checkVisible(projectCompactChild, true)
	checkProjectFileResultSelection(t, app, tt, "dest/deep/leaf", projectCompactFolder)
	clickProjectTreeLabel(t, tt, "Project")
	checkVisible(projectCompactFolder, false)
	clickProjectTreeLabel(t, tt, "Project")
	checkVisible(projectCompactChild, true)
	checkProjectFileResultSelection(t, app, tt, "dest/deep/leaf", projectCompactFolder)
}

func TestProjectCompactRefreshPreservesExpansion(t *testing.T) {
	app, tt, repo := newProjectFileResultTesterWithFiles(t, true, projectTreeFile, projectCompactChild)
	clickProjectTreeLabel(t, tt, projectCompactFolder)
	tt.Key(0, native.KeyRight)
	tt.Key(0, native.KeyRight)
	checkProjectFileResultSelection(t, app, tt, projectCompactChild, projectCompactChild)

	addSibling := func(dir, name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo.Root, filepath.FromSlash(dir), name), []byte("sibling"), 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		updated, err := gitcli.New().ReadRepository(ctx, repo.Root)
		if err != nil {
			t.Fatal(err)
		}
		app.installBackgroundRepository(updated)
		tt.Frame()
	}
	addSibling("dest", "readme.txt")
	if _, visible := tt.Find("Project folder deep.leaf"); !visible {
		t.Fatal("adding a file alongside deep did not split the compacted row")
	}
	checkProjectFileResultSelection(t, app, tt, projectCompactChild, projectCompactChild)

	clickProjectTreeLabel(t, tt, "Project folder deep.leaf")
	tt.Key(0, native.KeyLeft)
	addSibling("dest/deep", "notes.txt")
	if _, visible := tt.Find("Project folder deep"); !visible {
		t.Fatal("refresh did not show deep as a separate folder")
	}
	if _, visible := tt.Find("dest/deep/notes.txt"); visible {
		t.Fatal("refresh reopened a directory from a collapsed compacted row")
	}
}

func TestProjectCompactNewFileTargetsDeepestFolder(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			app, tt, repo := newProjectFileResultTesterWithFiles(t, theme == "dark", projectTreeFile, projectCompactChild)
			clickProjectTreeLabel(t, tt, projectCompactFolder)
			tt.Key(0, native.KeyRight)
			if _, visible := tt.Find(projectCompactChild); !visible {
				t.Fatal("Right did not expand the compacted folder")
			}
			tt.Key(0, native.KeyContextMenu)
			chooseProjectFileResultMenu(t, tt, "Copy Path/Reference…", "Path From Repository Root")
			if got := tt.Clipboard(); got != "dest/deep/leaf" {
				t.Fatalf("keyboard context menu copied %q, want dest/deep/leaf", got)
			}
			if err := tt.RightClick(projectCompactFolder); err != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem("Paste"); err == nil || !strings.Contains(err.Error(), "disabled") {
				t.Fatalf("Paste should be disabled without a copied Project item: %v", err)
			}
			chooseProjectFileResultMenu(t, tt, "New", "File…")
			const destinationField = "Project destination path"
			if field, ok := tt.Access(destinationField); !ok || field.Value != "dest/deep/leaf/untitled" || !tt.Focused(destinationField) {
				t.Fatalf("New File destination and focus = %+v, want dest/deep/leaf/untitled and focused", field)
			}
			tt.Key(0, native.KeyEnd)
			tt.Type(" 新文件.txt")
			clickProjectTreeLabel(t, tt, "Apply project file action")
			const created = "dest/deep/leaf/untitled 新文件.txt"
			checkProjectFileResultContents(t, repo.Root, created, "")
			checkProjectFileResultContents(t, repo.Root, projectCompactChild, projectFileResultContents)
			checkProjectFileResultGitState(t, app, repo)
			checkProjectFileResultSelection(t, app, tt, created, created)
			if doc := app.activeDocument(); doc == nil || doc.path != created || doc.isProjectPreview() || !tt.Focused("Source editor") {
				t.Fatalf("New File did not focus an ordinary editor tab for %q: %+v", created, doc)
			}
			if dir := os.Getenv("VELA_SCREENSHOTS"); dir != "" {
				if got := tt.Image().Bounds().Size(); got.X != 1440 || got.Y != 900 {
					t.Fatalf("screenshot size = %v, want 1440×900", got)
				}
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				writeScreenshot(t, tt, filepath.Join(dir, "project-compact-"+theme+".png"))
				openProjectCompactOption(t, tt, true)
				writeScreenshot(t, tt, filepath.Join(dir, "project-compact-options-"+theme+".png"))
			}
		})
	}
}

func TestProjectCompactEmptyTree(t *testing.T) {
	layout := application.DefaultLayout()
	layout.HideGit = true
	_, tt, _ := newProjectTreeTester(t, layout, false)
	openProjectCompactOption(t, tt, true)
	chooseProjectFileResultMenu(t, tt, projectCompactOption)
	if !tt.HasText("No project files") || tt.HasText("Project tree") {
		t.Fatal("changing a view option replaced the empty Project placeholder")
	}
	if locate, ok := tt.Access("Select Opened File"); !ok || !locate.Disabled {
		t.Fatal("Select Opened File should be disabled with no Project files")
	}
}
