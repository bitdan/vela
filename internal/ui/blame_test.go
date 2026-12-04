package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	native "github.com/egoist/mygo/ui"
	"vela/internal/adapters/gitcli"
	"vela/internal/application"
	"vela/internal/domain"
)

const (
	annotateCommand = "Annotate with Git Blame"
	annotateGutter  = "Git Blame annotations"
	annotatePath    = "中文 source file.go"
	annotateOther   = "untracked notes.txt"
	annotateStaged  = "staged addition.txt"
	annotateEmpty   = "empty file.txt"
	annotateFirst   = "Establish annotation example"
	annotateSecond  = "Update the greeting"
)

func newAnnotateRepository(t *testing.T) (*gitcli.Executor, domain.Repository, string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "missing-git-config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := gitcli.New()
	if _, err := git.Initialize(t.Context(), root, "main"); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=Vela Test", "-c", "user.email=vela@example.test", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false"}, args...)...)
		cmd.Dir = root
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := "package sample\n\nconst stableLabel = \"stable\"\n\nfunc Greeting() string {\n\treturn \"hello\"\n}\n\nfunc Label() string {\n\treturn stableLabel\n}\n"
	for i := 1; i <= 50; i++ {
		before += fmt.Sprintf("\nconst value%02d = %d\n", i, i)
	}
	write(annotatePath, before)
	write(annotateEmpty, "")
	run("add", "--", annotatePath, annotateEmpty)
	t.Setenv("GIT_COMMITTER_DATE", "2025-01-10T12:01:00Z")
	run("commit", "--author", "Alice Hart <alice@example.test>", "--date", "2025-01-10T12:00:00Z", "-m", annotateFirst)
	first := run("rev-parse", "HEAD")
	after := strings.Replace(before, "return \"hello\"", "return \"welcome\"", 1)
	write(annotatePath, after)
	run("add", "--", annotatePath)
	t.Setenv("GIT_COMMITTER_DATE", "2025-11-20T12:01:00Z")
	run("commit", "--author", "Bob Li <bob@example.test>", "--date", "2025-11-20T12:00:00Z", "-m", annotateSecond, "-m", "Use the shared greeting in the example.")
	write(annotatePath, strings.Replace(after, "return stableLabel", "return \"local label\"", 1))
	write(annotateOther, "I have never been committed.\n")
	write(annotateStaged, "I exist only in the index.\n")
	run("add", "--", annotateStaged)
	repo, err := git.ReadRepository(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	return git, repo, first
}

func newAnnotateTester(t *testing.T, git *gitcli.Executor, repo domain.Repository, dark bool) (*Workspace, *native.Tester) {
	t.Helper()
	layout := application.DefaultLayout()
	layout.Dark = dark
	app := New(application.New(), layout)
	app.Model.Switch(app.installRepository(repo))
	app.ReadRepositoryFile = func(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
		resolved, err := git.ReadFile(ctx, root, source, file)
		done(resolved, err)
	}
	app.ReadEditorAnnotations = func(ctx context.Context, query application.EditorAnnotationQuery, done func(application.EditorAnnotations, error)) {
		result, err := application.ReadEditorAnnotations(ctx, query, git.ReadBlame)
		done(result, err)
	}
	app.ReadRepositoryLog = func(ctx context.Context, root string, snapshot domain.CommitLogSnapshot, offset, limit int, done func(domain.CommitLogPage, error)) {
		page, err := git.ReadCommitLog(ctx, root, snapshot, offset, limit)
		done(page, err)
	}
	app.ReadAnnotationCommit = func(ctx context.Context, root, oid string, done func(domain.Commit, error)) {
		page, err := git.ReadCommitLog(ctx, root, domain.CommitLogSnapshot{Tips: []string{oid}}, 0, 1)
		var commit domain.Commit
		if err == nil && len(page.Commits) == 1 {
			commit = page.Commits[0]
		}
		done(commit, err)
	}
	app.SaveRepositoryFile = func(context.Context, domain.Repository, domain.File, string, func(domain.Repository, domain.File, error, error)) {
		t.Fatal("annotating must not save an editor")
	}
	return app, native.NewTester(app.View, 1440, 900)
}

