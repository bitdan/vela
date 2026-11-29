package gitcli

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"vela/internal/domain"
)

func TestInteractiveRebaseEditAmendAndPauseAgain(t *testing.T) {
	t.Parallel()
	f, ids := interactiveRebaseFixture(t, 2)
	ctx := context.Background()
	steps := []domain.InteractiveRebaseStep{{Commit: ids[1], Action: "Edit"}, {Commit: ids[2], Action: "Edit"}}
	if err := interactiveRebaseOperation(t, f, ids[1:], steps); err != nil {
		t.Fatal(err)
	}
	paused := assertNativeEditStop(t, f, ids[1])
	path := "file 1 中文.txt"
	f.write(path, "edited\n")
	state := f.git("status", "--porcelain=v1", "-z")
	if state == "" {
		t.Fatal("expected a dirty tracked file")
	}
	if _, err := f.g.runInputWithEnv(ctx, f.root, "", []string{"GIT_EDITOR=false"}, "rebase", "--continue"); err == nil {
		t.Fatal("native Continue accepted unstaged tracked changes")
	}
	if err := f.g.ExecuteRepositoryOperation(ctx, paused, domain.RepositoryOperation{Kind: domain.ContinueRebase}); err == nil || !strings.Contains(err.Error(), "Commit or shelve changes before continuing") {
		t.Fatalf("dirty Continue: %v", err)
	}
	if f.git("status", "--porcelain=v1", "-z") != state || f.git("rev-parse", "HEAD") != paused.Head {
		t.Fatal("rejected Continue changed HEAD, Index or worktree")
	}
	f.git("add", "--", path)
	staged := f.read()
	if err := f.g.ExecuteRepositoryOperation(ctx, staged, domain.RepositoryOperation{Kind: domain.ContinueRebase}); err == nil || err.Error() != domain.RebaseEditContinueReason {
		t.Fatalf("staged Continue: %v", err)
	}
	if _, err := f.g.runInputWithEnv(ctx, f.root, "", []string{"GIT_EDITOR=false"}, "rebase", "--continue"); err == nil {
		t.Fatal("native Continue did not invoke the failing editor with staged changes")
	}
	if err := f.g.Commit(ctx, f.read(), "amended first", true); err != nil {
		t.Fatal(err)
	}
	amended := f.read()
	if amended.Head == paused.Head || f.git("show", "HEAD:"+path) != "edited" {
		t.Fatal("Amend did not replace the stopped commit")
	}
	if err := f.g.ExecuteRepositoryOperation(ctx, amended, domain.RepositoryOperation{Kind: domain.SplitRebaseCommit}); err == nil || err.Error() != domain.RebaseEditChangedReason {
		t.Fatalf("changed-HEAD Split: %v", err)
	}
	// Native Continue must advance with a failing editor after an Amend.
	if out, err := f.g.runInputWithEnv(ctx, f.root, "", []string{"GIT_EDITOR=false"}, "rebase", "--continue"); err != nil {
		t.Fatalf("native Continue invoked an editor after Amend: %v, %s", err, out.stderr)
	}
	second := assertNativeEditStop(t, f, ids[2])
	if second.Head == second.Rebase.Stopped {
		t.Fatal("second Edit must replay onto the amended first commit")
	}
	const shelvedPath = "file 2 中文.txt"
	f.write(shelvedPath, "shelve this change\n")
	if err := f.g.ExecuteRepositoryOperation(ctx, f.read(), domain.RepositoryOperation{Kind: domain.SaveShelf, Message: "Edit changes", Paths: []string{shelvedPath}}); err != nil {
		t.Fatal(err)
	}
	shelved := f.read()
	if !shelved.Rebase.Editing() || len(shelved.Working) != 0 || len(shelved.Staged) != 0 || len(shelved.Shelf) != 1 || shelved.Head != second.Head {
		t.Fatal("manual Shelf did not clean the Edit worktree and preserve its state")
	}
	if err := f.g.ExecuteRepositoryOperation(ctx, shelved, domain.RepositoryOperation{Kind: domain.ContinueRebase}); err != nil {
		t.Fatal(err)
	}
	if final := f.read(); final.Rebase.Active() || final.Head != second.Head || final.CurrentBranch != "feature" || f.git("status", "--porcelain=v1") != "" {
		t.Fatalf("Continue did not finish the native sequence: %+v", final.Rebase)
	}
}

