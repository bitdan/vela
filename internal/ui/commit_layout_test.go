package ui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	native "github.com/egoist/mygo/ui"
	"vela/internal/adapters/gitcli"
	"vela/internal/application"
	"vela/internal/domain"
)

func commitLayoutWorkspace(t *testing.T) (*Workspace, string) {
	t.Helper()
	repo := sessionRepository(t.TempDir())
	repo.Name = "commit-layout"
	repo.CurrentBranch = "feature/commit-panel"
	repo.Head = strings.Repeat("a", 40)
	repo.HeadMessage = "Previous commit\n\nOriginal body\n"
	repo.IndexVersion = "index"
	repo.Working = []domain.File{{Path: "default-work.go", Status: "M"}, {Path: "feature-work.go", Status: "M"}}
	repo.Staged = []domain.File{{Path: "staged-default.go", Status: "M"}, {Path: "staged-feature.go", Status: "M"}}
	repo.Remotes = []domain.Remote{{Name: "origin", URL: "https://example.test/commit-layout.git"}}
	repo.History = []domain.Commit{
		{Hash: strings.Repeat("b", 40), Subject: "Latest message", Body: "Latest body"},
		{Hash: strings.Repeat("c", 40), Subject: "Earlier message"},
	}
	a := New(application.New(), application.DefaultLayout())
	a.Model.Switch(a.installRepository(repo))
	state := &a.Model.Active().Changelists
	id, err := state.Create("Feature")
	if err != nil {
		t.Fatal(err)
	}
	if err := state.Move([]string{"feature-work.go", "staged-feature.go"}, id); err != nil {
		t.Fatal(err)
	}
	policy := state.Policy()
	policy.EmptyInactive = "Keep"
	state.SetPolicy(policy)
	a.CommitRepository = func(context.Context, domain.Repository, string, bool, func(domain.Repository, error, error)) {
		t.Fatal("unexpected commit")
	}
	a.OperateRepository = func(context.Context, domain.Repository, domain.RepositoryOperation, func(domain.Repository, error, error)) {
		t.Fatal("unexpected repository operation")
	}
	return a, id
}

