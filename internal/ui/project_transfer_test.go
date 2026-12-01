package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	native "github.com/egoist/mygo/ui"
	"vela/internal/adapters/gitcli"
	"vela/internal/domain"
)

const (
	projectTransferDialog = "Project file action dialog"
	projectTransferField  = "Destination directory"
	projectTransferTree   = "Destination folders"
	projectTransferApply  = "Apply project file action"
)

func enableProjectTransferEditing(t *testing.T, app *Workspace) {
	t.Helper()
	app.SaveRepositoryFile = func(context.Context, domain.Repository, domain.File, string, func(domain.Repository, domain.File, error, error)) {
		t.Fatal("a transfer attempted to save an editor buffer")
	}
}

func selectProjectTransferFile(t *testing.T, tt *native.Tester) {
	t.Helper()
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	tt.Key(0, native.KeyRight)
	clickProjectTreeLabel(t, tt, projectTreeFile)
}

func checkProjectTransferDirectory(t *testing.T, tt *native.Tester, want string) {
	t.Helper()
	if field, ok := tt.Access(projectTransferField); !ok || field.Value != want {
		t.Fatalf("destination directory = %q (present %t), want %q", field.Value, ok, want)
	}
}

func typeProjectTransferDirectory(t *testing.T, tt *native.Tester, name string) {
	t.Helper()
	if !tt.Focused(projectTransferField) {
		t.Fatal("the destination field did not receive focus")
	}
	tt.Key(native.Cmd, native.KeyA)
	tt.Key(0, native.KeyBackspace)
	if name != "" {
		tt.Type(name)
	}
	checkProjectTransferDirectory(t, tt, name)
}

func checkProjectTransferApply(t *testing.T, tt *native.Tester, disabled bool) {
	t.Helper()
	if button, ok := tt.Access(projectTransferApply); !ok || button.Disabled != disabled {
		t.Fatalf("transfer action disabled = %t (present %t), want %t", button.Disabled, ok, disabled)
	}
}

func checkProjectTransferMissing(t *testing.T, root, name string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(name))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected %q to be absent from worktree, got %v", name, err)
	}
}

func checkProjectTransferClosed(t *testing.T, tt *native.Tester) {
	t.Helper()
	if _, ok := tt.Access(projectTransferDialog); ok {
		t.Fatal("the transfer dialog stayed open")
	}
}

func screenshotProjectTransfer(t *testing.T, tt *native.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("VELA_SCREENSHOTS"); dir != "" {
		if got := tt.Image().Bounds().Size(); got.X != 1440 || got.Y != 900 {
			t.Fatalf("screenshot size = %v, want 1440×900", got)
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		writeScreenshot(t, tt, filepath.Join(dir, name+".png"))
	}
}

func TestProjectTransferCopy(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			app, tt, repo := newProjectFileResultTester(t, theme == "dark")
			const directory = "dest/deep/项目资料 archive"
			if err := os.Mkdir(filepath.Join(repo.Root, filepath.FromSlash(directory)), 0755); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			refreshed, err := gitcli.New().RefreshRepository(ctx, repo)
			if err != nil {
				t.Fatal(err)
			}
			app.installBackgroundRepository(refreshed)
			tt.Frame()
			selectProjectTransferFile(t, tt)
			if err := tt.RightClick(projectTreeFile); err != nil {
				t.Fatal(err)
			}
			chooseProjectFileResultMenu(t, tt, "Refactor", "Copy…")
			checkProjectTransferDirectory(t, tt, "src")
			checkProjectTransferApply(t, tt, true)
			typeProjectTransferDirectory(t, tt, "")
			checkProjectTransferApply(t, tt, true)
			typedDirectory := directory
			if theme == "light" {
				typedDirectory = filepath.FromSlash(directory)
			}
			typeProjectTransferDirectory(t, tt, typedDirectory)
			checkProjectTransferApply(t, tt, false)
			screenshotProjectTransfer(t, tt, "project-copy-"+theme)
			if theme == "light" {
				tt.Key(0, native.KeyEnter)
			} else {
				clickProjectTreeLabel(t, tt, projectTransferApply)
			}
			checkProjectTransferClosed(t, tt)

			const target = directory + "/sample.txt"
			checkProjectFileResultContents(t, repo.Root, target, projectFileResultContents)
			checkProjectFileResultContents(t, repo.Root, projectTreeFile, projectFileResultContents)
			checkProjectFileResultSelection(t, app, tt, target, target)
			if doc := app.activeDocument(); doc == nil || doc.path != projectTreeFile {
				t.Fatalf("copy changed the source editor: %+v", doc)
			}
			checkProjectFileResultGitState(t, app, repo)
		})
	}
}

