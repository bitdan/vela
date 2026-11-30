package ui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	native "github.com/egoist/mygo/ui"
	"vela/internal/adapters/gitcli"
	"vela/internal/application"
	"vela/internal/domain"
)

func comparisonEntryWorkspace(t *testing.T) (*Workspace, domain.Repository) {
	t.Helper()
	a, repo := historicalWorkspace(t)
	repo.WorktreeVersion = strings.Repeat("f", 64)
	repo.Branches = []string{"main", "topic", "origin/release", "refs/tags/v1.0"}
	repo.Refs = map[string]string{
		"refs/heads/main": repo.Head, "refs/heads/topic": strings.Repeat("c", 40),
		"refs/remotes/origin/release": strings.Repeat("d", 40), "refs/tags/v1.0": strings.Repeat("e", 40),
	}
	repo.RemoteBranches = map[string]bool{"origin/release": true}
	a.Model.Active().Repository = repo
	a.ReadRepositoryComparisonCommits = func(_ context.Context, _ string, _ domain.RevisionComparison, _, _ int, done func(domain.CommitLogPage, error)) {
		done(domain.CommitLogPage{}, nil)
	}
	return a, repo
}

func TestF7BranchPopupCommandsAndOrder(t *testing.T) {
	a, repo := comparisonEntryWorkspace(t)
	a.ReadRepositoryComparison = func(context.Context, domain.Repository, string, string, func(domain.RevisionComparison, error)) {}
	tt := native.NewTester(a.View, 1440, 900)
	if err := tt.Click("Current branch"); err != nil {
		t.Fatal(err)
	}
	if a.refPicker == nil || a.refPicker.outline.Item(a.refPicker.selected) != "main" {
		t.Fatal("current ref was not selected")
	}
	tt.Key(0, native.KeyEnter)
	for _, label := range []string{"Compare with 'main'", "Show commits in 'main' that are missing in 'main'"} {
		if err := tt.ChooseMenuItem(label); err == nil || !strings.Contains(err.Error(), "is disabled") {
			t.Fatalf("current ref command %q: %v (menu %v)", label, err, tt.Menu())
		}
	}
	tt.Key(0, native.KeyEscape)
	if a.refPicker == nil || len(tt.Menu()) != 0 {
		t.Fatal("Escape should dismiss the ref's menu first")
	}
	if err := tt.Click("Search for branches"); err != nil {
		t.Fatal(err)
	}
	tt.Type("release")
	if _, ok := tt.Find("Reference origin/release"); !ok {
		t.Fatal("remote ref did not match search")
	}
	if _, ok := tt.Find("Reference main"); ok {
		t.Fatal("nonmatching ref was shown")
	}
	if err := tt.RightClick("Reference origin/release"); err != nil {
		t.Fatal(err)
	}
	items := tt.Menu()
	missing := slices.Index(items, "Show commits in 'origin/release' that are missing in 'main'")
	compare := slices.Index(items, "Compare with 'main'")
	merge := slices.Index(items, "Merge 'origin/release' into 'main'")
	if compare < 0 || merge <= compare || missing <= merge || !slices.Contains(items, "Checkout") {
		t.Fatalf("wrong ref menu or order: %v", items)
	}
	tt.CloseMenu()
	delete(repo.Refs, "refs/remotes/origin/release")
	tt.Frame()
	if choice, ok := tt.Access("origin/release — Reference changed. Reopen the selector to refresh it"); !ok {
		t.Fatalf("stale reference = %+v, present = %v", choice, ok)
	}
	tt.Key(0, native.KeyDown)
	tt.Key(0, native.KeyEnter)
	tt.Key(0, native.KeyContextMenu)
	if len(tt.Menu()) != 0 || a.refPicker == nil {
		t.Fatalf("stale reference opened commands: %v", tt.Menu())
	}
	tt.Key(0, native.KeyEscape)
	if a.refPicker == nil || a.refPicker.query != "" {
		t.Fatal("the first Escape should clear ref speed search")
	}
	tt.Key(0, native.KeyEscape)
	if a.refPicker != nil || a.Model.Active().Repository.Head != repo.Head || !tt.Focused("Current branch") {
		t.Fatal("closing the picker changed HEAD or lost toolbar focus")
	}
}