func TestCommitPanelChangelistLayoutAndActions(t *testing.T) {
	a, featureID := commitLayoutWorkspace(t)
	tt := native.NewTester(a.View, 1440, 900)
	working, ok := tt.Access("Working changelist")
	if !ok || working.Bounds.H != logActionSize {
		t.Fatalf("Working changelist bounds = %+v, present = %v", working.Bounds, ok)
	}
	newList, _ := tt.Access("New Changelist")
	manage, _ := tt.Access("Manage Changelists")
	if newList.Bounds.H != logActionSize || manage.Bounds.H != logActionSize ||
		working.Bounds.Y != newList.Bounds.Y || newList.Bounds.Y != manage.Bounds.Y {
		t.Fatalf("changelist controls are not one compact row: %+v %+v %+v", working.Bounds, newList.Bounds, manage.Bounds)
	}
	if !tt.HasText("2 files · all changelists") || tt.HasText("Commit includes staged files from all changelists") {
		t.Fatalf("staged scope is not in its heading: %v", tt.Texts())
	}
	for _, label := range []string{"Create Commit", "Commit and Push…"} {
		if control, ok := tt.Access(label); !ok || !control.Disabled {
			t.Fatalf("%s should be disabled with an empty message: %+v", label, control)
		}
	}
	commit, _ := tt.Access("Create Commit")
	push, _ := tt.Access("Commit and Push…")
	options, _ := tt.Access("Show Commit Options")
	if !(commit.Bounds.X < push.Bounds.X && push.Bounds.X < options.Bounds.X) ||
		commit.Bounds.Y+commit.Bounds.H/2 != options.Bounds.Y+options.Bounds.H/2 {
		t.Fatalf("commit actions are not ordered in one row: %+v %+v %+v", commit.Bounds, push.Bounds, options.Bounds)
	}

	if err := tt.Click("Working changelist"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		tt.Key(0, native.KeyDown)
	}
	tt.Key(0, native.KeyEnter)
	if a.repo().changelistFilter != featureID || a.Model.Active().Changelists.Active != "default" {
		t.Fatalf("filter and active list diverged: filter = %q, active = %q", a.repo().changelistFilter, a.Model.Active().Changelists.Active)
	}
	if !tt.HasText("feature-work.go") || tt.HasText("default-work.go") ||
		!tt.HasText("staged-default.go") || !tt.HasText("staged-feature.go") || !tt.HasText("2 files · all changelists") {
		t.Fatalf("Working filter changed the Staged scope: %v", tt.Texts())
	}
	if err := tt.Click("Manage Changelists"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Set Active", "Feature"); err != nil {
		t.Fatal(err)
	}
	if a.Model.Active().Changelists.Active != featureID || a.repo().changelistFilter != featureID {
		t.Fatalf("management menu did not preserve independent selection: active = %q, filter = %q", a.Model.Active().Changelists.Active, a.repo().changelistFilter)
	}

	if err := tt.Click("Commit Message History"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Latest message"); err != nil {
		t.Fatal(err)
	}
	if got := a.Model.Active().Message; got != "Latest message\n\nLatest body" {
		t.Fatalf("message history draft = %q", got)
	}
	for _, label := range []string{"Create Commit", "Commit and Push…"} {
		if control, ok := tt.Access(label); !ok || control.Disabled {
			t.Fatalf("%s stayed disabled with a valid message: %+v", label, control)
		}
	}

	a.Model.Active().Message = ""
	tt.Frame()
	if err := tt.Click("Amend"); err != nil {
		t.Fatal(err)
	}
	if got := a.Model.Active().Message; got != "Previous commit\n\nOriginal body\n" {
		t.Fatalf("Amend message = %q", got)
	}
	if err := tt.Click("Amend Commit"); err != nil {
		t.Fatal(err)
	}
	if a.commitConfirmation == nil || !tt.HasText("Amend last commit?") {
		t.Fatal("Amend did not retain its confirmation")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Show Commit Options"); err != nil {
		t.Fatal(err)
	}
	if !a.settingsOpen || a.settings.page != "Commit" {
		t.Fatalf("Commit Options opened page %q, open = %v", a.settings.page, a.settingsOpen)
	}
}

func TestCommitPanelMessageHistoryDisabledWithoutMessages(t *testing.T) {
	a, _ := commitLayoutWorkspace(t)
	a.Model.Active().Repository.History = nil
	tt := native.NewTester(a.View, 1440, 900)
	history, ok := tt.Access("Commit Message History")
	if !ok || !history.Disabled || !strings.Contains(history.Description, "No commit messages in loaded history") {
		t.Fatalf("empty history state = %+v, present = %v", history, ok)
	}
}