func TestProjectTransferMove(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			app, tt, repo := newProjectFileResultTester(t, theme == "dark")
			enableProjectTransferEditing(t, app)
			selectProjectTransferFile(t, tt)
			clickProjectTreeLabel(t, tt, projectTreeFile)
			doc := app.activeDocument()
			if doc == nil || doc.isProjectPreview() || doc.code == nil || !tt.Focused("Source editor") {
				t.Fatalf("double-click should open an ordinary editor tab with focus: %+v", doc)
			}
			buffer := doc.code.Buffer

			tt.Key(0, native.KeyF6)
			checkProjectTransferClosed(t, tt)
			clickProjectTreeLabel(t, tt, projectTreeFolder)
			if !tt.Focused("Project tree") {
				t.Fatal("the Project tree did not receive focus")
			}
			tt.Key(0, native.KeyF6)
			if !tt.Focused(projectTransferField) {
				t.Fatal("F6 should focus the destination field")
			}
			checkProjectTransferDirectory(t, tt, ".")
			checkProjectTransferApply(t, tt, true)
			typeProjectTransferDirectory(t, tt, "../outside")
			checkProjectTransferApply(t, tt, true)
			checkProjectTransferMissing(t, repo.Root, "../outside/src")
			clickProjectTreeLabel(t, tt, "Destination folder src")
			checkProjectTransferDirectory(t, tt, "src")
			checkProjectTransferApply(t, tt, true)
			checkProjectTransferMissing(t, repo.Root, "src/src")
			const destinationParent = "Destination folder dest"
			const destinationChild = "Destination folder dest/deep"
			clickProjectTreeLabel(t, tt, destinationParent)
			checkProjectTransferDirectory(t, tt, "dest")
			if !tt.Focused(projectTransferTree) {
				t.Fatal("choosing a destination folder did not focus the directory tree")
			}
			if _, ok := tt.Find(destinationChild); ok {
				t.Fatal("a single click should select the folder without expanding it")
			}
			clickProjectTreeLabel(t, tt, destinationParent)
			if _, ok := tt.Find(destinationChild); !ok {
				t.Fatal("a double-click should expand the destination folder")
			}
			tt.Key(0, native.KeyDown)
			checkProjectTransferDirectory(t, tt, "dest/deep")
			const target = "dest/deep/src/sample.txt"
			checkProjectTransferMissing(t, repo.Root, target)
			screenshotProjectTransfer(t, tt, "project-move-"+theme)
			clickProjectTreeLabel(t, tt, projectTransferApply)
			checkProjectTransferClosed(t, tt)

			checkProjectFileResultContents(t, repo.Root, target, projectFileResultContents)
			checkProjectTransferMissing(t, repo.Root, "src")
			checkProjectFileResultSelection(t, app, tt, "dest/deep/src", projectTreeFolder)
			doc = app.activeDocument()
			if doc == nil || doc.path != target || doc.code == nil || doc.code.Buffer != buffer || doc.code.ReadOnly {
				t.Fatalf("the moved folder's open tab did not keep its editable buffer and follow the new path: %+v", doc)
			}
			checkProjectFileResultGitState(t, app, repo)
		})
	}
}

