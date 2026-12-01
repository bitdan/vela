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
	"vela/internal/application"
	"vela/internal/domain"
)

const projectFileResultContents = "Project file operation fixture\n"

func newProjectFileResultTester(t *testing.T, dark bool) (*Workspace, *native.Tester, domain.Repository) {
	t.Helper()
	// Keep dest visible as a separate directory for the file and drag tests.
	return newProjectFileResultTesterWithFiles(t, dark, projectTreeFile, "dest/overview.txt", "dest/deep/existing.txt")
}

func newProjectFileResultTesterWithFiles(t *testing.T, dark bool, files ...string) (*Workspace, *native.Tester, domain.Repository) {
	t.Helper()
	fixture := t.TempDir()
	root := filepath.Join(fixture, "vela-project")
	for _, name := range files {
		absolute := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(absolute), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, []byte(projectFileResultContents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	recycle := filepath.Join(fixture, "recycled")
	if err := os.Mkdir(recycle, 0755); err != nil {
		t.Fatal(err)
	}
	git := gitcli.New()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if _, err := git.Initialize(ctx, root, "main"); err != nil {
		t.Fatal(err)
	}
	repo, err := git.ReadRepository(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	projectFiles := gitcli.ProjectFiles{Git: git, Trash: func(name string) error {
		return os.Rename(name, filepath.Join(recycle, filepath.Base(name)))
	}}
	layout := application.DefaultLayout()
	layout.Dark, layout.HideGit = dark, true
	app := New(application.NewWorkspace(), layout)
	app.Model.Switch(app.installRepository(repo))
	app.ReadRepositoryFile = func(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
		resolved, err := git.ReadFile(ctx, root, source, file)
		done(resolved, err)
	}
	app.InspectProjectPath = func(ctx context.Context, repo domain.Repository, name string, done func(domain.ProjectPathSnapshot, error)) {
		snapshot, err := projectFiles.InspectProjectPath(ctx, repo, name)
		done(snapshot, err)
	}
	app.ManageProjectFiles = func(ctx context.Context, repo domain.Repository, op domain.ProjectFileOperation, done func(domain.Repository, string, error, error)) {
		err := projectFiles.ExecuteProjectFileOperation(ctx, repo, op)
		destination := ""
		if err == nil {
			destination = op.Destination
		}
		refreshCtx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		updated, destination, refreshErr := git.ReadProjectFileResult(refreshCtx, repo, destination)
		done(updated, destination, err, refreshErr)
	}
	tt := native.NewTester(app.View, 1440, 900)
	clickProjectTreeLabel(t, tt, "Project")
	return app, tt, repo
}

func chooseProjectFileResultMenu(t *testing.T, tt *native.Tester, path ...string) {
	t.Helper()
	if err := tt.ChooseMenuItem(path...); err != nil {
		t.Fatal(err)
	}
}

func typeProjectFileResultPath(t *testing.T, tt *native.Tester, path string) {
	t.Helper()
	const field = "Project destination path"
	if !tt.Focused(field) {
		t.Fatal("the destination field did not receive focus")
	}
	tt.Key(native.Cmd, native.KeyA)
	tt.Type(path)
}

func checkProjectFileResultSelection(t *testing.T, app *Workspace, tt *native.Tester, path, label string) {
	t.Helper()
	r := app.repo()
	var selected string
	if r.projectIndex >= 0 && r.projectIndex < r.project.Rows() {
		selected = r.project.Item(r.projectIndex)
	}
	if selected != path {
		t.Fatalf("Project selection = %q, want %q (status %q)", selected, path, app.status)
	}
	if _, visible := tt.Find(label); !visible {
		t.Fatalf("selected Project item %q is not visible", label)
	}
}

func checkProjectFileResultContents(t *testing.T, root, path, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil || string(got) != want {
		t.Fatalf("disk contents at %q = %q, %v, want %q", path, got, err, want)
	}
}

func checkProjectFileResultGitState(t *testing.T, app *Workspace, baseline domain.Repository) {
	t.Helper()
	got := app.Model.Active().Repository
	if got.Root != baseline.Root || got.Head != baseline.Head || got.CurrentBranch != baseline.CurrentBranch || got.IndexVersion != baseline.IndexVersion || len(got.Staged) != 0 {
		t.Fatalf("unexpected Git state after file operation: root %q, HEAD %q, branch %q, index %q, staged %v", got.Root, got.Head, got.CurrentBranch, got.IndexVersion, got.Staged)
	}
}

func TestProjectFileResultNewFile(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			app, tt, repo := newProjectFileResultTester(t, theme == "dark")
			clickProjectTreeLabel(t, tt, projectTreeFolder)
			clickProjectTreeLabel(t, tt, "New Project Item")
			chooseProjectFileResultMenu(t, tt, "File…")
			const target = "dest/deep/新文件 notes.txt"
			typeProjectFileResultPath(t, tt, target)
			if _, visible := tt.Find("Project folder deep"); visible {
				t.Fatal("the destination branch should start collapsed")
			}
			clickProjectTreeLabel(t, tt, "Apply project file action")
			checkProjectFileResultContents(t, repo.Root, target, "")
			checkProjectFileResultSelection(t, app, tt, target, target)
			doc := app.activeDocument()
			if doc == nil || doc.source != "project" || doc.path != target || doc.isProjectPreview() || doc.code == nil || doc.code.Buffer.String() != "" {
				t.Fatalf("new file did not open as an empty ordinary editor tab: %+v", doc)
			}
			if !tt.Focused("Source editor") {
				t.Fatal("new file did not focus the source editor")
			}
			checkProjectFileResultGitState(t, app, repo)
			if dir := os.Getenv("VELA_SCREENSHOTS"); dir != "" {
				if got := tt.Image().Bounds().Size(); got.X != 1440 || got.Y != 900 {
					t.Fatalf("screenshot size = %v, want 1440×900", got)
				}
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				writeScreenshot(t, tt, filepath.Join(dir, "project-new-file-"+theme+".png"))
			}
		})
	}
}

