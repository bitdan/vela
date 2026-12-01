package ui

import (
	"context"
	"testing"
	"time"

	native "github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

func startProjectDrag(t *testing.T, tt *native.Tester, from, to string) (float32, float32) {
	t.Helper()
	source, ok := tt.Find(from)
	if !ok {
		t.Fatalf("missing drag source %q", from)
	}
	destination, ok := tt.Find(to)
	if !ok {
		t.Fatalf("missing drag target %q", to)
	}
	x, y := source.X+source.W/2, source.Y+source.H/2
	tt.Press(x, y)
	tt.Move(x+12, y)
	x, y = destination.X+destination.W/2, destination.Y+destination.H/2
	tt.Move(x, y)
	return x, y
}

func expandProjectDragFolders(t *testing.T, tt *native.Tester) {
	t.Helper()
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	tt.Key(0, native.KeyRight)
	clickProjectTreeLabel(t, tt, "Project folder dest")
	tt.Key(0, native.KeyRight)
}

func TestProjectDragMove(t *testing.T) {
	for _, move := range []struct {
		theme, source, label, destination, directory, target, contents string
	}{
		{"dark", projectTreeFile, projectTreeFile, "Project folder dest", "dest", "dest/sample.txt", "dest/sample.txt"},
		{"light", "src", projectTreeFolder, "Project folder deep", "dest/deep", "dest/deep/src", "dest/deep/src/sample.txt"},
	} {
		t.Run(move.theme, func(t *testing.T) {
			app, tt, repo := newProjectFileResultTester(t, move.theme == "dark")
			expandProjectDragFolders(t, tt)
			checkProjectFileResultSelection(t, app, tt, "dest", "Project folder dest")
			_, y := startProjectDrag(t, tt, move.label, move.destination)
			tree, ok := tt.Find("Project tree")
			if !ok {
				t.Fatal("missing Project tree")
			}
			// Keep MyGo's drag preview clear of the destination label.
			x := tree.X + tree.W*0.8
			tt.Move(x, y)
			screenshotProjectTransfer(t, tt, "project-drag-hover-"+move.theme)
			tt.Release(x, y)

			dialog := app.projectFile
			if dialog == nil || dialog.id != commandProjectMoveTo || dialog.op.Source.Path != move.source {
				t.Fatalf("drop did not open Move for the dragged item: %+v", dialog)
			}
			if app.activeDocument() != nil {
				t.Fatal("dragging opened a file preview")
			}
			if !tt.Focused(projectTransferField) {
				t.Fatal("the dropped destination field did not receive focus")
			}
			checkProjectTransferDirectory(t, tt, move.directory)
			checkProjectTransferApply(t, tt, false)
			checkProjectFileResultContents(t, repo.Root, projectTreeFile, projectFileResultContents)
			checkProjectTransferMissing(t, repo.Root, move.target)
			screenshotProjectTransfer(t, tt, "project-drag-move-"+move.theme)

			if move.theme == "dark" {
				clickProjectTreeLabel(t, tt, projectTransferApply)
			} else {
				tt.Key(0, native.KeyEnter)
			}
			checkProjectTransferClosed(t, tt)
			checkProjectFileResultContents(t, repo.Root, move.contents, projectFileResultContents)
			checkProjectTransferMissing(t, repo.Root, move.source)
			label := move.target
			if dialog.op.Source.Directory {
				label = projectTreeFolder
			}
			checkProjectFileResultSelection(t, app, tt, move.target, label)
			if !tt.Focused("Project tree") {
				t.Fatal("the completed Move did not return focus to the Project tree")
			}
			checkProjectFileResultGitState(t, app, repo)
		})
	}
}

func TestProjectDragRejectsInvalidTargets(t *testing.T) {
	app, tt, repo := newProjectFileResultTester(t, true)
	expandProjectDragFolders(t, tt)
	app.InspectProjectPath = func(context.Context, domain.Repository, string, func(domain.ProjectPathSnapshot, error)) {
		t.Fatal("an invalid drag started a source inspection")
	}
	for _, attempt := range []struct{ source, target string }{
		{"Project folder dest", "Project folder dest"},
		{"Project folder dest", "Project folder deep"},
		{"Project folder dest", "Project folder vela-project"},
		{"Project folder dest", projectTreeFile},
		{"Project folder vela-project", projectTreeFolder},
	} {
		x, y := startProjectDrag(t, tt, attempt.source, attempt.target)
		tt.Release(x, y)
		checkProjectTransferClosed(t, tt)
		tt.Advance(time.Second)
	}
	checkProjectFileResultContents(t, repo.Root, projectTreeFile, projectFileResultContents)
	checkProjectFileResultContents(t, repo.Root, "dest/deep/existing.txt", projectFileResultContents)
	checkProjectTransferMissing(t, repo.Root, "dest/deep/dest")
	checkProjectFileResultGitState(t, app, repo)
}

func TestProjectDragCancel(t *testing.T) {
	app, tt, repo := newProjectFileResultTester(t, true)
	expandProjectDragFolders(t, tt)
	clickProjectTreeLabel(t, tt, projectTreeFile)
	inspect := app.InspectProjectPath
	inspections := 0
	app.InspectProjectPath = func(ctx context.Context, repo domain.Repository, name string, done func(domain.ProjectPathSnapshot, error)) {
		inspections++
		inspect(ctx, repo, name, done)
	}
	x, y := startProjectDrag(t, tt, projectTreeFile, "Project folder dest")
	tt.Key(0, native.KeyEscape)
	tt.Release(x, y)
	checkProjectTransferClosed(t, tt)
	if inspections != 0 {
		t.Fatal("Escape allowed the canceled drag to inspect the source")
	}
	if doc := app.activeDocument(); doc == nil || !doc.isProjectPreview() || !tt.Focused("Project tree") {
		t.Fatal("the canceled drag did not retain the preview and Project tree focus")
	}

	tt.Advance(time.Second)
	x, y = startProjectDrag(t, tt, projectTreeFile, "Project folder dest")
	tt.Move(x, y+200)
	tt.Release(x, y+200)
	checkProjectTransferClosed(t, tt)
	if inspections != 0 {
		t.Fatal("releasing over empty space started a source inspection")
	}

	tt.Advance(time.Second)
	x, y = startProjectDrag(t, tt, projectTreeFile, "Project folder vela-project")
	tt.Release(x, y)
	checkProjectTransferDirectory(t, tt, ".")
	checkProjectTransferApply(t, tt, false)
	tt.Key(0, native.KeyEscape)
	checkProjectTransferClosed(t, tt)
	if inspections != 1 || !tt.Focused("Project tree") {
		t.Fatal("canceling after the drop did not return to the Project tree")
	}
	checkProjectFileResultSelection(t, app, tt, projectTreeFile, projectTreeFile)
	checkProjectTransferMissing(t, repo.Root, "sample.txt")
	checkProjectFileResultContents(t, repo.Root, projectTreeFile, projectFileResultContents)
	checkProjectFileResultGitState(t, app, repo)
}

func TestProjectDragDisabled(t *testing.T) {
	app, tt, repo := newProjectFileResultTester(t, true)
	expandProjectDragFolders(t, tt)
	x, y := startProjectDrag(t, tt, projectTreeFile, "Project folder dest")
	app.ManageProjectFiles = nil
	app.InspectProjectPath = func(context.Context, domain.Repository, string, func(domain.ProjectPathSnapshot, error)) {
		t.Fatal("the disabled Move attempted to inspect the source")
	}
	tt.Frame()
	tt.Release(x, y)
	checkProjectTransferClosed(t, tt)
	tt.Advance(time.Second)
	x, y = startProjectDrag(t, tt, projectTreeFile, "Project folder dest")
	tt.Release(x, y)
	checkProjectTransferClosed(t, tt)
	tt.Advance(time.Second)
	clickProjectTreeLabel(t, tt, "Project folder dest")
	x, y = startProjectDrag(t, tt, "Project folder dest", projectTreeFolder)
	tt.Release(x, y)
	checkProjectTransferClosed(t, tt)
	if _, ok := tt.Find("Project folder deep"); !ok {
		t.Fatal("a disabled drag of a recently clicked directory collapsed it")
	}
	if err := tt.RightClick(projectTreeFile); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Refactor", "Move…"); err == nil {
		t.Fatal("the context menu accepted the disabled Move")
	}
	checkProjectTransferClosed(t, tt)
	checkProjectFileResultContents(t, repo.Root, projectTreeFile, projectFileResultContents)
	checkProjectTransferMissing(t, repo.Root, "dest/sample.txt")
	checkProjectFileResultGitState(t, app, repo)
}