func TestProjectTransferRejectsUnsafeOperations(t *testing.T) {
	app, tt, repo := newProjectFileResultTester(t, true)
	selectProjectTransferFile(t, tt)
	tt.Key(0, native.KeyF5)
	typeProjectTransferDirectory(t, tt, "dest/deep")
	const collision = "dest/deep/sample.txt"
	const existing = "External destination created after opening the dialog\n"
	if err := os.WriteFile(filepath.Join(repo.Root, filepath.FromSlash(collision)), []byte(existing), 0600); err != nil {
		t.Fatal(err)
	}
	clickProjectTreeLabel(t, tt, projectTransferApply)
	if !strings.Contains(app.status, "destination already exists") {
		t.Fatalf("an existing destination was not reported: %q", app.status)
	}
	checkProjectFileResultContents(t, repo.Root, collision, existing)
	checkProjectFileResultContents(t, repo.Root, projectTreeFile, projectFileResultContents)
	checkProjectFileResultSelection(t, app, tt, projectTreeFile, projectTreeFile)
	checkProjectFileResultGitState(t, app, repo)

	tt.Advance(time.Second)
	clickProjectTreeLabel(t, tt, projectTreeFile)
	tt.Key(0, native.KeyF6)
	typeProjectTransferDirectory(t, tt, "dest")
	const changed = "Externally edited source after inspection\n"
	if err := os.WriteFile(filepath.Join(repo.Root, filepath.FromSlash(projectTreeFile)), []byte(changed), 0600); err != nil {
		t.Fatal(err)
	}
	clickProjectTreeLabel(t, tt, projectTransferApply)
	if !strings.Contains(app.status, "source changed on disk") {
		t.Fatalf("a stale source was not reported: %q", app.status)
	}
	checkProjectTransferMissing(t, repo.Root, "dest/sample.txt")
	checkProjectFileResultContents(t, repo.Root, collision, existing)
	checkProjectFileResultContents(t, repo.Root, projectTreeFile, changed)
	checkProjectFileResultSelection(t, app, tt, projectTreeFile, projectTreeFile)
	checkProjectFileResultGitState(t, app, repo)

	tt.Advance(time.Second)
	clickProjectTreeLabel(t, tt, projectTreeFile)
	tt.Key(0, native.KeyF5)
	const missing = "dest/missing transfer directory"
	typeProjectTransferDirectory(t, tt, missing)
	clickProjectTreeLabel(t, tt, projectTransferApply)
	if !strings.Contains(app.status, "Project file action failed") || !strings.Contains(app.status, "missing transfer directory") {
		t.Fatalf("a missing destination directory was not reported: %q", app.status)
	}
	checkProjectTransferMissing(t, repo.Root, missing)
	checkProjectFileResultContents(t, repo.Root, projectTreeFile, changed)
	checkProjectFileResultGitState(t, app, repo)
}