func TestCommitWorkingChangelistFilterStillCommitsEntireIndex(t *testing.T) {
	root := filepath.Join(t.TempDir(), "cross-list")
	ctx := context.Background()
	g := gitcli.New()
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Initialize(ctx, root, "feature/cross-list"); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, output)
		}
		return string(output)
	}
	for _, args := range [][]string{{"config", "user.name", "Vela Test"}, {"config", "user.email", "vela@example.test"}, {"config", "commit.gpgsign", "false"}} {
		git(args...)
	}
	files := map[string]string{
		"default-staged.txt": "default staged\n", "feature-staged.txt": "feature staged\n",
		"default-working.txt": "default working\n", "working-only.txt": "working only\n",
	}
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	repo, err := g.ReadRepository(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	var staged []domain.File
	for _, file := range repo.Working {
		if strings.HasSuffix(file.Path, "-staged.txt") {
			staged = append(staged, file)
		}
	}
	if err := g.UpdateIndex(ctx, repo, true, staged); err != nil {
		t.Fatal(err)
	}
	repo, err = g.ReadRepository(ctx, root)
	if err != nil || len(repo.Staged) != 2 || len(repo.Working) != 2 {
		t.Fatalf("fixture state: staged = %v, working = %v, err = %v", repo.Staged, repo.Working, err)
	}
	indexTree := strings.TrimSpace(git("write-tree"))
	a := New(application.New(), application.DefaultLayout())
	a.Model.Switch(a.installRepository(repo))
	state := &a.Model.Active().Changelists
	featureID, err := state.Create("Feature")
	if err != nil {
		t.Fatal(err)
	}
	if err := state.Move([]string{"feature-staged.txt", "working-only.txt"}, featureID); err != nil {
		t.Fatal(err)
	}
	policy := state.Policy()
	policy.EmptyInactive = "Keep"
	state.SetPolicy(policy)
	a.repo().changelistFilter = featureID
	a.CommitRepository = func(ctx context.Context, snapshot domain.Repository, message string, amend bool, done func(domain.Repository, error, error)) {
		err := g.Commit(ctx, snapshot, message, amend)
		updated, refreshErr := g.ReadRepository(ctx, root)
		done(updated, err, refreshErr)
	}
	tt := native.NewTester(a.View, 1440, 900)
	if tt.HasText("default-working.txt") || !tt.HasText("working-only.txt") || !tt.HasText("2 files · all changelists") {
		t.Fatalf("unexpected filtered view: %v", tt.Texts())
	}
	if err := tt.Click("Commit message"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Commit both staged changelists")
	if err := tt.Click("Create Commit"); err != nil {
		t.Fatal(err)
	}
	committed := a.Model.Active().Repository
	if committed.Head == "" || len(committed.Staged) != 0 || len(committed.Working) != 2 {
		t.Fatalf("post-commit state: HEAD = %q, staged = %v, working = %v, status = %q", committed.Head, committed.Staged, committed.Working, a.status)
	}
	if headTree := strings.TrimSpace(git("rev-parse", "HEAD^{tree}")); headTree != indexTree {
		t.Fatalf("HEAD tree = %q, pre-commit Index tree = %q", headTree, indexTree)
	}
	if currentIndex := strings.TrimSpace(git("write-tree")); currentIndex != indexTree {
		t.Fatalf("post-commit Index tree = %q, want %q", currentIndex, indexTree)
	}
	tree := git("ls-tree", "--name-only", "HEAD")
	if !strings.Contains(tree, "default-staged.txt\n") || !strings.Contains(tree, "feature-staged.txt\n") ||
		strings.Contains(tree, "working-only.txt") || strings.Contains(tree, "default-working.txt") {
		t.Fatalf("commit did not contain exactly both staged lists: %q", tree)
	}
	for _, name := range []string{"default-working.txt", "working-only.txt"} {
		contents, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(contents) != files[name] {
			t.Fatalf("working file %s changed: %q, %v", name, contents, err)
		}
	}
}

func TestCommitPanelAlignmentScreenshots(t *testing.T) {
	dir := os.Getenv("VELA_SCREENSHOTS")
	if dir == "" {
		t.Skip("set VELA_SCREENSHOTS to export PNGs")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		t.Run(map[bool]string{false: "light", true: "dark"}[dark], func(t *testing.T) {
			a, featureID := commitLayoutWorkspace(t)
			a.Layout.Dark = dark
			a.Layout.Appearance.FollowSystem = false
			a.repo().changelistFilter = featureID
			a.Model.Active().Message = "Commit both staged changelists"
			tt := native.NewTester(a.View, 1440, 900)
			theme := map[bool]string{false: "light", true: "dark"}[dark]
			writeScreenshot(t, tt, filepath.Join(dir, "f4-commit-"+theme+".png"))
		})
	}
}
