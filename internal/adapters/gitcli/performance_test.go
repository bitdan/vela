package gitcli

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vela/internal/application"
	"vela/internal/domain"
)

func BenchmarkGitCLIPerformance(b *testing.B) {
	dir := b.TempDir()
	b.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	b.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "no-global-config"))
	b.Setenv("GIT_ATTR_NOSYSTEM", "1")
	git := New()
	b.Run("Linear", func(b *testing.B) {
		benchmarkLog(b, git, filepath.Join(dir, "linear"), false)
	})
	b.Run("Merged", func(b *testing.B) {
		benchmarkLog(b, git, filepath.Join(dir, "merged"), true)
	})
	b.Run("Changes", func(b *testing.B) {
		root := filepath.Join(dir, "changes")
		benchmarkWorkingTree(b, git, root, false)
		b.Run("StatusRefresh1000", func(b *testing.B) {
			benchmarkStatusRefresh(b, git, root, benchmarkChangeCount)
		})
		b.Run("ParseDiff2000Hunks", func(b *testing.B) {
			ctx, cancel := context.WithTimeout(b.Context(), 30*time.Second)
			defer cancel()
			raw, err := benchmarkRawDiff(ctx, git, root, benchmarkHunkPath)
			if err != nil {
				b.Fatal(err)
			}
			b.SetBytes(int64(len(raw)))
			var doc domain.PatchDocument
			for b.Loop() {
				doc, err = application.ParseTextPatch(raw, benchmarkHunkPath)
				if err != nil {
					b.Fatal(err)
				}
			}
			if len(doc.Hunks) != benchmarkHunkCount {
				b.Fatalf("parsed %d hunks, want %d", len(doc.Hunks), benchmarkHunkCount)
			}
		})
	})
	b.Run("Refs", func(b *testing.B) {
		root := filepath.Join(dir, "refs")
		ctx, cancel := context.WithTimeout(b.Context(), 2*time.Minute)
		var stream strings.Builder
		benchmarkRefs(&stream)
		importBenchmarkRepository(b, git, ctx, root, &stream)
		cancel()
		b.Run("BranchTagListing", func(b *testing.B) {
			benchmarkRefListing(b, git, root, 0)
		})
		b.Run("BranchTagListingWithRemote", func(b *testing.B) {
			configureBenchmarkRefUpstreams(b, root)
			benchmarkRefListing(b, git, root, benchmarkTrackedRefs)
		})
	})
	b.Run("LargeText100MB", func(b *testing.B) {
		root := filepath.Join(dir, "large-text")
		benchmarkWorkingTree(b, git, root, true)
		b.Run("StatusRefresh", func(b *testing.B) {
			benchmarkStatusRefresh(b, git, root, 1)
		})
		b.Run("Diff", func(b *testing.B) {
			var doc domain.PatchDocument
			for b.Loop() {
				ctx, cancel := context.WithTimeout(b.Context(), 30*time.Second)
				raw, err := benchmarkRawDiff(ctx, git, root, benchmarkLargePath)
				cancel()
				if err != nil {
					b.Fatal(err)
				}
				doc, err = application.ParseTextPatch(raw, benchmarkLargePath)
				if err != nil {
					b.Fatal(err)
				}
			}
			if len(doc.Hunks) != 1 || !strings.Contains(doc.Hunks[0].Text, "+benchmark added line\n") {
				b.Fatalf("large-file patch did not contain the appended line")
			}
		})
	})
}

func benchmarkLog(b *testing.B, git *Executor, root string, merged bool) {
	b.Helper()
	ctx, cancel := context.WithTimeout(b.Context(), 2*time.Minute)
	defer cancel()
	var stream strings.Builder
	benchmarkHistory(&stream, benchmarkCommitCount, merged)
	importBenchmarkRepository(b, git, ctx, root, &stream)
	head := strings.TrimSpace(benchmarkGit(b, git, ctx, root, "", "rev-parse", "HEAD"))
	boundary, err := commitLogBoundary(filepath.Join(root, ".git"))
	if err != nil {
		b.Fatal(err)
	}
	snapshot := domain.CommitLogSnapshot{
		Tips: []string{head}, Refs: map[string][]string{head: {"main"}}, Boundary: boundary,
	}
	ancestry := strings.Split(strings.TrimSpace(benchmarkGit(b, git, ctx, root, "", "rev-list", "--topo-order", "--parents", head)), "\n")
	history := make([]domain.Commit, len(ancestry))
	merges := 0
	for index, line := range ancestry {
		fields := strings.Fields(line)
		history[index] = domain.Commit{Hash: fields[0], ParentHashes: fields[1:]}
		if len(fields) > 2 {
			merges++
		}
	}
	wantMerges := 0
	if merged {
		wantMerges = benchmarkCommitCount / 100
	}
	if len(history) != benchmarkCommitCount || merges != wantMerges {
		b.Fatalf("history has %d commits and %d merges, want %d and %d", len(history), merges, benchmarkCommitCount, wantMerges)
	}
	cancel()
	b.Run("LogFirstPage", func(b *testing.B) {
		benchmarkLogPage(b, git, root, snapshot, 0, history[0].Hash)
	})
	b.Run("LogNextPage", func(b *testing.B) {
		benchmarkLogPage(b, git, root, snapshot, commitLogPageSize, history[commitLogPageSize].Hash)
	})
	b.Run("CommitGraph", func(b *testing.B) {
		commits := make([]domain.Commit, len(history))
		copy(commits, history)
		for b.Loop() {
			domain.ReconnectCommitLog(commits)
		}
		if len(commits[0].Parents) == 0 || (len(commits[0].Parents) == 2) != merged {
			b.Fatal("commit graph lost HEAD's parents")
		}
	})
}