func openAnnotateProjectFile(t *testing.T, app *Workspace, tt *native.Tester, repo domain.Repository, path string) {
	t.Helper()
	for _, file := range repo.Project {
		if file.Path == path {
			app.run(openCode, commandTarget{source: "project", file: file})
			tt.Frame()
			if entry := app.activeDocument(); entry == nil || entry.code == nil || entry.path != path {
				t.Fatalf("failed to open %q: %s", path, app.status)
			}
			return
		}
	}
	t.Fatalf("fixture path %q not in Project", path)
}

func annotationBounds(t *testing.T, tt *native.Tester, label string) native.Rect {
	t.Helper()
	bounds, found := tt.Find(label)
	if !found || bounds.W <= 0 || bounds.H <= 0 {
		t.Fatalf("no visible %q: %v", label, tt.Texts())
	}
	return bounds
}

func openLineNumberMenu(t *testing.T, tt *native.Tester) {
	t.Helper()
	editor := annotationBounds(t, tt, "Source editor")
	tt.RightClickAt(editor.X+5, editor.Y+10)
}

func clickAnnotationTestTab(t *testing.T, tt *native.Tester, path string) {
	t.Helper()
	close := annotationBounds(t, tt, "Close "+path)
	// The file also appears in Changes. Click the tab directly, immediately
	// to the left of its close button.
	tt.ClickAt(close.X-8, close.Y+close.H/2)
}

func chooseAnnotateItem(t *testing.T, tt *native.Tester, path ...string) {
	t.Helper()
	if err := tt.ChooseMenuItem(path...); err != nil {
		t.Fatalf("%v; menu %v", err, tt.Menu())
	}
}

func assertAnnotationHidden(t *testing.T, tt *native.Tester) {
	t.Helper()
	if _, shown := tt.Find(annotateGutter); shown {
		t.Fatal("annotations are still visible")
	}
}

func saveAnnotateScreenshot(t *testing.T, tt *native.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("VELA_SCREENSHOTS"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		writeScreenshot(t, tt, filepath.Join(dir, "annotate-"+name+".png"))
	}
}

