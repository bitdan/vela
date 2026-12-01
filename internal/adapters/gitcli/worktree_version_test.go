package gitcli

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

func TestWorktreeFingerprintRacyWindow(t *testing.T) {
	t.Parallel()
	const recent, old = "recent.txt", "old.txt"
	const window = 2 * time.Second
	root := t.TempDir()
	mtime := time.Now().Truncate(window)
	writeWorktreeTestFile(t, root, recent, "base\n", mtime)
	writeWorktreeTestFile(t, root, old, "base\n", mtime.Add(-time.Minute))
	dir, reads, scan := countedWorktreeScan(t, root)
	// Hold every stat field constant, as it would be on a coarse clock.
	scan.stamp = func(_ string, info os.FileInfo) (worktreeFileStamp, error) {
		return worktreeFileStamp{changed: info.ModTime(), device: 1, id: 2, window: window}, nil
	}
	info, err := dir.Lstat(recent)
	if err != nil {
		t.Fatal(err)
	}
	started := info.ModTime().Add(window) // equality is inside the racy window
	paths := recent + "\x00" + old + "\x00"
	first, before := readTestWorktreeFingerprint(t, scan, paths, started, worktreeFingerprint{})
	if reads[recent] != 1 || reads[old] != 0 {
		t.Fatalf("initial content opens = %v", reads)
	}
	writeWorktreeTestFile(t, root, recent, "edit\n", info.ModTime())
	second, after := readTestWorktreeFingerprint(t, scan, paths, started, first)
	if reads[recent] != 2 || reads[old] != 0 || second.metadata != first.metadata || before == after {
		t.Fatalf("same-stat racy edit: reads %v, matching stat %t, matching version %t", reads, second.metadata == first.metadata, before == after)
	}
	settled, later := readTestWorktreeFingerprint(t, scan, paths, started.Add(time.Second), second)
	if later != after || reads[recent] != 3 || reads[old] != 0 {
		t.Fatalf("settling the window: version %s, want %s, reads %v", later, after, reads)
	}
	_, stable := readTestWorktreeFingerprint(t, scan, paths, started.Add(time.Minute), settled)
	if stable != after || reads[recent] != 3 || reads[old] != 0 {
		t.Fatalf("unchanged settled worktree: version %s, want %s, reads %v", stable, after, reads)
	}
}

func TestWorktreeFingerprintFallsBackWithoutTrustedStat(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const name = "old.txt"
	mtime := time.Now().Add(-time.Hour).Truncate(time.Second)
	writeWorktreeTestFile(t, root, name, "base\n", mtime)
	_, reads, scan := countedWorktreeScan(t, root)
	scan.stamp = func(string, os.FileInfo) (worktreeFileStamp, error) { return worktreeFileStamp{}, nil }
	started := time.Now()
	first, before := readTestWorktreeFingerprint(t, scan, name, started, worktreeFingerprint{})
	writeWorktreeTestFile(t, root, name, "edit\n", mtime)
	second, after := readTestWorktreeFingerprint(t, scan, name, started.Add(time.Second), first)
	if second.metadata != first.metadata || before == after || reads[name] != 2 {
		t.Fatalf("same-stat fallback edit: reads %v, matching stat %t, matching version %t", reads, second.metadata == first.metadata, before == after)
	}
}

func TestWorktreeFingerprintOldMtimeUsesChangeMetadata(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const name = "old.txt"
	mtime := time.Now().Add(-time.Hour).Truncate(2 * time.Second)
	writeWorktreeTestFile(t, root, name, "base\n", mtime)
	dir, reads, scan := countedWorktreeScan(t, root)
	info, err := dir.Lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	stamp, err := scan.stamp(name, info)
	if err != nil {
		t.Fatal(err)
	}
	if stamp.window == 0 {
		t.Skipf("test volume did not provide trusted change metadata (%+v)", stamp)
	}
	started := time.Now().Add(time.Minute) // both real stat samples are safely outside the simulated window
	first, before := readTestWorktreeFingerprint(t, scan, name, started, worktreeFingerprint{})
	_, unchanged := readTestWorktreeFingerprint(t, scan, name, started, first)
	if unchanged != before || reads[name] != 0 {
		t.Fatalf("settled file: version %s, want %s, reads %v", unchanged, before, reads)
	}
	writeWorktreeTestFile(t, root, name, "edit\n", info.ModTime())
	afterInfo, err := dir.Lstat(name)
	if err != nil || !sameWorktreeFile(info, afterInfo) {
		t.Fatalf("edit failed to preserve identity, mode, size and mtime: %v, %v", afterInfo, err)
	}
	_, edited := readTestWorktreeFingerprint(t, scan, name, started.Add(time.Second), first)
	if edited == before || reads[name] != 0 {
		t.Fatalf("old-mtime edit: matching version %t, reads %v", edited == before, reads)
	}
}