func TestProjectFileResultNewDirectory(t *testing.T) {
	app, tt, repo := newProjectFileResultTester(t, true)
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	if err := tt.RightClick(projectTreeFolder); err != nil {
		t.Fatal(err)
	}
	chooseProjectFileResultMenu(t, tt, "New", "Directory…")
	const target = "dest/deep/新目录"
	typeProjectFileResultPath(t, tt, target)
	clickProjectTreeLabel(t, tt, "Apply project file action")
	stat, err := os.Stat(filepath.Join(repo.Root, filepath.FromSlash(target)))
	if err != nil || !stat.IsDir() {
		t.Fatalf("new directory %q missing on disk: %v", target, err)
	}
	checkProjectFileResultSelection(t, app, tt, target, "Project folder 新目录")
	if doc := app.activeDocument(); doc != nil {
		t.Fatalf("directory creation opened an editor tab: %+v", doc)
	}
	const externalFile = "dest/deep/external change.txt"
	if err := os.WriteFile(filepath.Join(repo.Root, filepath.FromSlash(externalFile)), nil, 0600); err != nil {
		t.Fatal(err)
	}
	git := gitcli.New()
	app.RefreshRepository = func(ctx context.Context, previous domain.Repository, done func(domain.Repository, error)) {
		updated, err := git.RefreshRepository(ctx, previous)
		done(updated, err)
	}
	app.BackgroundPulse(repo.Root, true, time.Now())
	tt.Frame()
	if _, visible := tt.Find(externalFile); !visible {
		t.Fatalf("background refresh did not show the external file: %q", app.background.message)
	}
	checkProjectFileResultSelection(t, app, tt, target, "Project folder 新目录")
	checkProjectFileResultGitState(t, app, repo)
}