func TestAnnotateGitGutterInteraction(t *testing.T) {
	git, repo, first := newAnnotateRepository(t)
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			app, tt := newAnnotateTester(t, git, repo, theme == "dark")
			openAnnotateProjectFile(t, app, tt, repo, annotatePath)
			code := app.activeDocument().code
			originalEditor := annotationBounds(t, tt, "Source editor")
			assertAnnotationHidden(t, tt)
			saveAnnotateScreenshot(t, tt, theme+"-off")

			openLineNumberMenu(t, tt)
			chooseAnnotateItem(t, tt, annotateCommand)
			gutter := annotationBounds(t, tt, annotateGutter)
			source := annotationBounds(t, tt, "Source editor")
			if gutter.X != originalEditor.X || gutter.X+gutter.W > source.X || gutter.Y != source.Y {
				t.Fatalf("annotations are not to the left of the original editor: gutter=%+v editor=%+v", gutter, source)
			}
			older := annotationBounds(t, tt, "Blame line 1")
			newer := annotationBounds(t, tt, "Blame line 6")
			if !tt.HasText("2025/01/10") || !tt.HasText("Alice Hart") || !tt.HasText("2025/11/20") || !tt.HasText("Bob Li") {
				t.Fatal("dates and authors from both commits did not render")
			}
			frame := tt.Image()
			oldColor := frame.RGBAAt(int(older.X+older.W-3), int(older.Y+older.H/2))
			newColor := frame.RGBAAt(int(newer.X+newer.W-3), int(newer.Y+newer.H/2))
			if oldColor == newColor {
				t.Fatalf("new and old commits use the same gutter color: %v", oldColor)
			}
			if _, found := tt.Find("Blame line 10"); found {
				t.Fatal("worktree-modified line inherited committed authorship")
			}
			if app.activeDocument().code != code || len(app.repo().tabs) != 1 || code.ReadOnly {
				t.Fatal("Annotate replaced the editable source tab")
			}
			for _, doc := range app.searchDocuments(false) {
				if strings.Contains(doc.file.New, "Alice Hart") || strings.Contains(doc.file.New, first) {
					t.Fatal("gutter attribution leaked into source search")
				}
			}
			saveAnnotateScreenshot(t, tt, theme+"-on")

			tt.Move(older.X+older.W/2, older.Y+older.H/2)
			tt.Advance(time.Second)
			for _, text := range []string{first, "Alice Hart", "2025/01/10", annotateFirst} {
				if !tt.HasText(text) {
					t.Fatalf("hover did not show %q: %q", text, tt.Texts())
				}
			}
			saveAnnotateScreenshot(t, tt, theme+"-tooltip")
			tt.Move(newer.X+newer.W/2, newer.Y+newer.H/2)
			tt.Advance(time.Second)
			if !tt.HasText("Use the shared greeting") {
				t.Fatal("hover only showed the subject of the commit with a message body")
			}

			selection := app.Model.Active().Commit
			if err := tt.Click("Blame line 6"); err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{"Line Commit Details", repo.Head, "Use the shared greeting in the example."} {
				if !tt.HasText(text) {
					t.Fatalf("click did not open exact Bob commit details: missing %q", text)
				}
			}
			if app.Model.Active().Commit != selection {
				t.Fatal("annotation details changed the global Log selection")
			}
			if err := tt.Click("Close Line Commit Details"); err != nil {
				t.Fatal(err)
			}
			tt.SetSize(1280, 760)
			annotationBounds(t, tt, "Blame line 6")
			tt.SetSize(1440, 900)
			tt.Scroll(gutter.X+gutter.W/2, gutter.Y+gutter.H/2, 0, 600)
			if _, shown := tt.Find("Blame line 1"); shown {
				t.Fatal("gutter kept the first annotation after scrolling past it")
			}
			if err := tt.Click("Source editor"); err != nil {
				t.Fatal(err)
			}
			tt.Key(native.Ctrl, native.KeyHome)
			annotationBounds(t, tt, "Blame line 1")
			if !tt.Focused("Source editor") {
				t.Fatal("source keyboard navigation lost focus with the gutter open")
			}
			withGit := annotationBounds(t, tt, annotateGutter)
			tt.Key(native.Alt, native.Key0)
			withoutGit := annotationBounds(t, tt, annotateGutter)
			if !app.Layout.HideGit || withoutGit.H <= withGit.H {
				t.Fatalf("annotations did not grow when Git was hidden: got %+v, want taller than %+v", withoutGit, withGit)
			}
			tt.Key(native.Alt, native.Key0)
			if app.Layout.HideGit || annotationBounds(t, tt, annotateGutter) != withGit {
				t.Fatal("annotations did not return to their original bounds when Git reopened")
			}
			if err := tt.RightClick(annotateGutter); err != nil {
				t.Fatal(err)
			}
			chooseAnnotateItem(t, tt, "Close Annotations")
			assertAnnotationHidden(t, tt)
			if got := annotationBounds(t, tt, "Source editor"); got != originalEditor {
				t.Fatalf("closing annotations did not restore editor bounds: got %+v want %+v", got, originalEditor)
			}

			if err := tt.RightClick("Source editor"); err != nil {
				t.Fatal(err)
			}
			chooseAnnotateItem(t, tt, "Git", annotateCommand)
			annotationBounds(t, tt, annotateGutter)
			if err := tt.RightClick("Source editor"); err != nil {
				t.Fatal(err)
			}
			chooseAnnotateItem(t, tt, "Git", annotateCommand)
			assertAnnotationHidden(t, tt)

			if err := tt.Click("Main menu"); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click("Git menu"); err != nil {
				t.Fatal(err)
			}
			chooseAnnotateItem(t, tt, "Current File", annotateCommand)
			annotationBounds(t, tt, annotateGutter)

			tt.Key(native.Cmd|native.Shift, native.KeyP)
			tt.Type(annotateCommand)
			tt.Key(0, native.KeyEnter)
			assertAnnotationHidden(t, tt)

			updated, err := git.RefreshRepository(t.Context(), repo)
			if err != nil {
				t.Fatal(err)
			}
			if updated.Head != repo.Head || updated.IndexVersion != repo.IndexVersion || updated.WorktreeVersion != repo.WorktreeVersion {
				t.Fatal("annotation changed HEAD, the index, or the working tree")
			}
		})
	}
}