func TestWorktreeVersionTracksPathAndTypeChanges(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	const tracked = "文件 name.txt"
	trackedPath := filepath.Join(f.root, tracked)
	snapshot := f.read()
	index := f.git("ls-files", "--stage", "-z")
	checkChanged := func(t *testing.T) {
		t.Helper()
		if err := f.g.verifyWorktree(t.Context(), snapshot); !errors.Is(err, ErrStaleIndex) {
			t.Fatalf("changed worktree verification = %v", err)
		}
		var err error
		snapshot.WorktreeVersion, err = f.g.worktreeVersion(t.Context(), f.root)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.g.verifyWorktree(t.Context(), snapshot); err != nil {
			t.Fatalf("unchanged worktree verification = %v", err)
		}
	}
	untracked := "未跟踪 file.txt"
	if runtime.GOOS != "windows" {
		untracked = "未跟踪\nfile.txt"
	}
	f.write(untracked, "untracked\n")
	checkChanged(t)
	if err := os.Rename(filepath.Join(f.root, untracked), filepath.Join(f.root, "renamed file.txt")); err != nil {
		t.Fatal(err)
	}
	checkChanged(t)
	if err := os.Chmod(trackedPath, 0400); err != nil {
		t.Fatal(err)
	}
	checkChanged(t)
	if err := os.Chmod(trackedPath, 0600); err != nil {
		t.Fatal(err)
	}
	checkChanged(t)
	if err := os.Remove(trackedPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(trackedPath, 0700); err != nil {
		t.Fatal(err)
	}
	checkChanged(t)
	if err := os.Remove(trackedPath); err != nil {
		t.Fatal(err)
	}
	checkChanged(t)
	t.Run("symlink", func(t *testing.T) {
		makeWorktreeTestSymlink(t, "renamed file.txt", trackedPath)
		checkChanged(t)
		if err := os.Remove(trackedPath); err != nil {
			t.Fatal(err)
		}
		makeWorktreeTestSymlink(t, "missing file.txt", trackedPath)
		checkChanged(t)
	})
	if f.git("rev-parse", "HEAD") != snapshot.Head || f.git("ls-files", "--stage", "-z") != index {
		t.Fatal("worktree scans changed HEAD or index")
	}
}

func TestWorktreeVersionKeepsGitlinkChanges(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	const path, file = "子模块 dir", "content.txt"
	child := workflowFixture{t: t, root: filepath.Join(f.root, path), g: f.g}
	if err := os.Mkdir(child.root, 0700); err != nil {
		t.Fatal(err)
	}
	child.git("init", "--initial-branch=main")
	child.write(file, "base\n")
	child.git("add", "--", file)
	child.git("-c", "user.name=Vela Test", "-c", "user.email=vela@example.test", "-c", "commit.gpgsign=false", "commit", "-m", "initial")
	f.git("update-index", "--add", "--cacheinfo", "160000,"+child.git("rev-parse", "HEAD")+","+path)
	snapshot := f.read()
	beforeDir, err := os.Stat(child.root)
	if err != nil {
		t.Fatal(err)
	}
	child.write(file, "edit\n")
	afterDir, err := os.Stat(child.root)
	if err != nil || !sameWorktreeFile(beforeDir, afterDir) {
		t.Fatalf("edit unexpectedly changed the gitlink directory stat: %v, %v", afterDir, err)
	}
	if err := f.g.verifyWorktree(t.Context(), snapshot); !errors.Is(err, ErrStaleIndex) {
		t.Fatalf("dirty gitlink verification = %v", err)
	}
}

func TestWorktreeVersionDetectsSymlinkAncestor(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	f.write(".gitignore", "/folder\n/target\n")
	folder := filepath.Join(f.root, "folder")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	f.write("folder/file.txt", "base\n")
	f.git("add", "-f", "--", "folder/file.txt")
	snapshot := f.read()
	leaf := filepath.Join(folder, "file.txt")
	before, err := os.Stat(leaf)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(folder, filepath.Join(f.root, "target")); err != nil {
		t.Fatal(err)
	}
	makeWorktreeTestSymlink(t, "target", folder)
	after, err := os.Stat(leaf)
	if err != nil || !sameWorktreeFile(before, after) {
		t.Fatalf("symlink must lead to the same file: %v, %v", after, err)
	}
	if err := f.g.verifyWorktree(t.Context(), snapshot); !errors.Is(err, ErrStaleIndex) {
		t.Fatalf("verification through a symlink parent = %v", err)
	}
}

func makeWorktreeTestSymlink(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		const privilegeNotHeld = syscall.Errno(1314) // ERROR_PRIVILEGE_NOT_HELD
		if runtime.GOOS == "windows" && errors.Is(err, privilegeNotHeld) {
			t.Skipf("creating symlinks requires Windows privileges: %v", err)
		}
		t.Fatal(err)
	}
}

func writeWorktreeTestFile(t *testing.T, root, name, content string, modified time.Time) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
}

func countedWorktreeScan(t *testing.T, root string) (*os.Root, map[string]int, worktreeScan) {
	t.Helper()
	dir, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dir.Close() })
	stamp, closeStampReader := newWorktreeStampReader(dir)
	t.Cleanup(closeStampReader)
	reads := make(map[string]int)
	return dir, reads, worktreeScan{dir: dir, stamp: stamp, open: func(name string) (worktreeContentFile, error) {
		reads[name]++
		return openWorktreeContent(dir, name)
	}}
}

func readTestWorktreeFingerprint(t *testing.T, scan worktreeScan, paths string, started time.Time, previous worktreeFingerprint) (worktreeFingerprint, string) {
	t.Helper()
	fingerprint, version, err := scan.fingerprint(t.Context(), paths, "", started, previous)
	if err != nil {
		t.Fatal(err)
	}
	return fingerprint, version
}
