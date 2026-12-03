package ui

import (
	"context"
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

const diffTabEntryPath = "中文 hunks.txt"
const diffTabEntryCommit = "Change two thousand lines"

func diffTabLargeTexts() (string, string) {
	var before, after strings.Builder
	for line := range 2_000 * 8 {
		unchanged := fmt.Sprintf("%05d context\n", line)
		before.WriteString(unchanged)
		if line%8 == 4 {
			fmt.Fprintf(&after, "%05d changed\n", line)
		} else {
			after.WriteString(unchanged)
		}
	}
	return before.String(), after.String()
}

func newDiffTabEntryRepository(t *testing.T) (*gitcli.Executor, domain.Repository) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(root, "missing-git-config"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := gitcli.New()
	if _, err := git.Initialize(t.Context(), root, "main"); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=Vela Test", "-c", "user.email=vela@example.test", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, diffTabEntryPath), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before, after := diffTabLargeTexts()
	write(before)
	run("add", "--", diffTabEntryPath)
	run("commit", "-m", "Diff tab baseline")
	run("branch", "baseline")
	write(after)
	run("add", "--", diffTabEntryPath)
	run("commit", "-m", diffTabEntryCommit)
	run("tag", "compared-tip")
	write(before)
	repo, err := git.ReadRepository(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	return git, repo
}

func waitDiffTabText(t *testing.T, tt *native.Tester, want string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !tt.HasText(want) {
		if time.Now().After(deadline) {
			t.Fatalf("Diff did not show %q", want)
		}
		if tt.FramePending() {
			tt.Frame()
		} else {
			time.Sleep(time.Millisecond)
		}
	}
}

func assertDiffTabNavigation(t *testing.T, tt *native.Tester, disabled bool) {
	t.Helper()
	for _, label := range []string{"Previous difference", "Next difference"} {
		assertDiffTabButton(t, tt, label, disabled)
	}
}

func assertDiffTabButton(t *testing.T, tt *native.Tester, label string, disabled bool) {
	t.Helper()
	button, ok := tt.Access(label)
	if !ok || button.Disabled != disabled {
		t.Fatalf("%s: present=%t, disabled=%t, want disabled=%t", label, ok, button.Disabled, disabled)
	}
	if disabled && button.Description != "Wait for the Diff comparison to finish" {
		t.Fatalf("%s: wrong comparison reason %q", label, button.Description)
	}
}

func assertDiffTabComparing(t *testing.T, tt *native.Tester) {
	t.Helper()
	if !tt.HasText("Comparing…") {
		t.Fatal("first Diff frame did not show background comparison")
	}
	assertDiffTabNavigation(t, tt, true)
}

func assertDiffTabReady(t *testing.T, tt *native.Tester) {
	t.Helper()
	waitDiffTabText(t, tt, "2000 differences")
	assertDiffTabNavigation(t, tt, false)
}

func clickDiffTabControl(t *testing.T, tt *native.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

func chooseDiffTabMenu(t *testing.T, tt *native.Tester, label string, item ...string) {
	t.Helper()
	if err := tt.RightClick(label); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(item...); err != nil {
		t.Fatal(err)
	}
}

func TestLargeDiffTabEntryPoints(t *testing.T) {
	git, repo := newDiffTabEntryRepository(t)
	newWorkspace := func() *Workspace {
		a := New(application.NewWorkspace(), application.DefaultLayout())
		a.Model.Switch(a.installRepository(repo))
		a.ReadRepositoryFile = func(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
			resolved, err := git.ReadFile(ctx, root, source, file)
			done(resolved, err)
		}
		return a
	}
	assertOpen := func(t *testing.T, a *Workspace, source string) {
		t.Helper()
		entry := a.activeDocument()
		if entry == nil || entry.diff == nil || a.repo().preview != nil {
			t.Fatalf("%s Diff did not open in an editor tab", source)
		}
		if entry.path != diffTabEntryPath || entry.source != source {
			t.Fatalf("opened %s for %q, want %s for %q", entry.source, entry.path, source, diffTabEntryPath)
		}
	}
	t.Run("ShowDiffInNewTab", func(t *testing.T) {
		for _, theme := range []string{"dark", "light"} {
			t.Run(theme, func(t *testing.T) {
				a := newWorkspace()
				a.Layout.Dark = theme == "dark"
				a.ReadRepositoryPatch = func(ctx context.Context, repo domain.Repository, source, path string, done func(domain.PatchDocument, error)) {
					doc, err := git.ReadPatch(ctx, repo, source, path)
					done(doc, err)
				}
				a.OperateRepository = func(context.Context, domain.Repository, domain.RepositoryOperation, func(domain.Repository, error, error)) {
					t.Fatal("Diff navigation must not write to the repository")
				}
				tt := native.NewTester(a.View, 1440, 900)
				chooseDiffTabMenu(t, tt, diffTabEntryPath, "Show Diff in a New Tab")
				assertOpen(t, a, "working")
				assertDiffTabComparing(t, tt)
				if dir := os.Getenv("VELA_SCREENSHOTS"); dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
					if got := tt.Image().Bounds(); got.Dx() != 1440 || got.Dy() != 900 {
						t.Fatalf("unexpected screenshot bounds: %v", got)
					}
					writeScreenshot(t, tt, filepath.Join(dir, "diff-tab-comparing-"+theme+".png"))
				}
				for _, label := range []string{commandLabel(stageHunk), commandLabel(discardHunk)} {
					assertDiffTabButton(t, tt, label, true)
				}
				target := commandTarget{source: "working", file: repo.Working[0]}
				if reason := a.disabledFor(stageHunk, target); reason != "Wait for the Diff comparison to finish" {
					t.Fatalf("the command shared with the working file menu had reason %q", reason)
				}
				assertDiffTabReady(t, tt)
				for _, label := range []string{commandLabel(stageHunk), commandLabel(discardHunk)} {
					assertDiffTabButton(t, tt, label, false)
				}
				clickDiffTabControl(t, tt, "Previous difference")
				tt.Key(0, native.KeyTab)
				if !tt.Focused("Next difference") {
					t.Fatal("Tab did not move focus to the next-difference button")
				}
				tt.Key(0, native.KeySpace)
				if i, inside := a.activeDocument().diff.CurrentHunk(); i != 1 || !inside {
					t.Fatalf("keyboard navigation did not reach the second hunk: %d, inside=%t", i, inside)
				}
			})
		}
	})
	t.Run("KeepWorkingDiff", func(t *testing.T) {
		a := newWorkspace()
		tt := native.NewTester(a.View, 1440, 900)
		clickDiffTabControl(t, tt, diffTabEntryPath)
		clickDiffTabControl(t, tt, "Keep Diff in New Tab")
		assertOpen(t, a, "working")
		assertDiffTabComparing(t, tt)
		assertDiffTabReady(t, tt)
	})
	t.Run("HistoricalLogFile", func(t *testing.T) {
		a := newWorkspace()
		tt := native.NewTester(a.View, 1440, 900)
		clickDiffTabControl(t, tt, diffTabEntryCommit)
		chooseDiffTabMenu(t, tt, "Historical "+diffTabEntryPath, "Show Diff in a New Tab")
		assertOpen(t, a, repo.Head)
		assertDiffTabComparing(t, tt)
		assertDiffTabReady(t, tt)
	})
	t.Run("FileHistory", func(t *testing.T) {
		a := newWorkspace()
		a.ReadRepositoryFileHistory = func(ctx context.Context, root, revision, path string, offset, limit int, done func(domain.FileHistoryPage, error)) {
			page, err := git.ReadFileHistory(ctx, root, revision, path, offset, limit)
			done(page, err)
		}
		a.run(fileHistory, commandTarget{source: "project", file: domain.File{Path: diffTabEntryPath}})
		tt := native.NewTester(a.View, 1440, 900)
		clickDiffTabControl(t, tt, diffTabEntryCommit)
		clickDiffTabControl(t, tt, "Show Historical Diff")
		clickDiffTabControl(t, tt, "Keep Diff in New Tab")
		assertOpen(t, a, repo.Head)
		assertDiffTabComparing(t, tt)
		assertDiffTabReady(t, tt)
	})
	t.Run("BranchChangeTree", func(t *testing.T) {
		a := newWorkspace()
		a.ReadRepositoryBranchPair = func(ctx context.Context, repo domain.Repository, first, second string, includeFiles bool, done func(domain.RevisionComparison, error)) {
			revisions, err := git.ReadBranchPairComparison(ctx, repo, first, second, includeFiles)
			done(revisions, err)
		}
		a.run(showBranchFilesDiff, commandTarget{branchPair: branchPair{root: repo.Root, firstRef: "refs/heads/baseline", secondRef: "refs/heads/main"}})
		tt := native.NewTester(a.View, 1440, 900)
		clickDiffTabControl(t, tt, "Branch File change "+diffTabEntryPath)
		if !tt.Focused("Branch File changes") {
			t.Fatal("changed-file selection did not focus its tree")
		}
		tt.Key(0, native.KeyEnter)
		source := (domain.RevisionComparison{Left: repo.Refs["refs/heads/baseline"], Right: repo.Head}).Source()
		assertOpen(t, a, source)
		assertDiffTabComparing(t, tt)
		assertDiffTabReady(t, tt)
	})
	t.Run("WorkingTreeComparison", func(t *testing.T) {
		a := newWorkspace()
		a.ReadRepositoryComparison = func(ctx context.Context, repo domain.Repository, ref, mode string, done func(domain.RevisionComparison, error)) {
			revisions, err := git.ReadBranchComparison(ctx, repo, ref, mode == "working")
			done(revisions, err)
		}
		a.run(branchDiff, commandTarget{source: "main"})
		tt := native.NewTester(a.View, 1440, 900)
		chooseDiffTabMenu(t, tt, "Working Tree change "+diffTabEntryPath, "Show Diff")
		source := (domain.RevisionComparison{Left: repo.Head, WorktreeVersion: repo.WorktreeVersion}).Source()
		assertOpen(t, a, source)
		assertDiffTabComparing(t, tt)
		assertDiffTabReady(t, tt)
	})
	for _, grouped := range []bool{false, true} {
		name := "ComparisonCommitFileList"
		if grouped {
			name = "ComparisonCommitFileGroup"
		}
		t.Run(name, func(t *testing.T) {
			a := newWorkspace()
			a.ReadRepositoryComparison = func(ctx context.Context, repo domain.Repository, ref, _ string, done func(domain.RevisionComparison, error)) {
				revisions, err := git.ReadMissingBranchComparison(ctx, repo, ref)
				done(revisions, err)
			}
			a.ReadRepositoryComparisonCommits = func(ctx context.Context, root string, revisions domain.RevisionComparison, offset, limit int, done func(domain.CommitLogPage, error)) {
				page, err := git.ReadComparisonCommits(ctx, root, revisions, offset, limit)
				done(page, err)
			}
			a.ReadRepositoryRevisionChanges = func(ctx context.Context, root, revision string, parent int, done func([]domain.File, error)) {
				files, err := git.ReadRevisionChanges(ctx, root, revision, parent)
				done(files, err)
			}
			if grouped {
				a.ReadRepositoryComparisonChanges = func(ctx context.Context, root string, revisions domain.RevisionComparison, ids []string, done func([]domain.ComparisonChangeGroup, error)) {
					groups, err := git.ReadComparisonChanges(ctx, root, revisions, ids)
					done(groups, err)
				}
			}
			a.run(compareCurrentBranch, commandTarget{source: "baseline"})
			tt := native.NewTester(a.View, 1440, 900)
			chooseDiffTabMenu(t, tt, "Comparison file main "+diffTabEntryPath, "Show Diff")
			source := (domain.RevisionComparison{Left: repo.Refs["refs/heads/baseline"], Right: repo.Head}).Source()
			assertOpen(t, a, source)
			assertDiffTabComparing(t, tt)
			assertDiffTabReady(t, tt)
		})
	}
	t.Run("CompareWithTag", func(t *testing.T) {
		a := newWorkspace()
		a.run(openCode, commandTarget{source: "project", file: domain.File{Path: diffTabEntryPath}})
		tt := native.NewTester(a.View, 1440, 900)
		chooseDiffTabMenu(t, tt, "Source editor", "Git", commandLabel(compareBranch))
		if !tt.Focused("Reference choices") {
			t.Fatal("reference picker did not take keyboard focus")
		}
		tt.Type("compared-tip")
		tt.Key(0, native.KeyDown)
		tt.Key(0, native.KeyEnter)
		assertOpen(t, a, "local:"+repo.Refs["refs/tags/compared-tip"])
		assertDiffTabComparing(t, tt)
		assertDiffTabReady(t, tt)
	})
	t.Run("ReopenClosedDiffTab", func(t *testing.T) {
		a := newWorkspace()
		file := repo.Working[0]
		a.openCode("scratch", domain.File{Path: "reopen-host.txt"})
		// Close the Diff before its first mount so reopening must compare it.
		a.run(openDiff, commandTarget{source: "working", file: file})
		assertOpen(t, a, "working")
		a.run(closeTab, commandTarget{tabID: a.activeDocument().id})
		tt := native.NewTester(a.View, 1440, 900)
		chooseDiffTabMenu(t, tt, "reopen-host.txt", "Reopen Closed Tab")
		assertOpen(t, a, "working")
		assertDiffTabComparing(t, tt)
		assertDiffTabReady(t, tt)
	})
}

func TestLargeShelfDiffTabComparison(t *testing.T) {
	git, repo := newDiffTabEntryRepository(t)
	const title = "Shelve large Diff"
	operation := domain.RepositoryOperation{Kind: domain.SaveShelf, Message: title, Paths: []string{diffTabEntryPath}}
	if err := git.ExecuteRepositoryOperation(t.Context(), repo, operation); err != nil {
		t.Fatal(err)
	}
	repo, err := git.ReadRepository(t.Context(), repo.Root)
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.Shelf) != 1 || len(repo.Shelf[0].Files) != 1 || len(repo.Working) != 0 {
		t.Fatal("shelf fixture did not publish its one file and clear the working change")
	}
	a := New(application.NewWorkspace(), application.DefaultLayout())
	a.Model.Switch(a.installRepository(repo))
	a.ReadRepositoryFile = func(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
		resolved, err := git.ReadFile(ctx, root, source, file)
		done(resolved, err)
	}
	tt := native.NewTester(a.View, 1440, 900)
	clickDiffTabControl(t, tt, "Shelf")
	clickDiffTabControl(t, tt, "Expand "+title)
	chooseDiffTabMenu(t, tt, diffTabEntryPath, "Show Diff in a New Tab")
	entry := a.activeDocument()
	if entry == nil || entry.diff == nil || entry.path != diffTabEntryPath || entry.source != "shelf:"+repo.Shelf[0].ID || a.repo().preview != nil {
		t.Fatalf("shelved file did not open in its own Diff tab: %s", a.status)
	}
	assertDiffTabComparing(t, tt)
	assertDiffTabReady(t, tt)
}

func TestLargeLineHistoryDiffComparison(t *testing.T) {
	git, repo := newDiffTabEntryRepository(t)
	// Line History requires the selected Project buffer and disk to match HEAD.
	_, after := diffTabLargeTexts()
	if err := os.WriteFile(filepath.Join(repo.Root, diffTabEntryPath), []byte(after), 0600); err != nil {
		t.Fatal(err)
	}
	repo, err := git.ReadRepository(t.Context(), repo.Root)
	if err != nil {
		t.Fatal(err)
	}
	a := New(application.NewWorkspace(), application.DefaultLayout())
	a.Model.Switch(a.installRepository(repo))
	a.ReadRepositoryFile = func(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
		resolved, err := git.ReadFile(ctx, root, source, file)
		done(resolved, err)
	}
	a.ReadLineHistory = func(ctx context.Context, repo domain.Repository, query domain.LineHistoryQuery, done func(domain.LineHistoryPage, error)) {
		page, err := git.ReadLineHistory(ctx, repo, query)
		done(page, err)
	}
	a.run(openCode, commandTarget{source: "project", file: domain.File{Path: diffTabEntryPath}})
	tt := native.NewTester(a.View, 1440, 900)
	clickDiffTabControl(t, tt, "Source editor")
	tt.Key(native.Cmd, native.KeyA)
	chooseDiffTabMenu(t, tt, "Source editor", "Git", "Show History for Selection…")
	if _, ok := tt.Find("Line History Diff"); !ok {
		t.Fatalf("history for selection did not render the range's Diff: %v", tt.Texts())
	}
	assertDiffTabComparing(t, tt)
	assertDiffTabReady(t, tt)
}