func assertNativeEditStop(t *testing.T, f *workflowFixture, original string) domain.Repository {
	t.Helper()
	repo := f.read()
	meta := filepath.Join(repo.GitDir, "rebase-merge")
	for file, expected := range map[string]string{"stopped-sha": original, "amend": repo.Head} {
		data, err := os.ReadFile(filepath.Join(meta, file))
		if err != nil || strings.TrimSpace(string(data)) != expected {
			t.Fatalf("%s = %q, %v; want %s", file, data, err, expected)
		}
	}
	done, err := os.ReadFile(filepath.Join(meta, "done"))
	if last := strings.Split(strings.TrimSpace(string(done)), "\n"); err != nil || !strings.HasPrefix(last[len(last)-1], "edit "+original[:8]) {
		t.Fatalf("done does not end in Edit %s: %q, %v", original, done, err)
	}
	if !repo.Rebase.Editing() || repo.Rebase.Stopped != original || repo.Rebase.EditHead != repo.Head || len(repo.Staged) != 0 || len(repo.Working) != 0 || f.git("write-tree") != f.git("rev-parse", "HEAD^{tree}") {
		t.Fatalf("Edit did not pause cleanly: %+v; staged=%v working=%v", repo.Rebase, repo.Staged, repo.Working)
	}
	return repo
}