func TestProjectFileResultPaste(t *testing.T) {
	app, tt, repo := newProjectFileResultTester(t, true)
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	clickProjectTreeLabel(t, tt, projectTreeFolder) // Double-click expands src.
	clickProjectTreeLabel(t, tt, projectTreeFile)
	if !tt.Focused("Project tree") {
		t.Fatal("clicking the copy source did not focus the tree")
	}
	tt.Key(native.Ctrl, native.KeyC)
	clickProjectTreeLabel(t, tt, "Project folder dest")
	tt.Key(native.Ctrl, native.KeyV)
	const target = "dest/deep/pasted file.txt"
	typeProjectFileResultPath(t, tt, target)
	clickProjectTreeLabel(t, tt, "Apply project file action")
	checkProjectFileResultSelection(t, app, tt, target, target)
	checkProjectFileResultContents(t, repo.Root, target, projectFileResultContents)
	checkProjectFileResultContents(t, repo.Root, projectTreeFile, projectFileResultContents)
	if doc := app.activeDocument(); doc == nil || doc.path != projectTreeFile {
		t.Fatalf("paste changed the active editor: %+v", doc)
	}
	checkProjectFileResultGitState(t, app, repo)
}

func TestProjectFileResultRename(t *testing.T) {
	app, tt, repo := newProjectFileResultTester(t, true)
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	tt.Key(0, native.KeyRight)
	clickProjectTreeLabel(t, tt, projectTreeFile)
	tt.Key(native.Shift, native.KeyF6)
	const target = "dest/deep/renamed file.txt"
	typeProjectFileResultPath(t, tt, target)
	clickProjectTreeLabel(t, tt, "Apply project file action")
	checkProjectFileResultSelection(t, app, tt, target, target)
	checkProjectFileResultContents(t, repo.Root, target, projectFileResultContents)
	if _, err := os.Stat(filepath.Join(repo.Root, filepath.FromSlash(projectTreeFile))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("rename left the source in the worktree: %v", err)
	}
	if doc := app.activeDocument(); doc == nil || doc.path != target || doc.code == nil || doc.code.Buffer.String() != projectFileResultContents {
		t.Fatalf("renamed file's existing Project tab did not follow it: %+v", doc)
	}
	checkProjectFileResultGitState(t, app, repo)
}

func TestProjectFileResultPreservesSelectionOnFailureOrCancel(t *testing.T) {
	app, tt, repo := newProjectFileResultTester(t, true)
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	tt.Key(0, native.KeyContextMenu)
	if err := tt.ChooseMenuItem("Paste"); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("Paste should be disabled without a copied item: %v", err)
	}
	chooseProjectFileResultMenu(t, tt, "New", "File…")
	tt.Key(native.Cmd, native.KeyA)
	tt.Key(0, native.KeyBackspace)
	if apply, ok := tt.Access("Apply project file action"); !ok || !apply.Disabled {
		t.Fatal("a blank destination should disable Apply")
	}
	const cancelled = "dest/deep/cancelled.txt"
	tt.Type(cancelled)
	clickProjectTreeLabel(t, tt, "Cancel")
	checkProjectFileResultSelection(t, app, tt, "src", projectTreeFolder)
	if _, err := os.Stat(filepath.Join(repo.Root, filepath.FromSlash(cancelled))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a cancelled dialog changed the filesystem: %v", err)
	}

	if err := tt.RightClick(projectTreeFolder); err != nil {
		t.Fatal(err)
	}
	chooseProjectFileResultMenu(t, tt, "New", "File…")
	const existing = "dest/deep/existing.txt"
	typeProjectFileResultPath(t, tt, existing)
	clickProjectTreeLabel(t, tt, "Apply project file action")
	if !strings.Contains(app.status, "destination already exists") {
		t.Fatalf("existing destination failure was not reported: %q", app.status)
	}
	checkProjectFileResultSelection(t, app, tt, "src", projectTreeFolder)
	checkProjectFileResultContents(t, repo.Root, existing, projectFileResultContents)
	if _, visible := tt.Find("Project folder deep"); visible {
		t.Fatal("failed or cancelled file creation revealed the destination")
	}
	if doc := app.activeDocument(); doc != nil {
		t.Fatalf("failed or cancelled file creation opened an editor tab: %+v", doc)
	}
	checkProjectFileResultGitState(t, app, repo)
}

