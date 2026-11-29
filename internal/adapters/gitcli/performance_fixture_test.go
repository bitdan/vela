package gitcli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	benchmarkCommitCount = 10_000
	benchmarkChangeCount = 1_000
	benchmarkHunkCount   = 2_000
	benchmarkHunkPath    = "0000-hunks.txt"
	benchmarkLargePath   = "large.txt"
	benchmarkLargeBytes  = 100_000_000
	benchmarkTrackedRefs = 300
)

func benchmarkGit(b *testing.B, git *Executor, ctx context.Context, root, input string, args ...string) string {
	b.Helper()
	output, err := git.runInput(ctx, root, input, args...)
	if err != nil {
		b.Fatalf("git %v: %v\n%s", args, err, output.stderr)
	}
	return output.stdout
}

func importBenchmarkRepository(b *testing.B, git *Executor, ctx context.Context, root string, stream *strings.Builder) {
	b.Helper()
	if err := os.Mkdir(root, 0700); err != nil {
		b.Fatal(err)
	}
	benchmarkGit(b, git, ctx, root, "", "init", "--initial-branch=main", "--object-format=sha1", "--template=", ".")
	stream.WriteString("done\n")
	benchmarkGit(b, git, ctx, root, stream.String(), "fast-import", "--quiet", "--done")
}

func benchmarkData(stream *strings.Builder, text string) {
	fmt.Fprintf(stream, "data %d\n%s\n", len(text), text)
}

func benchmarkCommit(stream *strings.Builder, ref string, mark, parent, merge int) {
	fmt.Fprintf(stream, "commit %s\nmark :%d\ncommitter Vela Benchmark <benchmark@example.test> %d +0000\n",
		ref, mark, 946684800+mark)
	benchmarkData(stream, fmt.Sprintf("Benchmark commit %05d\n", mark))
	if parent != 0 {
		fmt.Fprintf(stream, "from :%d\n", parent)
	}
	if merge != 0 {
		fmt.Fprintf(stream, "merge :%d\n", merge)
	}
}

func benchmarkHistory(stream *strings.Builder, count int, merged bool) {
	main := 0
	for mark := 1; mark <= count; mark++ {
		if merged && mark%100 == 98 {
			benchmarkCommit(stream, "refs/heads/side", mark, main, 0)
			stream.WriteString("M 100644 inline side.txt\n")
		} else {
			merge := 0
			if merged && mark%100 == 0 {
				merge = mark - 2
			}
			benchmarkCommit(stream, "refs/heads/main", mark, main, merge)
			stream.WriteString("M 100644 inline history.txt\n")
			main = mark
		}
		benchmarkData(stream, strconv.Itoa(mark)+"\n")
		stream.WriteByte('\n')
	}
}

func benchmarkChanges(stream *strings.Builder) {
	for mark, text := range []string{"baseline contents\n", "modified contents\n"} {
		fmt.Fprintf(stream, "blob\nmark :%d\n", mark+1)
		benchmarkData(stream, text)
	}
	for version, ref := range []string{"refs/heads/main", "refs/heads/bench-working"} {
		mark, parent := 3+version, 0
		if version != 0 {
			parent = 3
		}
		benchmarkCommit(stream, ref, mark, parent, 0)
		for file := 1; file < benchmarkChangeCount; file++ {
			fmt.Fprintf(stream, "M 100644 :%d %04d 中文 file.txt\n", version+1, file)
		}
		var text strings.Builder
		for line := range benchmarkHunkCount * 8 {
			kind := "context"
			if line%8 == 4 && version == 1 {
				kind = "changed"
			}
			fmt.Fprintf(&text, "%05d %s\n", line, kind)
		}
		fmt.Fprintf(stream, "M 100644 inline %s\n", benchmarkHunkPath)
		benchmarkData(stream, text.String())
		stream.WriteByte('\n')
	}
}

func benchmarkRefs(stream *strings.Builder) {
	const history = 100
	benchmarkHistory(stream, history, false)
	for _, group := range []struct {
		prefix string
		count  int
	}{
		{"refs/heads/local", 1499},
		{"refs/remotes/origin/remote", 1500},
		{"refs/tags/tag", 1000},
	} {
		for index := range group.count {
			fmt.Fprintf(stream, "reset %s-%04d\nfrom :%d\n\n", group.prefix, index, index%history+1)
		}
	}
}

func configureBenchmarkRefUpstreams(b *testing.B, root string) {
	b.Helper()
	path := filepath.Join(root, ".git", "config")
	config, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	var settings strings.Builder
	settings.Write(config)
	settings.WriteString("\n[remote \"origin\"]\n\turl = https://example.test/benchmark.git\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n")
	for index := range benchmarkTrackedRefs {
		number := index * 5
		fmt.Fprintf(&settings, "[branch \"local-%04d\"]\n\tremote = origin\n\tmerge = refs/heads/remote-%04d\n", number, number)
	}
	if err := os.WriteFile(path, []byte(settings.String()), 0600); err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := os.WriteFile(path, config, 0600); err != nil {
			b.Error(err)
		}
	})
}

func benchmarkLargeText(stream *strings.Builder) {
	const lineBytes = 1000
	padding := strings.Repeat("x", lineBytes-7)
	stream.Grow(benchmarkLargeBytes + 1024)
	benchmarkCommit(stream, "refs/heads/main", 1, 0, 0)
	fmt.Fprintf(stream, "M 100644 inline %s\ndata %d\n", benchmarkLargePath, benchmarkLargeBytes)
	for line := range benchmarkLargeBytes / lineBytes {
		fmt.Fprintf(stream, "%06d%s\n", line, padding)
	}
	stream.WriteString("\n\n")
}

func benchmarkWorkingTree(b *testing.B, git *Executor, root string, large bool) {
	b.Helper()
	ctx, cancel := context.WithTimeout(b.Context(), 2*time.Minute)
	defer cancel()
	var stream strings.Builder
	if large {
		benchmarkLargeText(&stream)
	} else {
		benchmarkChanges(&stream)
	}
	importBenchmarkRepository(b, git, ctx, root, &stream)
	if large {
		benchmarkGit(b, git, ctx, root, "", "read-tree", "HEAD")
		benchmarkGit(b, git, ctx, root, "", "checkout-index", "--all")
		path := filepath.Join(root, benchmarkLargePath)
		info, err := os.Stat(path)
		if err != nil {
			b.Fatal(err)
		}
		if info.Size() != benchmarkLargeBytes {
			b.Fatalf("large fixture size = %d, want %d", info.Size(), benchmarkLargeBytes)
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			b.Fatal(err)
		}
		_, writeErr := file.WriteString("benchmark added line\n")
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			b.Fatalf("modify large fixture: write: %v, close: %v", writeErr, closeErr)
		}
	} else {
		benchmarkGit(b, git, ctx, root, "", "read-tree", "refs/heads/bench-working")
		benchmarkGit(b, git, ctx, root, "", "checkout-index", "--all")
		benchmarkGit(b, git, ctx, root, "", "read-tree", "HEAD")
	}
}