func TestInteractiveRebaseSplitCommit(t *testing.T) {
	for _, mode := range []string{"continue", "abort", "root", "abort-before-commit", "root-crlf-abort"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			f, _ := interactiveRebaseFixture(t, 0)
			ctx := context.Background()
			const first = "文件 name.txt"
			second := "split two 中文.txt"
			if runtime.GOOS != "windows" {
				second = "split two\n中文.txt"
			}
			eol := "\n"
			if mode == "root-crlf-abort" {
				f.git("config", "core.autocrlf", "true")
				eol = "\r\n"
			}
			f.write(first, "part one"+eol)
			f.write(second, "part two"+eol)
			f.git("add", ".")
			root := mode == "root" || mode == "root-crlf-abort"
			if root {
				f.git("commit", "--amend", "-m", "original message", "-m", "body")
			} else {
				f.git("commit", "-m", "original message", "-m", "body")
			}
			original := f.read()
			originalTree := f.git("write-tree")
			if err := interactiveRebaseOperation(t, f, []string{original.Head}, []domain.InteractiveRebaseStep{{Commit: original.Head, Action: domain.RebaseEdit}}); err != nil {
				t.Fatal(err)
			}
			paused := assertNativeEditStop(t, f, original.Head)
			if paused.HeadIsRoot != root || paused.HeadMessage != "original message\n\nbody\n" {
				t.Fatalf("unexpected stopped commit details: root=%v message=%q", paused.HeadIsRoot, paused.HeadMessage)
			}
			split := domain.RepositoryOperation{Kind: domain.SplitRebaseCommit}
			f.write(first, "dirty\n")
			if err := f.g.ExecuteRepositoryOperation(ctx, paused, split); err == nil || err.Error() != domain.RebaseEditSplitDirtyReason {
				t.Fatalf("Split accepted a changed worktree: %v", err)
			}
			if f.git("rev-parse", "HEAD") != paused.Head || f.git("write-tree") != originalTree {
				t.Fatal("rejected Split changed HEAD or Index")
			}
			f.write(first, "part one"+eol)
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			if err := f.g.ExecuteRepositoryOperation(canceled, paused, split); err == nil || f.git("rev-parse", "HEAD") != paused.Head || f.git("write-tree") != originalTree {
				t.Fatalf("canceled Split changed state: %v", err)
			}
			if err := f.g.ExecuteRepositoryOperation(ctx, paused, split); err != nil {
				t.Fatal(err)
			}
			wantHead := paused.Head
			if root {
				if f.git("ls-files", "--stage", "-z") != "" {
					t.Fatal("root Split did not empty the Index")
				}
			} else {
				wantHead = f.git("rev-parse", paused.Head+"^1")
				wantIndex := f.git("rev-parse", wantHead+"^{tree}")
				if f.git("write-tree") != wantIndex {
					t.Fatal("Split did not reset the Index to the parent tree")
				}
			}
			if f.git("rev-parse", "HEAD") != wantHead || !f.read().Rebase.Editing() {
				t.Fatal("Split moved HEAD incorrectly or ended the Rebase")
			}
			for path, want := range map[string]string{first: "part one" + eol, second: "part two" + eol} {
				if data, err := os.ReadFile(filepath.Join(f.root, path)); err != nil || string(data) != want {
					t.Fatalf("Split changed worktree file %s: %q, %v", path, data, err)
				}
			}
			if mode == "abort-before-commit" || mode == "root-crlf-abort" {
				f.write("unrelated.txt", "keep\n")
				f.write(second, "new untracked contents\n")
				if err := f.g.ExecuteRepositoryOperation(ctx, f.read(), domain.RepositoryOperation{Kind: domain.AbortRebase}); err == nil || !strings.Contains(err.Error(), "move untracked") || f.git("rev-parse", "HEAD") != wantHead {
					t.Fatalf("Abort did not protect the edited untracked file: %v", err)
				}
				f.write(second, "part two"+eol)
				if err := f.g.ExecuteRepositoryOperation(ctx, f.read(), domain.RepositoryOperation{Kind: domain.AbortRebase}); err != nil {
					t.Fatal(err)
				}
				if f.read().Rebase.Active() || f.git("rev-parse", "HEAD") != original.Head || f.git("write-tree") != originalTree || f.git("status", "--porcelain=v1") != "?? unrelated.txt" {
					t.Fatal("Abort did not restore the original state and preserve unrelated files")
				}
				return
			}
			if mode == "continue" {
				partial := f.read()
				patch, err := f.g.ReadPatch(ctx, partial, "working", first)
				if err != nil || len(patch.Hunks) != 1 {
					t.Fatalf("manual Hunk preview during Edit: %v", err)
				}
				if err := f.g.ExecuteRepositoryOperation(ctx, partial, domain.RepositoryOperation{Kind: domain.StageHunk, Path: first, PatchVersion: patch.Version}); err != nil {
					t.Fatal(err)
				}
			} else {
				stageRebaseSplitPath(t, f, first)
			}
			if err := f.g.Commit(ctx, f.read(), paused.HeadMessage, root); err != nil {
				t.Fatal(err)
			}
			stageRebaseSplitPath(t, f, second)
			if err := f.g.Commit(ctx, f.read(), "second part", false); err != nil {
				t.Fatal(err)
			}
			created := f.read()
			kind := domain.ContinueRebase
			if mode == "abort" {
				kind = domain.AbortRebase
			}
			if err := f.g.ExecuteRepositoryOperation(ctx, created, domain.RepositoryOperation{Kind: kind}); err != nil {
				t.Fatal(err)
			}
			final := f.read()
			wantHead = created.Head
			if mode == "abort" {
				wantHead = original.Head
			} else if f.git("log", "-2", "--format=%s") != "second part\noriginal message" || f.git("ls-tree", "--name-only", "HEAD~1", "--", second) != "" {
				t.Fatal("the replaced commit was not split into two separate trees")
			}
			if root && f.git("rev-list", "--count", "HEAD") != "2" {
				t.Fatal("root Split did not replace the root with two commits")
			}
			if final.Head != wantHead || final.Rebase.Active() || final.CurrentBranch != "feature" || f.git("write-tree") != originalTree || f.git("status", "--porcelain=v1") != "" {
				t.Fatalf("recovery produced an unexpected HEAD, Index or worktree: %+v", final.Rebase)
			}
		})
	}
}