func TestProjectFileResultPreservesLaterSelection(t *testing.T) {
	app, tt, repo := newProjectFileResultTester(t, true)
	manage := app.ManageProjectFiles
	var finish func()
	app.ManageProjectFiles = func(ctx context.Context, repo domain.Repository, op domain.ProjectFileOperation, done func(domain.Repository, string, error, error)) {
		finish = func() { manage(ctx, repo, op, done) }
	}
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	clickProjectTreeLabel(t, tt, "New Project Item")
	chooseProjectFileResultMenu(t, tt, "File…")
	const target = "dest/deep/late result.txt"
	typeProjectFileResultPath(t, tt, target)
	clickProjectTreeLabel(t, tt, "Apply project file action")
	if finish == nil {
		t.Fatal("the write was not started")
	}
	clickProjectTreeLabel(t, tt, "Project folder dest")
	checkProjectFileResultSelection(t, app, tt, "dest", "Project folder dest")
	finish()
	tt.Frame()
	checkProjectFileResultContents(t, repo.Root, target, "")
	checkProjectFileResultSelection(t, app, tt, "dest", "Project folder dest")
	if !tt.Focused("Project tree") {
		t.Fatal("the late write completion moved keyboard focus")
	}
	if doc := app.activeDocument(); doc != nil {
		t.Fatalf("the late write completion opened an editor tab: %+v", doc)
	}
}

func TestProjectFileResultPreservesLaterSelectionDuringEditorRead(t *testing.T) {
	app, tt, repo := newProjectFileResultTester(t, true)
	read := app.ReadRepositoryFile
	var finish func()
	app.ReadRepositoryFile = func(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
		// Read successfully so the test checks stale-result handling as well as cancellation.
		read(ctx, root, source, file, func(resolved domain.File, err error) {
			if err != nil {
				t.Fatal(err)
			}
			finish = func() { done(resolved, nil) }
		})
	}
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	clickProjectTreeLabel(t, tt, "New Project Item")
	chooseProjectFileResultMenu(t, tt, "File…")
	const target = "dest/deep/late editor.txt"
	typeProjectFileResultPath(t, tt, target)
	clickProjectTreeLabel(t, tt, "Apply project file action")
	if finish == nil {
		t.Fatal("the editor read was not started")
	}
	checkProjectFileResultContents(t, repo.Root, target, "")
	checkProjectFileResultSelection(t, app, tt, target, target)
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	finish()
	tt.Frame()
	checkProjectFileResultSelection(t, app, tt, "src", projectTreeFolder)
	if !tt.Focused("Project tree") {
		t.Fatal("the late editor read moved keyboard focus")
	}
	if doc := app.activeDocument(); doc != nil {
		t.Fatalf("the late editor read opened a tab: %+v", doc)
	}
}

func TestProjectFileResultPreservesSelectionOnWriteCancellation(t *testing.T) {
	app, tt, repo := newProjectFileResultTester(t, true)
	manage := app.ManageProjectFiles
	var finish func()
	app.ManageProjectFiles = func(ctx context.Context, repo domain.Repository, op domain.ProjectFileOperation, done func(domain.Repository, string, error, error)) {
		finish = func() { manage(ctx, repo, op, done) }
	}
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	clickProjectTreeLabel(t, tt, "New Project Item")
	chooseProjectFileResultMenu(t, tt, "File…")
	const target = "dest/deep/cancelled write.txt"
	typeProjectFileResultPath(t, tt, target)
	clickProjectTreeLabel(t, tt, "Apply project file action")
	if finish == nil {
		t.Fatal("the write was not started")
	}
	clickProjectTreeLabel(t, tt, "Cancel Git Task")
	finish()
	tt.Frame()
	if !strings.Contains(app.status, "context canceled") {
		t.Fatalf("write cancellation was not reported: %q", app.status)
	}
	checkProjectFileResultSelection(t, app, tt, "src", projectTreeFolder)
	if _, err := os.Stat(filepath.Join(repo.Root, filepath.FromSlash(target))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelling the pending write changed the filesystem: %v", err)
	}
	checkProjectFileResultGitState(t, app, repo)
}
