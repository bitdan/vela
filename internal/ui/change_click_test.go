package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	native "github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

func TestCommitPreviewTabContextMenu(t *testing.T) {
	a := New(application.New(), application.DefaultLayout())
	tt := native.NewTester(a.View, 1440, 900)
	if err := tt.Click("internal/ui/theme.go"); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("Commit: theme.go"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Close"); err != nil {
		t.Fatal(err)
	}
	r := a.repo()
	if r.preview != nil || len(r.tabs) != 1 || r.tabs[0].title != "main.go" {
		t.Fatal("right-click close affected the pinned tab")
	}
	if err := tt.Click("go.mod"); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("Commit: go.mod"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Close Other Tabs"); err != nil {
		t.Fatal(err)
	}
	if r.preview == nil || len(r.tabs) != 0 {
		t.Fatal("close others did not retain the preview")
	}
	if err := tt.RightClick("Commit: go.mod"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Pin Tab"); err != nil {
		t.Fatal(err)
	}
	if r.preview != nil || len(r.tabs) != 1 || !r.tabs[0].pinned {
		t.Fatal("pin did not promote preview")
	}
}

func TestChangeClickPreviewsAndDoubleClickOpensSource(t *testing.T) {
	a := New(application.New(), application.DefaultLayout())
	tt := native.NewTester(a.View, 1440, 900)
	const file = "internal/ui/theme.go"
	if err := tt.Click(file); err != nil {
		t.Fatal(err)
	}
	r := a.repo()
	if r.preview == nil || r.preview.path != file || len(r.tabs) != 1 || !tt.HasText("Commit: theme.go") {
		t.Fatalf("single click did not show a temporary Commit tab: preview=%v tabs=%d texts=%v", r.preview, len(r.tabs), tt.Texts())
	}
	if err := tt.Click("Next changed file"); err != nil {
		t.Fatal(err)
	}
	if r.preview.path != "go.mod" || a.Model.Active().Working != "go.mod" {
		t.Fatal("Diff navigation did not follow the Working list")
	}
	if err := tt.Click(file); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(file); err != nil {
		t.Fatal(err)
	}
	if r.preview != nil || len(r.tabs) != 2 || r.tabs[r.active].code == nil || r.tabs[r.active].path != file {
		t.Fatal("double click did not open editable source")
	}
	if !tt.HasText("vela › internal › ui › theme.go") || !tt.HasText("UTF-8") {
		t.Fatal("status bar is missing file context")
	}
}

func TestDiffPreviewUsesCurrentFileAndHunkCount(t *testing.T) {
	a := New(application.NewWorkspace(), application.DefaultLayout())
	repo := sessionRepository(t.TempDir())
	file := domain.File{Path: "改动 file.txt", Status: "M"}
	repo.Working = []domain.File{file}
	a.Model.Switch(a.installRepository(repo))
	var request domain.File
	var finish func(domain.File, error)
	a.ReadRepositoryFile = func(_ context.Context, _, _ string, file domain.File, done func(domain.File, error)) {
		request, finish = file, done
	}
	tt := native.NewTester(a.View, 1440, 900)
	file.Status, file.OldPath = "R", "原 file.txt"
	a.Model.Active().Repository.Working[0] = file
	tt.Frame()
	if err := tt.Click(file.Path); err != nil {
		t.Fatal(err)
	}
	if request != file || finish == nil {
		t.Fatalf("preview read received %+v, want %+v", request, file)
	}
	if a.repo().preview != nil || a.status != "Loading "+file.Path+"…" {
		t.Fatal("preview should wait for the file read")
	}
	finish(domain.File{}, errors.New("preview read failed"))
	tt.Frame()
	if a.repo().preview != nil || !tt.HasText("Could not read file · preview read failed") {
		t.Fatal("failed read should show the error and leave the preview closed")
	}
	finish = nil
	tt.Key(native.Cmd, native.KeyD)
	if finish == nil || request != file {
		t.Fatalf("keyboard retry received %+v, want %+v", request, file)
	}
	contextLines := strings.Repeat("context\r\n", 8)
	file.Old, file.New = "old\r\n"+contextLines+"old\r\n", "new\r\n"+contextLines+"new\r\n"
	finish(file, nil)
	tt.Frame()
	preview := a.repo().preview
	if preview == nil || !tt.HasText("2 differences") {
		t.Fatal("preview should show both differences")
	}
	if err := tt.Click("Next difference"); err != nil {
		t.Fatal(err)
	}
	if current, inside := preview.diff.CurrentHunk(); current != 1 || !inside {
		t.Fatalf("next difference moved to hunk %d, inside=%t", current, inside)
	}
	a.refreshOpenFileViews(repo.Root, file.Path)
	file.Old = file.New
	finish(file, nil)
	tt.Frame()
	if a.repo().preview != preview || !tt.HasText("0 differences") {
		t.Fatal("refresh should update the existing preview")
	}
	for _, label := range []string{"Previous difference", "Next difference"} {
		if button, ok := tt.Access(label); !ok || !button.Disabled {
			t.Fatalf("%q should be disabled without differences", label)
		}
	}
	a.refreshOpenFileViews(repo.Root, file.Path)
	file.New = "new on disk\r\n" + contextLines + "new\r\n"
	finish(file, nil)
	tt.Frame()
	if button, ok := tt.Access("Next difference"); !ok || button.Disabled || !tt.HasText("1 differences") {
		t.Fatal("a later refresh should restore difference navigation")
	}
}
