package gitcli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"vela/internal/application"
	"vela/internal/domain"
)

func TestFileRefComparisonFixedObjectAndMissingFile(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	f.write("empty.txt", "")
	f.git("add", "empty.txt")
	f.git("commit", "-m", "track empty file")
	f.git("tag", "-a", "release", "-m", "annotated tag")
	f.write("local only.txt", "untracked\n")
	if err := os.Remove(filepath.Join(f.root, "empty.txt")); err != nil {
		t.Fatal(err)
	}
	repo := f.read()
	ctx := context.Background()
	for _, oid := range []string{repo.Head, repo.Refs["refs/tags/release"]} {
		source := "local:" + oid
		file, err := f.g.ReadFile(ctx, repo.Root, source, domain.File{Path: "文件 name.txt"})
		if err != nil || file.Old != "base\n" || file.New != file.Old {
			t.Fatalf("unchanged file at %s: %+v, %v", oid, file, err)
		}
		if _, err := f.g.ReadFile(ctx, repo.Root, source, domain.File{Path: "local only.txt"}); !errors.Is(err, application.ErrFileNotInRevision) {
			t.Fatalf("missing file at %s: %v", oid, err)
		}
		deleted, err := f.g.ReadFile(ctx, repo.Root, source, domain.File{Path: "empty.txt"})
		if err != nil || deleted.Status != "D" {
			t.Fatalf("a deleted empty file is still a change: %+v, %v", deleted, err)
		}
	}
	if _, err := f.g.ReadFile(ctx, repo.Root, "local:release", domain.File{Path: "文件 name.txt"}); err == nil || errors.Is(err, application.ErrFileNotInRevision) {
		t.Fatalf("mutable revision should be rejected independently of file absence: %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.g.ReadFile(canceled, repo.Root, "local:"+repo.Head, domain.File{Path: "文件 name.txt"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled read: %v", err)
	}
	if after := f.read(); after.Head != repo.Head || after.IndexVersion != repo.IndexVersion || after.WorktreeVersion != repo.WorktreeVersion {
		t.Fatal("file comparison changed the checkout")
	}
}

func TestFileRefComparisonLiteralNewlinePath(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	f.git("config", "core.protectNTFS", "false")
	blob := f.git("rev-parse", "HEAD:文件 name.txt")
	path := "object\n[only].txt"
	f.git("update-index", "--add", "--cacheinfo", "100644,"+blob+","+path)
	f.git("commit", "-m", "object-only path")
	revision := f.git("rev-parse", "HEAD")
	ctx := context.Background()
	if text, err := f.g.readFileInRevision(ctx, f.root, revision, path); err != nil || text != "base\n" {
		t.Fatalf("literal newline path = %q, %v", text, err)
	}
	if _, err := f.g.readFileInRevision(ctx, f.root, revision, "object\no.txt"); !errors.Is(err, application.ErrFileNotInRevision) {
		t.Fatalf("different path did not report absence: %v", err)
	}
}