func benchmarkLogPage(b *testing.B, git *Executor, root string, snapshot domain.CommitLogSnapshot, offset int, first string) {
	b.Helper()
	var page domain.CommitLogPage
	var err error
	for b.Loop() {
		page, err = git.ReadCommitLog(b.Context(), root, snapshot, offset, commitLogPageSize)
		if err != nil {
			b.Fatal(err)
		}
	}
	if len(page.Commits) != commitLogPageSize || !page.HasMore || page.Commits[0].Hash != first {
		b.Fatalf("wrong Log page at offset %d: %d commits, more=%t", offset, len(page.Commits), page.HasMore)
	}
}

func benchmarkStatusRefresh(b *testing.B, git *Executor, root string, want int) {
	b.Helper()
	previous, err := git.ReadRepository(b.Context(), root)
	if err != nil {
		b.Fatal(err)
	}
	var repo domain.Repository
	for b.Loop() {
		repo, err = git.RefreshRepository(b.Context(), previous)
		if err != nil {
			b.Fatal(err)
		}
	}
	path := benchmarkLargePath
	if want == benchmarkChangeCount {
		path = fmt.Sprintf("%04d 中文 file.txt", want-1)
	}
	if len(repo.Working) != want || len(repo.Staged) != 0 || filesByPath(repo.Working)[path].Status != "M" ||
		repo.Head != previous.Head || repo.IndexVersion != previous.IndexVersion || repo.WorktreeVersion != previous.WorktreeVersion {
		b.Fatalf("unexpected refresh: %d working, %d staged, or repository identity changed", len(repo.Working), len(repo.Staged))
	}
}

func benchmarkRefListing(b *testing.B, git *Executor, root string, wantUpstreams int) {
	b.Helper()
	repo := domain.Repository{Root: root}
	ctx, cancel := context.WithTimeout(b.Context(), 30*time.Second)
	includeUpstreams, err := git.readRefConfig(ctx, &repo)
	cancel()
	if err != nil {
		b.Fatal(err)
	}
	var refs refListing
	for b.Loop() {
		ctx, cancel := context.WithTimeout(b.Context(), 30*time.Second)
		output, err := git.readRefListing(ctx, root, includeUpstreams)
		cancel()
		if err != nil {
			b.Fatal(err)
		}
		refs = output
	}
	parseRefListing(&repo, refs)
	var local, remote, tags int
	for ref := range repo.Refs {
		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			local++
		case strings.HasPrefix(ref, "refs/remotes/"):
			remote++
		case strings.HasPrefix(ref, "refs/tags/"):
			tags++
		}
	}
	if local != 1500 || remote != 1500 || tags != 1000 || len(repo.Upstreams) != wantUpstreams {
		b.Fatalf("listed %d local branches, %d remote branches, %d tags and %d upstreams (want %d upstreams)",
			local, remote, tags, len(repo.Upstreams), wantUpstreams)
	}
}

func benchmarkRawDiff(ctx context.Context, git *Executor, root, path string) (string, error) {
	output, err := git.runInputWithEnvLimit(ctx, root, "", nil, 2<<20,
		"--literal-pathspecs", "-c", "diff.suppressBlankEmpty=false", "diff", "--no-ext-diff", "--no-textconv",
		"--no-color", "--no-renames", "--no-relative", "--full-index", "--src-prefix=a/", "--dst-prefix=b/",
		"--unified=3", "--no-indent-heuristic", "--diff-algorithm=myers", "--", path)
	return output.stdout, err
}
