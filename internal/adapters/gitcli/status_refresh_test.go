package gitcli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"vela/internal/domain"
)

func TestRefreshRepositoryFileListing(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	const (
		removed = "removed 中文.txt"
		renamed = "renamed 中文.txt"
		skipped = "skip-worktree.txt"
		tracked = "文件 name.txt"
	)
	f.write(removed, "removed\n")
	f.write(skipped, "skipped\n")
	f.write("old name.txt", "renamed\n")
	f.write(".gitignore", "ignored.txt\n")
	f.git("add", "--all")
	f.git("commit", "-m", "tracked files")
	previous := f.read()
	f.git("update-index", "--skip-worktree", "--", skipped)
	f.git("mv", "--", "old name.txt", renamed)
	for _, path := range []string{removed, skipped} {
		if err := os.Remove(filepath.Join(f.root, path)); err != nil {
			t.Fatal(err)
		}
	}
	const directory = "untracked directory"
	if err := os.Mkdir(filepath.Join(f.root, directory), 0700); err != nil {
		t.Fatal(err)
	}
	untracked := directory + "/中文 file.txt"
	if runtime.GOOS != "windows" {
		untracked = directory + "/中文 file\nname.txt"
	}
	f.write(untracked, "untracked\n")
	f.write("ignored.txt", "ignored\n")
	blob := f.git("rev-parse", "HEAD:"+tracked)
	var stages strings.Builder
	fmt.Fprintf(&stages, "0 %s\t%s\x00", strings.Repeat("0", len(blob)), tracked)
	for stage := 1; stage <= 3; stage++ {
		fmt.Fprintf(&stages, "100644 %s %d\t%s\x00", blob, stage, tracked)
	}
	ctx := t.Context()
	if out, err := f.g.runInput(ctx, f.root, stages.String(), "update-index", "-z", "--index-info"); err != nil {
		t.Fatalf("install conflict stages: %v: %s", err, out.stderr)
	}

	read := func(args ...string) string {
		t.Helper()
		value, err := f.g.read(ctx, f.root, args...)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	index := read("ls-files", "--stage", "-z")
	paths := nulFields(read("ls-files", "--cached", "--others", "--exclude-standard", "--deduplicate", "-z"))
	deleted := nulFields(read("ls-files", "--deleted", "--deduplicate", "-z"))
	var wantProject []string
	for _, path := range paths {
		if !slices.Contains(deleted, path) {
			wantProject = append(wantProject, path)
		}
	}
	worktree, err := f.g.worktreeVersion(ctx, f.root)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := f.g.RefreshRepository(ctx, previous)
	if err != nil {
		t.Fatal(err)
	}
	if repo.Head != previous.Head || repo.IndexVersion != indexVersion(index) || repo.WorktreeVersion != worktree {
		t.Fatalf("unexpected refresh identities: HEAD %q, index %q, worktree %q", repo.Head, repo.IndexVersion, repo.WorktreeVersion)
	}
	var project []string
	for _, file := range repo.Project {
		project = append(project, file.Path)
	}
	if !slices.Equal(project, wantProject) || !slices.Equal(repo.ProjectDirectories, []string{directory}) {
		t.Fatalf("project paths = %q, want %q, untracked directories = %q", project, wantProject, repo.ProjectDirectories)
	}
	staged, working := filesByPath(repo.Staged), filesByPath(repo.Working)
	if staged[renamed].Status != "R" || staged[renamed].OldPath != "old name.txt" ||
		working[removed].Status != "D" || working[untracked].Status != "?" || working[tracked].Status != "U" ||
		len(repo.Conflicts) != 1 || repo.Conflicts[0].Path != tracked {
		t.Fatalf("staged = %+v, working = %+v, conflicts = %+v", staged, working, repo.Conflicts)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.g.RefreshRepository(canceled, repo); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled refresh = %v", err)
	}
	if f.git("rev-parse", "HEAD") != repo.Head || read("ls-files", "--stage", "-z") != index {
		t.Fatal("refresh changed HEAD or index")
	}
	if version, err := f.g.worktreeVersion(ctx, f.root); err != nil || version != worktree {
		t.Fatalf("refresh changed worktree: version %q, error %v", version, err)
	}
}

func TestReadProjectFileResultObservesExactDestination(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	f.write(".gitignore", "*.local\n")
	if err := os.Mkdir(filepath.Join(f.root, "Project Folder"), 0700); err != nil {
		t.Fatal(err)
	}
	f.write("Project Folder/ignored sibling.local", "unrelated")
	repo := f.read()
	const target = "Project Folder/新 file.local"
	requested := target
	if runtime.GOOS == "windows" {
		requested = "project folder/新 file.local"
	}
	ctx := t.Context()
	op := domain.ProjectFileOperation{Action: domain.CreateProjectFile, Destination: requested}
	if err := (ProjectFiles{Git: f.g}).ExecuteProjectFileOperation(ctx, repo, op); err != nil {
		t.Fatal(err)
	}
	repo, resolved, err := f.g.ReadProjectFileResult(ctx, repo, requested)
	if err != nil {
		t.Fatal(err)
	}
	if resolved != target || !slices.Equal(repo.ProjectDestinations, []string{target}) {
		t.Fatalf("destination = %q, observations = %q", resolved, repo.ProjectDestinations)
	}
	files := filesByPath(repo.Project)
	if files[target].Path != target || files["Project Folder/ignored sibling.local"].Path != "" || files["project folder/新 file.local"].Path != "" {
		t.Fatalf("unexpected Project files: %+v", repo.Project)
	}
	if err := os.Remove(filepath.Join(f.root, filepath.FromSlash(target))); err != nil {
		t.Fatal(err)
	}
	updated, err := f.g.RefreshRepository(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.ProjectDestinations) != 0 || filesByPath(updated.Project)[target].Path != "" {
		t.Fatalf("refresh retained a deleted destination: %+v", updated.Project)
	}
}

func TestStatusFileListingPreservesNULPaths(t *testing.T) {
	t.Parallel()
	const untracked = "untracked 中文\nfile.txt"
	const staged = "staged 中文\tfile\nname.txt"
	entry := "100644 " + strings.Repeat("a", 40) + " 0\t" + staged
	files, err := parseRepositoryFiles("? " + untracked + "\x00H " + entry + "\x00")
	if err != nil || files.index != entry+"\x00" || files.paths != untracked+"\x00"+staged+"\x00" {
		t.Fatalf("file listing = %+v, error %v", files, err)
	}
}

func TestRefreshRepositoryRejectsWritesWithRacyWorktreeVersion(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	const path = "文件 name.txt"
	stable := f.read()
	index := f.git("ls-files", "--stage", "-z")
	f.write(path, "dirty\n")

	refreshDuringEdit := func(previous domain.Repository, content string) domain.Repository {
		t.Helper()
		edited := false
		f.g.openWorktreeFile = func(dir *os.Root, name string) (worktreeContentFile, error) {
			file, err := openWorktreeContent(dir, name)
			if err != nil || name != path {
				return file, err
			}
			return worktreeFileWithReadHook{File: file, beforeRead: func() {
				if !edited {
					f.write(path, content)
					edited = true
				}
			}}, nil
		}
		defer func() { f.g.openWorktreeFile = nil }()
		refreshed, err := f.g.RefreshRepository(t.Context(), previous)
		if err != nil || !edited {
			t.Fatalf("refresh during hashing: edit happened = %t, error = %v", edited, err)
		}
		if refreshed.Head != stable.Head || refreshed.IndexVersion != stable.IndexVersion ||
			!strings.HasPrefix(refreshed.WorktreeVersion, "racy:") || refreshed.WorktreeVersion == previous.WorktreeVersion {
			t.Fatalf("unexpected refresh identities: HEAD %q, index %q, worktree %q", refreshed.Head, refreshed.IndexVersion, refreshed.WorktreeVersion)
		}
		return refreshed
	}
	first := refreshDuringEdit(stable, "edited during the first hash\n")
	const final = "edited again during the second hash\n"
	second := refreshDuringEdit(first, final)

	op := domain.RepositoryOperation{Kind: domain.ResetRevision, Source: stable.Head, Mode: "Hard"}
	if err := f.g.ExecuteRepositoryOperation(t.Context(), second, op); !errors.Is(err, ErrStaleIndex) {
		t.Fatalf("reset with racy worktree version = %v, want %v", err, ErrStaleIndex)
	}
	if f.git("rev-parse", "HEAD") != stable.Head || f.git("ls-files", "--stage", "-z") != index {
		t.Fatal("rejected reset changed HEAD or index")
	}
	data, err := os.ReadFile(filepath.Join(f.root, path))
	if err != nil || string(data) != final {
		t.Fatalf("worktree after rejected reset = %q, error = %v", data, err)
	}
	refreshed, err := f.g.RefreshRepository(t.Context(), second)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.g.verifyWorktree(t.Context(), refreshed); err != nil {
		t.Fatalf("quiet refresh failed worktree verification: %v", err)
	}
}

type worktreeFileWithReadHook struct {
	*os.File
	beforeRead func()
}

func (f worktreeFileWithReadHook) Read(p []byte) (int, error) {
	f.beforeRead()
	return f.File.Read(p)
}

func TestWorktreeVersionChangesWithIdenticalSizeAndMtime(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	const tracked = "文件 name.txt"
	const untracked = "untracked 中文.txt"
	f.git("update-index", "--assume-unchanged", "--", tracked)
	f.write(untracked, "base\n")
	snapshot := f.read()
	for _, path := range []string{tracked, untracked} {
		fullPath := filepath.Join(f.root, path)
		before, err := os.Stat(fullPath)
		if err != nil {
			t.Fatal(err)
		}
		f.write(path, "edit\n")
		if err := os.Chtimes(fullPath, before.ModTime(), before.ModTime()); err != nil {
			t.Fatal(err)
		}
		after, err := os.Stat(fullPath)
		if err != nil || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
			t.Fatalf("%q did not preserve size and mtime: %v, %v", path, after, err)
		}
		refreshed, err := f.g.RefreshRepository(t.Context(), snapshot)
		if err != nil {
			t.Fatal(err)
		}
		if refreshed.Head != snapshot.Head || refreshed.IndexVersion != snapshot.IndexVersion ||
			!slices.Equal(refreshed.Staged, snapshot.Staged) || !slices.Equal(refreshed.Working, snapshot.Working) ||
			refreshed.WorktreeVersion == snapshot.WorktreeVersion {
			t.Fatalf("unexpected refresh after equal-size edit of %q: HEAD %s, index %s, worktree %s",
				path, refreshed.Head, refreshed.IndexVersion, refreshed.WorktreeVersion)
		}
		if err := f.g.verifyWorktree(t.Context(), snapshot); !errors.Is(err, ErrStaleIndex) {
			t.Fatalf("verify stale worktree after editing %q: %v", path, err)
		}
		if err := f.g.verifyWorktree(t.Context(), refreshed); err != nil {
			t.Fatalf("verify refreshed worktree after editing %q: %v", path, err)
		}
		snapshot = refreshed
	}
}

func TestIndexVersionChangesWithIdenticalSizeAndMtime(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	const path = "文件 name.txt"
	f.write(path, "left\n")
	f.git("add", "--", path)
	snapshot := f.read()
	indexPath := filepath.Join(snapshot.GitDir, "index")
	before, err := os.Stat(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	f.write(path, "edit\n")
	f.git("add", "--", path)
	if err := os.Chtimes(indexPath, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(indexPath)
	if err != nil || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("index did not preserve size and mtime: %v, %v", after, err)
	}
	refreshed, err := f.g.RefreshRepository(t.Context(), snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.Head != snapshot.Head || refreshed.IndexVersion == snapshot.IndexVersion {
		t.Fatalf("unexpected refresh after equal-size index edit: HEAD %s, index %s", refreshed.Head, refreshed.IndexVersion)
	}
	if _, _, err := f.g.verifyCheckout(t.Context(), snapshot); !errors.Is(err, ErrStaleIndex) {
		t.Fatalf("verify stale index = %v", err)
	}
	if _, _, err := f.g.verifyCheckout(t.Context(), refreshed); err != nil {
		t.Fatalf("verify refreshed index = %v", err)
	}
}
