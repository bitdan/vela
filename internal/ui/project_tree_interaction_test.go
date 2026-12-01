package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	native "github.com/egoist/mygo/ui"
	"vela/internal/adapters/gitcli"
	"vela/internal/application"
	"vela/internal/domain"
)

const (
	projectTreeFolder = "Project folder src"
	projectTreeFile   = "src/sample.txt"
)

func newProjectTreeTester(t *testing.T, layout application.Layout, withFile bool) (*Workspace, *native.Tester, domain.Repository) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "vela-project")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if withFile {
		if err := os.Mkdir(filepath.Join(dir, "src"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(projectTreeFile)), []byte("Project tree fixture\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	git := gitcli.New()
	if _, err := git.Initialize(ctx, dir, "main"); err != nil {
		t.Fatal(err)
	}
	repo, err := git.ReadRepository(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	app := New(application.NewWorkspace(), layout)
	app.Model.Switch(app.installRepository(repo))
	app.ReadRepositoryFile = func(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
		resolved, err := git.ReadFile(ctx, root, source, file)
		done(resolved, err)
	}
	tt := native.NewTester(app.View, 1440, 900)
	clickProjectTreeLabel(t, tt, "Project")
	return app, tt, repo
}

func clickProjectTreeLabel(t *testing.T, tt *native.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

func checkProjectTreeSelection(t *testing.T, app *Workspace, tt *native.Tester, selected string, fileVisible bool) {
	t.Helper()
	r := app.repo()
	if r.projectIndex < 0 || r.projectIndex >= r.project.Rows() || r.project.Item(r.projectIndex) != selected {
		t.Fatalf("Project selection index %d does not identify %q", r.projectIndex, selected)
	}
	if !tt.Focused("Project tree") {
		t.Fatal("Project tree lost keyboard focus")
	}
	if _, visible := tt.Find(projectTreeFile); visible != fileVisible {
		t.Fatalf("Project child visibility = %t, want %t", visible, fileVisible)
	}
}

func TestProjectTreeFolderActivation(t *testing.T) {
	layout := application.DefaultLayout()
	layout.HideGit = true
	app, tt, _ := newProjectTreeTester(t, layout, true)

	// A single click selects; the second click within the double-click interval toggles.
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	checkProjectTreeSelection(t, app, tt, "src", false)
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	checkProjectTreeSelection(t, app, tt, "src", true)
	tt.Advance(time.Second)
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	checkProjectTreeSelection(t, app, tt, "src", false)

	for _, step := range []struct {
		key      native.Key
		selected string
		visible  bool
	}{
		{native.KeyEnter, "src", true},
		{native.KeyEnter, "src", false},
		{native.KeyRight, "src", true},
		{native.KeyRight, projectTreeFile, true},
		{native.KeyLeft, "src", true},
		{native.KeyLeft, "src", false},
	} {
		tt.Key(0, step.key)
		checkProjectTreeSelection(t, app, tt, step.selected, step.visible)
	}
	if app.activeDocument() != nil {
		t.Fatal("folder activation or arrow navigation opened an editor tab")
	}
}

func TestProjectTreeFileActivation(t *testing.T) {
	layout := application.DefaultLayout()
	layout.HideGit = true
	app, tt, _ := newProjectTreeTester(t, layout, true)
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	tt.Key(0, native.KeyRight)
	clickProjectTreeLabel(t, tt, projectTreeFile)
	checkProjectTreeSelection(t, app, tt, projectTreeFile, true)
	checkEditor := func(preview bool) {
		t.Helper()
		doc := app.activeDocument()
		if doc == nil || doc.source != "project" || doc.path != projectTreeFile || doc.code == nil ||
			doc.code.Buffer.String() != "Project tree fixture\n" || doc.isProjectPreview() != preview {
			t.Fatalf("file activation did not open the expected Project editor (preview %t): %+v", preview, doc)
		}
	}
	checkEditor(true)
	tt.Key(0, native.KeyEnter)
	checkEditor(false)
	if !tt.Focused("Source editor") {
		t.Fatal("Enter did not focus the source editor")
	}
	clickProjectTreeLabel(t, tt, "Close sample.txt")
	tt.Advance(time.Second)
	clickProjectTreeLabel(t, tt, projectTreeFile)
	checkEditor(true)
	clickProjectTreeLabel(t, tt, projectTreeFile)
	checkEditor(false)
	if !tt.Focused("Source editor") {
		t.Fatalf("double click did not focus the source editor (Project tree focused: %t)", tt.Focused("Project tree"))
	}
	clickProjectTreeLabel(t, tt, "Close sample.txt")
	tt.Advance(time.Second)
	clickProjectTreeLabel(t, tt, projectTreeFile)
	checkEditor(true)
	tt.Key(0, native.KeyF4)
	checkEditor(false)
	if !tt.Focused("Source editor") {
		t.Fatal("F4 did not focus the source editor")
	}
}

func TestProjectTreeFolderContextMenu(t *testing.T) {
	layout := application.DefaultLayout()
	layout.HideGit = true
	app, tt, _ := newProjectTreeTester(t, layout, true)
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	if err := tt.RightClick(projectTreeFolder); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"New", "Copy Path/Reference…", "Paste"} {
		if !slices.Contains(tt.Menu(), label) {
			t.Fatalf("folder context menu missing %q: %v", label, tt.Menu())
		}
	}
	if err := tt.ChooseMenuItem("Paste"); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("Paste is available without Project file operation ports: %v", err)
	}
	tt.CloseMenu()
	tt.Key(0, native.KeyContextMenu)
	if err := tt.ChooseMenuItem("Copy Path/Reference…", "Path From Repository Root"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != "src" {
		t.Fatalf("keyboard context menu copied %q, want src", got)
	}
	checkProjectTreeSelection(t, app, tt, "src", false)
}

func TestProjectTreeEmptyDuringRepositoryLoadFailure(t *testing.T) {
	layout := application.DefaultLayout()
	layout.HideGit = true
	app, tt, repo := newProjectTreeTester(t, layout, false)
	checkEmpty := func() {
		t.Helper()
		if !tt.HasText("No project files") || tt.HasText("Project tree") {
			t.Fatal("empty Project view should show its placeholder")
		}
		if locate, ok := tt.Access("Select Opened File"); !ok || !locate.Disabled {
			t.Fatal("Select Opened File should be disabled in the empty Project view")
		}
	}
	checkEmpty()
	var finish func(domain.Repository, error)
	app.ReadRepository = func(_ context.Context, _ string, done func(domain.Repository, error)) {
		finish = done
	}
	app.loadRepository(t.TempDir(), false)
	tt.Frame()
	if finish == nil || !tt.HasText("Loading repository…") {
		t.Fatalf("loading repository status missing: %q", app.status)
	}
	checkEmpty()
	finish(domain.Repository{}, errors.New("repository unavailable"))
	tt.Frame()
	if app.Model.Active().Repository.Root != repo.Root || !tt.HasText("Could not load repository") {
		t.Fatalf("failed load replaced the repository or failed to show its error: %q", app.status)
	}
	checkEmpty()
}

func TestProjectTreeRootPath(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			layout := application.DefaultLayout()
			layout.Dark = theme == "dark"
			layout.HideGit = true
			layout.Commit = 55 // The test repository lives under a long temporary path.
			app, tt, repo := newProjectTreeTester(t, layout, true)
			rootLabel := "Project folder " + repo.Name
			dragDivider := func(dx float32) {
				t.Helper()
				splitter, ok := tt.AccessByRole(native.RoleSplitter, "")
				if !ok {
					t.Fatal("Project divider missing")
				}
				x, y := splitter.Bounds.X+splitter.Bounds.W/2, splitter.Bounds.Y+splitter.Bounds.H/2
				tt.Press(x, y)
				tt.Move(x+dx, y)
				tt.Release(x+dx, y)
			}
			dragDivider(-360)
			narrow := app.Layout.Commit
			if narrow >= layout.Commit {
				t.Fatal("Project panel did not narrow")
			}
			name, ok := tt.Find(rootLabel)
			if !ok {
				t.Fatal("Project root row missing after narrowing the panel")
			}
			tt.Move(name.X+name.W/2, name.Y+name.H/2)
			tt.Advance(time.Second)
			if !tt.HasText(repo.Root) {
				t.Fatalf("root tooltip does not show the absolute path %q", repo.Root)
			}
			dragDivider(360)
			width := app.Layout.Commit
			if width <= narrow {
				t.Fatal("Project panel did not widen again")
			}
			clickProjectTreeLabel(t, tt, projectTreeFolder)
			tt.Key(0, native.KeyEnter)
			checkProjectTreeSelection(t, app, tt, "src", true)
			clickProjectTreeLabel(t, tt, "Project")
			if _, visible := tt.Find(rootLabel); visible {
				t.Fatal("Project root stayed visible after hiding the panel")
			}
			clickProjectTreeLabel(t, tt, "Project")
			if _, visible := tt.Find(rootLabel); !visible || app.Layout.Commit != width {
				t.Fatal("Project root or panel width failed to restore")
			}
			clickProjectTreeLabel(t, tt, projectTreeFolder)
			checkProjectTreeSelection(t, app, tt, "src", true)
			if dir := os.Getenv("VELA_SCREENSHOTS"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				writeScreenshot(t, tt, filepath.Join(dir, "project-tree-"+theme+".png"))
			}
		})
	}
}
