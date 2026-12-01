package ui

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	native "github.com/egoist/mygo/ui"
	"vela/internal/adapters"
	"vela/internal/adapters/gitcli"
	"vela/internal/application"
	"vela/internal/domain"
)

const (
	previewReference = "src/reference.go"
	previewNotes     = "src/notes.go"
	previewSample    = "src/sample.go"
	keepPreviewLabel = "Keep Tab Open"
)

func newProjectPreviewTester(t *testing.T, dark bool) (*Workspace, *native.Tester) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "preview-project")
	if err := os.MkdirAll(filepath.Join(root, "src"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{previewNotes, previewReference, previewSample} {
		text := "package preview\n\n// " + path.Base(name) + "\n"
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(name)), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	git := gitcli.New()
	if _, err := git.Initialize(ctx, root, "main"); err != nil {
		t.Fatal(err)
	}
	repo, err := git.ReadRepository(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	layout := application.DefaultLayout()
	layout.Dark, layout.HideGit = dark, true
	app := New(application.NewWorkspace(), layout)
	app.Model.Switch(app.installRepository(repo))
	app.ReadRepository = func(ctx context.Context, root string, done func(domain.Repository, error)) {
		repo, err := git.ReadRepository(ctx, root)
		done(repo, err)
	}
	app.ReadRepositoryFile = func(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
		resolved, err := git.ReadFile(ctx, root, source, file)
		done(resolved, err)
	}
	app.SaveRepositoryFile = func(context.Context, domain.Repository, domain.File, string, func(domain.Repository, domain.File, error, error)) {
		t.Fatal("preview test attempted a disk write")
	}
	tt := native.NewTester(app.View, 1440, 900)
	clickProjectTreeLabel(t, tt, "Project")
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	tt.Key(0, native.KeyRight)
	return app, tt
}

func checkActiveProjectPreview(t *testing.T, app *Workspace, name string, preview bool) *tab {
	t.Helper()
	entry := app.activeDocument()
	if entry == nil || entry.source != "project" || entry.path != name || entry.code == nil || entry.isProjectPreview() != preview {
		t.Fatalf("active Project file should be %q (preview %t), got %+v", name, preview, entry)
	}
	return entry
}

func projectPreviewTabMenu(t *testing.T, tt *native.Tester, name string) {
	t.Helper()
	target, ok := tt.AccessByRole(native.RoleButton, path.Base(name))
	if !ok {
		t.Fatalf("editor tab button missing for %q", name)
	}
	tt.RightClickAt(target.Bounds.X+target.Bounds.W/2, target.Bounds.Y+target.Bounds.H/2)
	if !slices.Contains(tt.Menu(), keepPreviewLabel) {
		t.Fatalf("editor tab menu missing %q: %v", keepPreviewLabel, tt.Menu())
	}
}

func TestProjectPreviewTabInteractions(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			app, tt := newProjectPreviewTester(t, theme == "dark")
			tt.Key(0, native.KeyDown)
			if app.activeDocument() != nil || !tt.Focused("Project tree") {
				t.Fatal("keyboard selection opened a file or lost Project focus")
			}
			if err := tt.RightClick(previewSample); err != nil {
				t.Fatal(err)
			}
			if app.activeDocument() != nil || !slices.Contains(tt.Menu(), "Open in Editor") {
				t.Fatalf("Project file context menu opened a tab or lost Open in Editor: %v", tt.Menu())
			}
			tt.CloseMenu()

			clickProjectTreeLabel(t, tt, previewReference)
			reference := checkActiveProjectPreview(t, app, previewReference, true).code
			if !tt.Focused("Project tree") {
				t.Fatal("single click did not retain Project focus")
			}
			clickProjectTreeLabel(t, tt, previewReference)
			if entry := checkActiveProjectPreview(t, app, previewReference, false); entry.code != reference || entry.pinned {
				t.Fatal("double click did not keep the same editor as a regular tab")
			}

			clickProjectTreeLabel(t, tt, previewNotes)
			checkActiveProjectPreview(t, app, previewNotes, true)
			tree, treeOK := tt.Find("Project tree")
			name, nameOK := tt.Find(previewSample)
			if !treeOK || !nameOK {
				t.Fatal("Project tree or sample row missing")
			}
			tt.ClickAt(tree.X+tree.W-24, name.Y+name.H/2)
			checkActiveProjectPreview(t, app, previewSample, true)
			if _, ok := tt.Find("Close notes.go"); ok || len(app.repo().tabs) != 2 {
				t.Fatal("a second single click did not replace the previous preview")
			}
			tt.Key(0, native.KeyUp)
			checkActiveProjectPreview(t, app, previewSample, true)
			read := app.ReadRepositoryFile
			app.ReadRepositoryFile = func(context.Context, string, string, domain.File, func(domain.File, error)) {
				t.Fatal("clicking an already open regular tab reread its file")
			}
			clickProjectTreeLabel(t, tt, previewReference)
			if entry := checkActiveProjectPreview(t, app, previewReference, false); entry.code != reference || len(app.repo().tabs) != 2 {
				t.Fatal("clicking an open regular tab replaced its editor or removed the other preview")
			}
			app.ReadRepositoryFile = read

			projectPreviewTabMenu(t, tt, previewReference)
			if err := tt.ChooseMenuItem(keepPreviewLabel); err == nil || !strings.Contains(err.Error(), "disabled") {
				t.Fatalf("Keep Tab Open should be disabled on a regular tab: %v", err)
			}
			tt.CloseMenu()
			projectPreviewTabMenu(t, tt, previewSample)
			if err := tt.ChooseMenuItem(keepPreviewLabel); err != nil {
				t.Fatal(err)
			}

			clickProjectTreeLabel(t, tt, previewNotes)
			notes := checkActiveProjectPreview(t, app, previewNotes, true).code
			if _, ok := tt.Find("Close sample.go"); !ok {
				t.Fatal("opening another preview replaced the tab kept open through its context menu")
			}
			if dir := os.Getenv("VELA_SCREENSHOTS"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				writeScreenshot(t, tt, filepath.Join(dir, "project-preview-"+theme+".png"))
			}
			clickProjectTreeLabel(t, tt, "Source editor")
			if !tt.Focused("Source editor") {
				t.Fatal("could not focus the preview editor")
			}
			tt.Type("// unsaved text\n")
			if entry := checkActiveProjectPreview(t, app, previewNotes, false); entry.code != notes || !entry.modified() {
				t.Fatal("editing a preview did not preserve the editor and promote its tab")
			}
			clickProjectTreeLabel(t, tt, "Close sample.go")
			clickProjectTreeLabel(t, tt, previewSample)
			checkActiveProjectPreview(t, app, previewSample, true)
			clickProjectTreeLabel(t, tt, previewNotes)
			if entry := checkActiveProjectPreview(t, app, previewNotes, false); entry.code != notes || !strings.Contains(entry.code.Buffer.String(), "// unsaved text") {
				t.Fatal("Project navigation discarded unsaved preview edits")
			}
		})
	}
}