func TestF7FileRefPicker(t *testing.T) {
	a, repo := comparisonEntryWorkspace(t)
	file := domain.File{Path: "a.go", New: "package disk\n", DiskVersion: "disk"}
	a.SaveRepositoryFile = func(context.Context, domain.Repository, domain.File, string, func(domain.Repository, domain.File, error, error)) {
		t.Fatal("file comparison saved an unsaved document")
	}
	a.openCode("project", file)
	source := a.activeDocument().code
	source.Insert("// unsaved\n")
	var readSource string
	var readContext context.Context
	var complete func(domain.File, error)
	a.ReadRepositoryFile = func(ctx context.Context, root, gotSource string, identity domain.File, done func(domain.File, error)) {
		if root != repo.Root || identity != (domain.File{Path: file.Path}) {
			t.Fatalf("wrong scoped read: %s, %+v", root, identity)
		}
		readSource, readContext, complete = gotSource, ctx, done
	}
	tt := native.NewTester(a.View, 1440, 900)
	open := func() {
		t.Helper()
		if err := tt.RightClick("Source editor"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("Git", commandLabel(compareBranch)); err != nil {
			t.Fatal(err)
		}
		if !tt.Focused("Reference choices") {
			t.Fatal("file ref tree did not take focus")
		}
		if _, ok := tt.Find("Reference main"); ok {
			t.Fatal("file picker offered the current branch")
		}
	}
	open()
	tt.Type("v1.0")
	tt.Key(0, native.KeyDown)
	tt.Key(0, native.KeyEnter)
	if complete == nil || readSource != "local:"+repo.Refs["refs/tags/v1.0"] || a.refPicker != nil {
		t.Fatalf("keyboard pick did not read a fixed tag object: %q", readSource)
	}
	resolved := file
	resolved.Old = resolved.New
	complete(resolved, nil)
	tt.Frame()
	diff := a.activeDocument()
	if diff.diff == nil || diff.diff.Old.String() != file.New || diff.diff.New.String() != file.New ||
		!strings.Contains(diff.context, "No differences") || !source.Buffer.Modified() {
		t.Fatalf("unchanged file did not open a disk diff or unsaved source was lost: %+v", diff)
	}
	a.activate("code:project:" + file.Path)
	tt.Frame()
	open()
	if err := tt.Click("Reference topic"); err != nil {
		t.Fatal(err)
	}
	if a.refPicker != nil || readSource != "local:"+repo.Refs["refs/heads/topic"] {
		t.Fatalf("mouse pick did not resolve topic: %q", readSource)
	}
	complete(domain.File{}, application.ErrFileNotInRevision)
	if a.status != "File a.go doesn't exist in branch 'topic'" || len(a.repo().tabs) != 2 {
		t.Fatalf("missing file result = %q, tabs=%d", a.status, len(a.repo().tabs))
	}
	open()
	tt.Type("v1.0")
	tt.Key(0, native.KeyEnter)
	complete(domain.File{}, errors.Join(application.ErrFileNotInRevision, errors.New("read failed")))
	if a.status != "File a.go doesn't exist in tag 'v1.0'" {
		t.Fatalf("missing tag file result = %q", a.status)
	}
	open()
	tt.Key(0, native.KeyEscape)
	if a.refPicker != nil || a.repositoryFileRead != nil {
		t.Fatal("Escape should dismiss the picker before a read starts")
	}
	open()
	tt.Type("topic")
	tt.Key(0, native.KeyEnter)
	tt.Key(0, native.KeyEscape)
	complete(resolved, nil)
	if readContext.Err() == nil || a.status != "File preview canceled" || len(a.repo().tabs) != 2 {
		t.Fatal("cancelled file read changed the tabs")
	}
}

func TestF7WorkingTreeComparisonStateAndReuse(t *testing.T) {
	a, repo := comparisonEntryWorkspace(t)
	var reads int
	var readContext context.Context
	var complete func(domain.RevisionComparison, error)
	a.ReadRepositoryComparison = func(ctx context.Context, snapshot domain.Repository, ref, mode string, done func(domain.RevisionComparison, error)) {
		if ref != "refs/heads/topic" || snapshot.Root != repo.Root {
			t.Fatalf("unexpected comparison target: %q, %s", ref, snapshot.Root)
		}
		reads++
		if mode == "committed" {
			done(domain.RevisionComparison{Left: repo.Refs[ref], Right: repo.Head}, nil)
			return
		}
		readContext, complete = ctx, done
	}
	a.run(compareCurrentBranch, commandTarget{source: "topic"})
	tt := native.NewTester(a.View, 1440, 900)
	if err := tt.RightClick("topic"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Show Diff with Working Tree"); err != nil {
		t.Fatal(err)
	}
	title := "Changes Between topic and Current Working Tree"
	if !tt.HasText(title) || !tt.HasText("Reading working tree differences…") || a.branchComparison != nil {
		t.Fatal("loading should appear in the new nonmodal tab")
	}
	if button, ok := tt.Access(commandLabel(openComparisonEntry)); !ok || !button.Disabled {
		t.Fatalf("Show Diff should be disabled while loading: %+v", button)
	}
	if err := tt.Click(commandLabel(cancelBranchComparison)); err != nil {
		t.Fatal(err)
	}
	complete(domain.RevisionComparison{Left: repo.Refs["refs/heads/topic"], WorktreeVersion: repo.WorktreeVersion}, nil)
	tt.Frame()
	if readContext.Err() == nil || !tt.HasText("Query cancelled. Reload to retry.") {
		t.Fatal("cancelled query accepted its old callback")
	}
	if err := tt.Click(commandLabel(reloadBranchComparison)); err != nil {
		t.Fatal(err)
	}
	complete(domain.RevisionComparison{}, errors.New("snapshot changed"))
	tt.Frame()
	if !tt.HasText("Could not load diff with topic: snapshot changed") {
		t.Fatal("comparison error was not displayed")
	}
	if err := tt.Click(commandLabel(reloadBranchComparison)); err != nil {
		t.Fatal(err)
	}
	complete(domain.RevisionComparison{Left: repo.Refs["refs/heads/topic"], WorktreeVersion: repo.WorktreeVersion}, nil)
	tt.Frame()
	if !tt.HasText("No differences") {
		t.Fatal("empty comparison was not displayed")
	}
	a.run(branchDiff, commandTarget{source: "topic"})
	if reads != 4 || len(a.repo().tabs) != 2 {
		t.Fatalf("both modes should coexist and reuse their tab: reads=%d tabs=%d", reads, len(a.repo().tabs))
	}
	snapshot := a.SessionSnapshot()
	for _, saved := range snapshot.Repositories {
		if saved.Root == repo.Root && (len(saved.Tabs) != 1 || saved.Tabs[0].Comparison == nil || saved.ActiveTab != "") {
			t.Fatalf("working tree result was persisted: %+v", saved)
		}
	}
	originalWidth := a.Layout.Commit
	tt.Press(409, 200)
	tt.Move(479, 200)
	tt.Release(479, 200)
	if a.Layout.Commit <= originalWidth || !tt.HasText(title) {
		t.Fatal("resizing the Commit panel lost the working tree result")
	}
	if err := tt.Click("Toggle Git"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(title) || !a.Layout.HideGit {
		t.Fatal("result tab was lost when the Log was hidden")
	}
	if err := tt.Click("Toggle Git"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(title) || a.Layout.HideGit {
		t.Fatal("result tab was lost when the Log was restored")
	}
	if err := tt.Click(commandLabel(reloadBranchComparison)); err != nil {
		t.Fatal(err)
	}
	file := domain.File{Path: "changed.txt", Status: "M"}
	complete(domain.RevisionComparison{
		Left: repo.Refs["refs/heads/topic"], WorktreeVersion: repo.WorktreeVersion, Files: []domain.File{file},
	}, nil)
	var diffContext context.Context
	var finishDiff func(domain.File, error)
	a.ReadRepositoryFile = func(ctx context.Context, _, _ string, _ domain.File, done func(domain.File, error)) {
		diffContext, finishDiff = ctx, done
	}
	tt.Frame()
	if err := tt.Click("Working Tree change " + file.Path); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, native.KeyEnter)
	if finishDiff == nil {
		t.Fatal("Enter did not request the selected Diff")
	}
	if err := tt.Click("Close " + title); err != nil {
		t.Fatal(err)
	}
	a.run(reopenTab, commandTarget{})
	finishDiff(file, nil)
	if diffContext.Err() == nil || a.activeDocument() != nil || len(a.repo().tabs) != 2 {
		t.Fatal("closed comparison accepted an old Diff after reopening")
	}
}

func TestF7WorkingTreePolarityFromGit(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "--initial-branch=main")
	git("config", "core.autocrlf", "false")
	write("暂存 文件.txt", "stage base\n")
	write("unstaged.txt", "unstaged base\n")
	write("deleted.txt", "target has this file\n")
	write("old name.txt", "rename content\n")
	git("add", ".")
	git("-c", "user.name=Vela Test", "-c", "user.email=vela@example.test", "-c", "commit.gpgsign=false", "commit", "-m", "base")
	git("branch", "topic")
	write("暂存 文件.txt", "staged change\n")
	write("new file.txt", "working tree addition\n")
	git("add", "--", "暂存 文件.txt", "new file.txt")
	write("unstaged.txt", "unstaged change\n")
	write("untracked.txt", "not in the comparison\n")
	if err := os.Remove(filepath.Join(root, "deleted.txt")); err != nil {
		t.Fatal(err)
	}
	git("mv", "--", "old name.txt", "renamed file.txt")

	g := gitcli.New()
	repo, err := g.ReadRepository(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	a := New(application.New(), application.DefaultLayout())
	a.Model.Switch(a.installRepository(repo))
	a.ReadRepositoryComparison = func(ctx context.Context, snapshot domain.Repository, ref, mode string, done func(domain.RevisionComparison, error)) {
		result, err := g.ReadBranchComparison(ctx, snapshot, ref, mode == "working")
		done(result, err)
	}
	a.ReadRepositoryFile = func(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
		if domain.ComparisonWorktreeVersion(source) != repo.WorktreeVersion {
			t.Fatalf("diff source does not name the captured working tree: %s", source)
		}
		result, err := g.ReadFile(ctx, root, source, file)
		done(result, err)
	}
	a.run(branchDiff, commandTarget{source: "topic"})
	workspace := a.repo().tabs[a.repo().active].comparison
	if !workspace.ready || len(workspace.comparison.Files) != 5 {
		t.Fatalf("working snapshot: %q, files=%+v", workspace.message, workspace.comparison.Files)
	}
	tt := native.NewTester(a.View, 1440, 900)
	for _, change := range []struct {
		path, status, left, right string
	}{
		{"暂存 文件.txt", "M", "staged change\n", "stage base\n"},
		{"unstaged.txt", "M", "unstaged change\n", "unstaged base\n"},
		{"new file.txt", "D", "working tree addition\n", ""},
		{"deleted.txt", "A", "", "target has this file\n"},
		{"renamed file.txt", "R", "rename content\n", "rename content\n"},
	} {
		row := "Working Tree change " + change.path
		if change.status == "R" && !tt.HasText("renamed file.txt → old name.txt") {
			t.Fatal("rename list did not show local path first")
		}
		if err := tt.RightClick(row); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("Show Diff"); err != nil {
			t.Fatal(err)
		}
		diff := a.activeDocument()
		if diff == nil || diff.diff == nil || diff.diff.Old.String() != change.left || diff.diff.New.String() != change.right ||
			workingComparisonStatus(diff.file.Status) != change.status {
			t.Fatalf("wrong polarity for %s: %+v, status=%q", change.path, diff, a.status)
		}
		if err := tt.Click(comparisonTabTitle(workspace)); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := tt.Find("Working Tree change untracked.txt"); ok {
		t.Fatal("comparison included untracked files")
	}
	after, err := g.ReadRepository(context.Background(), root)
	if err != nil || after.Head != repo.Head || after.IndexVersion != repo.IndexVersion || after.WorktreeVersion != repo.WorktreeVersion {
		t.Fatalf("comparison altered the temporary repository: %v", err)
	}
}

func TestF7ComparisonEntryScreenshots(t *testing.T) {
	dir := os.Getenv("VELA_SCREENSHOTS")
	if dir == "" {
		t.Skip("set VELA_SCREENSHOTS to export PNGs")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			a, repo := comparisonEntryWorkspace(t)
			a.Layout.Dark = theme == "dark"
			a.Layout.Appearance.FollowSystem = false
			repo.Remotes = []domain.Remote{{Name: "origin"}}
			a.Model.Active().Repository = repo
			a.OperateRepository = func(context.Context, domain.Repository, domain.RepositoryOperation, func(domain.Repository, error, error)) {
				t.Fatal("capturing comparison opened a Git write")
			}
			changed := []domain.File{
				{Path: "docs/overview.md", Status: "M"},
				{Path: "docs/local-notes.md", Status: "A"},
				{Path: "docs/topic-notes.md", Status: "D"},
				{Path: "internal/compare.go", OldPath: "internal/compare_old.go", Status: "R"},
			}
			a.ReadRepositoryComparison = func(_ context.Context, _ domain.Repository, ref, mode string, done func(domain.RevisionComparison, error)) {
				done(domain.RevisionComparison{Left: repo.Refs[ref], WorktreeVersion: repo.WorktreeVersion, Files: changed}, nil)
			}
			a.ReadRepositoryFile = func(_ context.Context, _, _ string, file domain.File, done func(domain.File, error)) {
				file.Old = "# Overview\n\nBranch notes use fixed revisions.\nReview history before merging.\n"
				file.New = "# Overview\n\nLocal notes track work in progress.\nReview history before merging.\n"
				done(file, nil)
			}
			a.openCode("project", domain.File{Path: "docs/overview.md", New: "# Overview\n"})
			tt := native.NewTester(a.View, 1440, 900)
			capture := func(scene string) {
				t.Helper()
				writeScreenshot(t, tt, filepath.Join(dir, "f7-"+scene+"-"+theme+".png"))
			}
			if err := tt.Click("Current branch"); err != nil {
				t.Fatal(err)
			}
			capture("current-branch-popup")
			tt.Key(0, native.KeyEscape)
			if err := tt.RightClick("Source editor"); err != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem("Git", commandLabel(compareBranch)); err != nil {
				t.Fatal(err)
			}
			capture("file-ref-picker")
			tt.Key(0, native.KeyEscape)
			a.run(branchDiff, commandTarget{source: "topic"})
			tt.Frame()
			if err := tt.Click("Working Tree change docs/overview.md"); err != nil {
				t.Fatal(err)
			}
			capture("working-tree-results")
			tt.Key(0, native.KeyEnter)
			if diff := a.activeDocument(); diff == nil || diff.diff == nil || !strings.Contains(diff.diff.Old.String(), "Local notes") {
				t.Fatal("working tree Diff was not opened with local on the left")
			}
			capture("working-tree-diff")
		})
	}
}