func TestAnnotateGitGutterUnsavedLineMapping(t *testing.T) {
	git, repo, _ := newAnnotateRepository(t)
	app, tt := newAnnotateTester(t, git, repo, true)
	openAnnotateProjectFile(t, app, tt, repo, annotatePath)
	openLineNumberMenu(t, tt)
	chooseAnnotateItem(t, tt, annotateCommand)
	annotationBounds(t, tt, "Blame line 6")

	if err := tt.Click("Source editor"); err != nil {
		t.Fatal(err)
	}
	tt.Key(native.Ctrl, native.KeyHome)
	tt.Type("// unsaved insertion\n")
	if !app.activeDocument().code.Buffer.Modified() {
		t.Fatal("fixture did not edit the source buffer")
	}
	if _, shown := tt.Find("Blame line 6"); shown {
		t.Fatal("stale attribution stayed on a shifted line after typing")
	}

	// Reload for the edited buffer through its normal toggle. A previously
	// attributed line must move with the insertion, and local edits stay blank.
	if _, shown := tt.Find(annotateGutter); shown {
		if err := tt.RightClick(annotateGutter); err != nil {
			t.Fatal(err)
		}
		chooseAnnotateItem(t, tt, "Close Annotations")
	}
	openLineNumberMenu(t, tt)
	chooseAnnotateItem(t, tt, annotateCommand)
	for _, label := range []string{"Blame line 1", "Blame line 11"} {
		if _, attributed := tt.Find(label); attributed {
			t.Fatalf("uncommitted row %q acquired attribution", label)
		}
	}
	shifted := annotationBounds(t, tt, "Blame line 7")
	tt.Move(shifted.X+shifted.W/2, shifted.Y+shifted.H/2)
	tt.Advance(time.Second)
	if !tt.HasText(repo.Head) || !tt.HasText("Bob Li") {
		t.Fatal("edited buffer shifted a committed line to the wrong author")
	}
}

func TestAnnotateGitGutterUnavailableFile(t *testing.T) {
	git, repo, _ := newAnnotateRepository(t)
	app, tt := newAnnotateTester(t, git, repo, true)
	read := app.ReadEditorAnnotations
	app.ReadEditorAnnotations = func(context.Context, application.EditorAnnotationQuery, func(application.EditorAnnotations, error)) {
		t.Fatal("file absent from HEAD reached the annotation reader")
	}
	for _, file := range []struct{ path, reason string }{
		{annotateOther, "Untracked files have no Git annotations"},
		{annotateStaged, "File is not present in HEAD"},
	} {
		t.Run(file.path, func(t *testing.T) {
			openAnnotateProjectFile(t, app, tt, repo, file.path)
			openLineNumberMenu(t, tt)
			if err := tt.ChooseMenuItem(annotateCommand); err == nil || !strings.Contains(err.Error(), "is disabled") {
				t.Fatalf("expected a disabled annotation action, got %v", err)
			}
			if !tt.HasText(file.reason) {
				t.Fatalf("disabled annotation has no visible explanation: %v", tt.Menu())
			}
			tt.CloseMenu()
			assertAnnotationHidden(t, tt)
			if tt.HasText("exit status") {
				t.Fatal("raw Git failure is visible")
			}
		})
	}
	app.ReadEditorAnnotations = read
	openAnnotateProjectFile(t, app, tt, repo, annotateEmpty)
	openLineNumberMenu(t, tt)
	chooseAnnotateItem(t, tt, annotateCommand)
	if !tt.HasText("No committed lines to annotate") {
		t.Fatal("empty committed file shows no annotation feedback")
	}
}