func TestProjectTransferCancel(t *testing.T) {
	app, tt, repo := newProjectFileResultTester(t, true)
	selectProjectTransferFile(t, tt)
	if !tt.Focused("Project tree") {
		t.Fatal("the Project tree did not have focus before opening the dialog")
	}
	inspect := app.InspectProjectPath
	var inspectContext context.Context
	var finishInspection func()
	app.InspectProjectPath = func(ctx context.Context, repo domain.Repository, name string, done func(domain.ProjectPathSnapshot, error)) {
		inspectContext = ctx
		inspect(ctx, repo, name, func(snapshot domain.ProjectPathSnapshot, err error) {
			if err != nil {
				t.Fatal(err)
			}
			finishInspection = func() { done(snapshot, nil) }
		})
	}
	tt.Key(0, native.KeyF5)
	if finishInspection == nil || !tt.HasText("Inspecting project item…") {
		t.Fatal("copy should show a pending source inspection")
	}
	checkProjectTransferApply(t, tt, true)
	tt.Key(0, native.KeyEscape)
	checkProjectTransferClosed(t, tt)
	if !errors.Is(inspectContext.Err(), context.Canceled) {
		t.Fatalf("dismissal did not cancel source inspection: %v", inspectContext.Err())
	}
	finishInspection()
	tt.Frame()
	checkProjectTransferClosed(t, tt)
	if !tt.Focused("Project tree") {
		t.Fatal("dismissal did not restore Project tree focus")
	}
	checkProjectFileResultSelection(t, app, tt, projectTreeFile, projectTreeFile)
	checkProjectFileResultContents(t, repo.Root, projectTreeFile, projectFileResultContents)
	app.InspectProjectPath = inspect

	tt.Key(0, native.KeyF6)
	typeProjectTransferDirectory(t, tt, "dest/deep")
	clickProjectTreeLabel(t, tt, "Cancel")
	checkProjectTransferClosed(t, tt)
	checkProjectTransferMissing(t, repo.Root, "dest/deep/sample.txt")
	checkProjectFileResultContents(t, repo.Root, projectTreeFile, projectFileResultContents)

	manage := app.ManageProjectFiles
	var finishWrite func()
	app.ManageProjectFiles = func(ctx context.Context, repo domain.Repository, op domain.ProjectFileOperation, done func(domain.Repository, string, error, error)) {
		finishWrite = func() { manage(ctx, repo, op, done) }
	}
	tt.Key(0, native.KeyF6)
	typeProjectTransferDirectory(t, tt, "dest/deep")
	clickProjectTreeLabel(t, tt, projectTransferApply)
	if finishWrite == nil {
		t.Fatal("the move write did not start")
	}
	clickProjectTreeLabel(t, tt, "Cancel Git Task")
	finishWrite()
	tt.Frame()
	if !strings.Contains(app.status, "context canceled") {
		t.Fatalf("write cancellation was not reported: %q", app.status)
	}
	checkProjectTransferMissing(t, repo.Root, "dest/deep/sample.txt")
	checkProjectFileResultContents(t, repo.Root, projectTreeFile, projectFileResultContents)
	checkProjectFileResultSelection(t, app, tt, projectTreeFile, projectTreeFile)
	checkProjectFileResultGitState(t, app, repo)
}

func TestProjectTransferDisabled(t *testing.T) {
	app, tt, repo := newProjectFileResultTester(t, true)
	enableProjectTransferEditing(t, app)
	checkDisabledMenu := func(row string) {
		t.Helper()
		if err := tt.RightClick(row); err != nil {
			t.Fatal(err)
		}
		for _, label := range []string{"Copy…", "Move…"} {
			if err := tt.ChooseMenuItem("Refactor", label); err == nil || !strings.Contains(err.Error(), "disabled") {
				t.Fatalf("%s should be disabled for %s: %v", label, row, err)
			}
		}
		tt.CloseMenu()
	}
	checkDisabledMenu("Project folder " + repo.Name)

	selectProjectTransferFile(t, tt)
	clickProjectTreeLabel(t, tt, "Refactor Project Item")
	chooseProjectFileResultMenu(t, tt, "Copy…")
	typeProjectTransferDirectory(t, tt, "dest/deep")
	clickProjectTreeLabel(t, tt, "Cancel")
	tt.Advance(time.Second)
	clickProjectTreeLabel(t, tt, projectTreeFile)
	tt.Key(0, native.KeyF4)
	if !tt.Focused("Source editor") {
		t.Fatal("F4 did not focus the source editor")
	}
	tt.Type("unsaved change")
	if doc := app.activeDocument(); doc == nil || !doc.modified() {
		t.Fatal("the source editor should be dirty")
	}
	checkDisabledMenu(projectTreeFile)
	checkDisabledMenu(projectTreeFolder)
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	tt.Key(0, native.KeyF6)
	checkProjectTransferClosed(t, tt)
	checkProjectFileResultContents(t, repo.Root, projectTreeFile, projectFileResultContents)
}