func stageRebaseSplitPath(t *testing.T, f *workflowFixture, path string) {
	t.Helper()
	repo := f.read()
	for _, file := range repo.Working {
		if file.Path == path {
			if err := f.g.UpdateIndex(context.Background(), repo, true, []domain.File{file}); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("%q is missing from the working changes: %v", path, repo.Working)
}

func TestInteractiveRebaseEditThenConflict(t *testing.T) {
	t.Parallel()
	f, _ := interactiveRebaseFixture(t, 0)
	ctx := context.Background()
	const path = "文件 name.txt"
	f.write(path, "first line\n")
	f.git("commit", "-am", "edit me")
	first := f.git("rev-parse", "HEAD")
	f.write(path, "descendant line\n")
	f.git("commit", "-am", "later commit")
	later := f.git("rev-parse", "HEAD")
	if err := interactiveRebaseOperation(t, f, []string{first}, []domain.InteractiveRebaseStep{{Commit: first, Action: domain.RebaseEdit}}); err != nil {
		t.Fatal(err)
	}
	paused := assertNativeEditStop(t, f, first)
	for _, kind := range []domain.RepositoryOperationKind{domain.CheckoutRevision, domain.StartMerge, domain.PullBranch, domain.UpdateTrackedBranch, domain.StartRebase, domain.ResetRevision, domain.PushBranch} {
		want := domain.RebaseEditOperationReason
		if kind == domain.PushBranch {
			want = domain.RebaseEditPushReason
		}
		err := f.g.ExecuteRepositoryOperation(ctx, paused, domain.RepositoryOperation{Kind: kind, Branch: "feature", Source: first})
		if err == nil || err.Error() != want {
			t.Fatalf("operation %d at Edit: %v; want %s", kind, err, want)
		}
	}
	f.write(path, "amended line\n")
	f.git("add", "--", path)
	if err := f.g.Commit(ctx, f.read(), "amended message", true); err != nil {
		t.Fatal(err)
	}
	cont := domain.RepositoryOperation{Kind: domain.ContinueRebase}
	if err := f.g.ExecuteRepositoryOperation(ctx, f.read(), cont); err == nil {
		t.Fatal("later step did not conflict")
	}
	conflict := f.read()
	if !conflict.Rebase.Active() || conflict.Rebase.Editing() || conflict.Rebase.Stopped != later || len(conflict.Conflicts) != 1 {
		t.Fatalf("later conflict was classified as Edit: %+v, %v", conflict.Rebase, conflict.Conflicts)
	}
	f.write(path, "resolved line\n")
	f.git("add", "--", path)
	if err := f.g.ExecuteRepositoryOperation(ctx, f.read(), cont); err != nil {
		t.Fatal(err)
	}
	if f.read().Rebase.Active() || f.git("log", "-2", "--format=%s") != "later commit\namended message" || f.git("show", "HEAD:"+path) != "resolved line" || f.git("status", "--porcelain=v1") != "" {
		t.Fatal("Continue did not finish the resolved descendant")
	}
}

func TestInteractiveRebaseEditThenSquashKeepsAmendedMessage(t *testing.T) {
	t.Parallel()
	f, ids := interactiveRebaseFixture(t, 2)
	steps := []domain.InteractiveRebaseStep{{Commit: ids[1], Action: domain.RebaseEdit}, {Commit: ids[2], Action: domain.RebaseSquash}}
	if err := interactiveRebaseOperation(t, f, ids[1:], steps); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := f.g.Commit(ctx, assertNativeEditStop(t, f, ids[1]), "keep amended message", true); err != nil {
		t.Fatal(err)
	}
	if err := f.g.ExecuteRepositoryOperation(ctx, f.read(), domain.RepositoryOperation{Kind: domain.ContinueRebase}); err != nil {
		t.Fatal(err)
	}
	if message := f.git("log", "-1", "--format=%B"); message != "keep amended message\n\ncommit 2" || f.read().Rebase.Active() {
		t.Fatalf("Squash did not use the amended commit: %q", message)
	}
}