func TestAnnotateLateReadIsDiscarded(t *testing.T) {
	git, repo, _ := newAnnotateRepository(t)
	app, tt := newAnnotateTester(t, git, repo, true)
	openAnnotateProjectFile(t, app, tt, repo, annotateOther)
	openAnnotateProjectFile(t, app, tt, repo, annotatePath)
	var finish func(application.EditorAnnotations, error)
	var request context.Context
	var query application.EditorAnnotationQuery
	app.ReadEditorAnnotations = func(ctx context.Context, q application.EditorAnnotationQuery, done func(application.EditorAnnotations, error)) {
		request, query, finish = ctx, q, done
	}

	openLineNumberMenu(t, tt)
	chooseAnnotateItem(t, tt, annotateCommand)
	if finish == nil || query.Revision != repo.Head {
		t.Fatal("annotation did not request worktree attribution at fixed HEAD")
	}
	if !tt.HasText("Loading Git annotations") {
		t.Fatal("annotation read shows no loading feedback")
	}
	result, err := application.ReadEditorAnnotations(t.Context(), query, git.ReadBlame)
	if err != nil {
		t.Fatal(err)
	}
	clickAnnotationTestTab(t, tt, annotateOther)
	finish(result, nil)
	tt.Frame()
	assertAnnotationHidden(t, tt)
	if request.Err() != context.Canceled {
		t.Fatal("switching tabs did not cancel the prior annotation request")
	}
	if entry := app.activeDocument(); entry == nil || entry.path != annotateOther {
		t.Fatal("late annotation changed the active file")
	}
	clickAnnotationTestTab(t, tt, annotatePath)
	if _, found := tt.Find("Blame line 6"); found {
		t.Fatal("tab switch allowed late attribution into the original editor")
	}

	openLineNumberMenu(t, tt)
	chooseAnnotateItem(t, tt, annotateCommand)
	if request == nil || request.Err() != nil {
		t.Fatal("annotation did not restart after leaving the editor")
	}
	chooseRepository(t, tt, "sandbox")
	finish(result, nil)
	tt.Frame()
	assertAnnotationHidden(t, tt)
	if request.Err() != context.Canceled || app.Model.Active().Repository.Name != "sandbox" || app.activeDocument() != nil {
		t.Fatal("late annotation polluted another repository")
	}
}

func TestAnnotateGitGutterReadFailureAndCancel(t *testing.T) {
	git, repo, _ := newAnnotateRepository(t)
	app, tt := newAnnotateTester(t, git, repo, false)
	openAnnotateProjectFile(t, app, tt, repo, annotatePath)
	var request context.Context
	var finish func(application.EditorAnnotations, error)
	app.ReadEditorAnnotations = func(ctx context.Context, _ application.EditorAnnotationQuery, done func(application.EditorAnnotations, error)) {
		request, finish = ctx, done
	}
	openLineNumberMenu(t, tt)
	chooseAnnotateItem(t, tt, annotateCommand)
	if finish == nil {
		t.Fatal("annotation request did not start")
	}
	if !tt.HasText("Loading Git annotations") {
		t.Fatal("annotation has no visible loading feedback")
	}
	finish(application.EditorAnnotations{}, errors.New("git blame exit status 128"))
	tt.Frame()
	if tt.HasText("exit status 128") || tt.HasText("Loading Git annotations") {
		t.Fatal("annotation failure showed raw error or stayed loading")
	}
	if !tt.HasText("Could not load Git annotations") {
		t.Fatal("failed annotation has no user-facing feedback")
	}

	// A fresh attempt is cancellable before a new result can install.
	if _, shown := tt.Find(annotateGutter); shown {
		if err := tt.RightClick(annotateGutter); err != nil {
			t.Fatal(err)
		}
		chooseAnnotateItem(t, tt, "Close Annotations")
	}
	openLineNumberMenu(t, tt)
	chooseAnnotateItem(t, tt, annotateCommand)
	if request == nil || request.Err() != nil {
		t.Fatal("annotation did not start a fresh request after an error")
	}
	openLineNumberMenu(t, tt)
	chooseAnnotateItem(t, tt, "Close Annotations")
	finish(application.EditorAnnotations{}, nil)
	tt.Frame()
	if request.Err() != context.Canceled {
		t.Fatal("closing the annotations did not cancel the pending read")
	}
	assertAnnotationHidden(t, tt)
}
