package gitcli

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	"vela/internal/domain"
)

func TestG1BranchPairRangesAndFiles(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	ctx := context.Background()
	const firstRef, secondRef = "refs/heads/alpha", "refs/remotes/origin/zeta"
	const newlinePath = "object\n[only].txt"
	const renamedPath = "改名 space.txt"
	const sharedPath = "shared space.txt"
	f.git("config", "core.protectNTFS", "false")
	f.write(sharedPath, "common\n")
	f.git("add", sharedPath)
	f.git("commit", "-m", "shared")
	base := f.git("rev-parse", "HEAD")
	f.git("checkout", "-b", "zeta")
	f.git("mv", "文件 name.txt", renamedPath)
	f.write(sharedPath, "right\n")
	f.git("commit", "-am", "zeta only")
	second := f.git("rev-parse", "HEAD")
	f.git("update-ref", secondRef, second)
	f.git("checkout", "main")
	f.git("checkout", "-b", "alpha")
	f.write(sharedPath, "left\n")
	f.git("add", sharedPath)
	blob := f.git("rev-parse", "HEAD:"+sharedPath)
	f.git("update-index", "--add", "--cacheinfo", "100644,"+blob+","+newlinePath)
	f.git("commit", "-m", "alpha only")
	first := f.git("rev-parse", "HEAD")
	f.git("checkout", "main")
	f.git("branch", "alpha-alias", first)
	f.git("branch", "origin/zeta", second)
	f.git("tag", "release", second)
	f.write(sharedPath, "staged\n")
	f.git("add", sharedPath)
	f.write(sharedPath, "unstaged\n")
	repo := f.read()
	if repo.Head != base || repo.Head == first || repo.Head == second {
		t.Fatal("the checked-out branch must be outside the comparison")
	}
	logs, err := f.g.ReadBranchPairComparison(ctx, repo, firstRef, secondRef, false)
	if err != nil || logs.Left != first || logs.Right != second || len(logs.Files) != 0 || logs.AncestryBoundary == "" {
		t.Fatalf("could not capture log range: %+v, %v", logs, err)
	}
	files, err := f.g.ReadBranchPairComparison(ctx, repo, firstRef, secondRef, true)
	if err != nil || files.Left != first || files.Right != second || len(files.Files) != 3 {
		t.Fatalf("could not capture file changes: %+v, %v", files, err)
	}
	reverse, err := f.g.ReadBranchPairComparison(ctx, repo, secondRef, firstRef, true)
	if err != nil || reverse.Left != second || reverse.Right != first || len(reverse.Files) != 3 {
		t.Fatalf("could not reverse file changes: %+v, %v", reverse, err)
	}
	for _, pair := range [][2]string{{firstRef, firstRef}, {"refs/heads/origin/zeta", secondRef}, {firstRef, "refs/tags/release"}, {firstRef, "refs/heads/deleted"}} {
		if _, err := f.g.ReadBranchPairComparison(ctx, repo, pair[0], pair[1], false); err == nil {
			t.Fatalf("accepted an invalid branch pair: %v", pair)
		}
	}
	sameTip, err := f.g.ReadBranchPairComparison(ctx, repo, firstRef, "refs/heads/alpha-alias", true)
	if err != nil || sameTip.Left != first || sameTip.Right != first || len(sameTip.Files) != 0 {
		t.Fatalf("different branches at the same tip should compare as empty: %+v, %v", sameTip, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.g.ReadBranchPairComparison(canceled, repo, firstRef, secondRef, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled comparison: %v", err)
	}
	assertCheckout := func(before domain.Repository) {
		t.Helper()
		after := f.read()
		if after.Head != before.Head || after.IndexVersion != before.IndexVersion || after.WorktreeVersion != before.WorktreeVersion ||
			!slices.Equal(after.MergeHeads, before.MergeHeads) || !maps.Equal(after.Refs, before.Refs) ||
			!slices.Equal(after.Staged, before.Staged) || !slices.Equal(after.Working, before.Working) {
			t.Fatal("branch comparison changed HEAD, refs, index, worktree or operation state")
		}
	}
	assertCheckout(repo)

	// Move both refs after opening. The old range and file changes still use the saved tips.
	f.git("update-ref", firstRef, base)
	f.git("update-ref", secondRef, base)
	if _, err := f.g.ReadBranchPairComparison(ctx, repo, firstRef, secondRef, true); !errors.Is(err, ErrStaleIndex) {
		t.Fatalf("outdated reference snapshot was accepted: %v", err)
	}
	afterMove := f.read()
	for _, comparison := range []domain.RevisionComparison{logs, reverse} {
		page, err := f.g.ReadComparisonCommits(ctx, repo.Root, comparison, 0, 1)
		if err != nil || len(page.Commits) != 1 || page.Commits[0].Hash != comparison.Left || page.HasMore {
			t.Fatalf("wrong frozen range %s..%s: %+v, %v", comparison.Right, comparison.Left, page, err)
		}
	}
	for _, tc := range []struct {
		comparison                              domain.RevisionComparison
		path, status, oldPath, oldText, newText string
	}{
		{files, sharedPath, "M", "", "left\n", "right\n"},
		{files, newlinePath, "D", "", "common\n", ""},
		{files, renamedPath, "R", "文件 name.txt", "base\n", "base\n"},
		{reverse, sharedPath, "M", "", "right\n", "left\n"},
		{reverse, newlinePath, "A", "", "", "common\n"},
		{reverse, "文件 name.txt", "R", renamedPath, "base\n", "base\n"},
	} {
		file, ok := matchHistoryFile(tc.comparison.Files, tc.path)
		if !ok || file.Status != tc.status || file.OldPath != tc.oldPath {
			t.Fatalf("wrong changed-file identity for %q: %+v", tc.path, file)
		}
		diff, err := f.g.ReadFile(ctx, repo.Root, tc.comparison.Source(), file)
		if err != nil || diff.Old != tc.oldText || diff.New != tc.newText {
			t.Fatalf("wrong frozen file diff for %q: %+v, %v", tc.path, diff, err)
		}
	}
	assertCheckout(afterMove)
}

func TestG1BranchPairKeepsConflictState(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	ctx := context.Background()
	f.git("checkout", "-b", "topic")
	f.write("文件 name.txt", "topic\n")
	f.git("commit", "-am", "topic")
	f.git("checkout", "main")
	f.write("文件 name.txt", "main\n")
	f.git("commit", "-am", "main")
	if _, err := f.g.run(ctx, f.root, "merge", "topic"); err == nil {
		t.Fatal("fixture did not conflict")
	}
	before := f.read()
	if !before.ResolvingConflicts() {
		t.Fatal("fixture did not expose a conflict")
	}
	result, err := f.g.ReadBranchPairComparison(ctx, before, "refs/heads/topic", "refs/heads/main", true)
	if err != nil || result.Right != before.Head || len(result.Files) != 1 || result.Files[0].Status != "M" {
		t.Fatalf("could not compare committed branches during a conflict: %+v, %v", result, err)
	}
	after := f.read()
	if !after.ResolvingConflicts() || after.Head != before.Head || after.IndexVersion != before.IndexVersion ||
		after.WorktreeVersion != before.WorktreeVersion || !slices.Equal(after.MergeHeads, before.MergeHeads) || !maps.Equal(after.Refs, before.Refs) {
		t.Fatal("comparison changed the conflicted repository")
	}
}