func TestProjectPreviewTabSessionRestore(t *testing.T) {
	app, tt := newProjectPreviewTester(t, false)
	clickProjectTreeLabel(t, tt, previewReference)
	clickProjectTreeLabel(t, tt, "Source editor")
	tt.Type("// restored draft\n")
	checkActiveProjectPreview(t, app, previewReference, false)
	clickProjectTreeLabel(t, tt, previewNotes)
	checkActiveProjectPreview(t, app, previewNotes, true)

	file := filepath.Join(t.TempDir(), "workspace.json")
	if err := adapters.SaveSession(file, app.SessionSnapshot()); err != nil {
		t.Fatal(err)
	}
	snapshot, err := adapters.LoadSession(file)
	if err != nil {
		t.Fatal(err)
	}
	restored := New(application.NewWorkspace(), app.Layout)
	restored.ReadRepository = app.ReadRepository
	restored.ReadRepositoryFile = app.ReadRepositoryFile
	restored.SaveRepositoryFile = app.SaveRepositoryFile
	restored.RestoreSession(snapshot)
	restored.StartSessionRestore()
	tt = native.NewTester(restored.View, 1440, 900)
	checkActiveProjectPreview(t, restored, previewNotes, true)
	if _, ok := tt.Find("Project tree"); !ok {
		clickProjectTreeLabel(t, tt, "Project")
	}
	clickProjectTreeLabel(t, tt, projectTreeFolder)
	tt.Key(0, native.KeyRight)
	if _, ok := tt.Find(previewSample); !ok {
		t.Fatal("restored Project tree did not reveal the fixture files")
	}
	clickProjectTreeLabel(t, tt, previewSample)
	checkActiveProjectPreview(t, restored, previewSample, true)
	if _, ok := tt.Find("Close notes.go"); ok || len(restored.repo().tabs) != 2 {
		t.Fatal("restored clean preview was not replaceable")
	}
	clickProjectTreeLabel(t, tt, previewReference)
	if entry := checkActiveProjectPreview(t, restored, previewReference, false); !entry.modified() || !strings.Contains(entry.code.Buffer.String(), "// restored draft") {
		t.Fatal("the restored dirty preview was not kept as a regular draft tab")
	}
}

func TestProjectPreviewTabAsyncReads(t *testing.T) {
	app, tt := newProjectPreviewTester(t, false)
	type pendingRead struct {
		ctx  context.Context
		done func(domain.File, error)
	}
	reads := make(map[string]pendingRead)
	app.ReadRepositoryFile = func(ctx context.Context, _, _ string, file domain.File, done func(domain.File, error)) {
		reads[file.Path] = pendingRead{ctx, done}
	}
	complete := func(name string, err error) {
		t.Helper()
		read, ok := reads[name]
		if !ok {
			t.Fatalf("no preview read started for %q", name)
		}
		read.done(domain.File{Path: name, New: "package preview\n", DiskVersion: "version"}, err)
		tt.Frame()
	}
	clickProjectTreeLabel(t, tt, previewNotes)
	clickProjectTreeLabel(t, tt, previewReference)
	if read, ok := reads[previewNotes]; !ok || !errors.Is(read.ctx.Err(), context.Canceled) {
		t.Fatal("newer preview did not cancel the prior file read")
	}
	complete(previewReference, nil)
	complete(previewNotes, nil)
	checkActiveProjectPreview(t, app, previewReference, true)
	if len(app.repo().tabs) != 1 {
		t.Fatal("stale preview callback left an extra tab")
	}

	clickProjectTreeLabel(t, tt, previewSample)
	complete(previewSample, errors.New("test read failed"))
	checkActiveProjectPreview(t, app, previewReference, true)
	if !tt.HasText("test read failed") {
		t.Fatal("failed preview read did not show its error")
	}

	tt.Advance(time.Second)
	clickProjectTreeLabel(t, tt, previewNotes)
	clickProjectTreeLabel(t, tt, previewNotes)
	complete(previewNotes, nil)
	checkActiveProjectPreview(t, app, previewNotes, false)
}
