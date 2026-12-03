package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	native "github.com/egoist/mygo/ui"
	"vela/internal/adapters/gitcli"
	"vela/internal/application"
	"vela/internal/domain"
)

const (
	benchmarkWidth    = 1440
	benchmarkHeight   = 900
	benchmarkDiffPath = "0000-hunks.txt"
)

func BenchmarkUIPerformance(b *testing.B) {
	repo, diff := benchmarkUIFixture(b)
	newWorkspace := func(hideChanges bool) *Workspace {
		layout := application.DefaultLayout()
		layout.HideCommit = hideChanges
		a := New(application.NewWorkspace(), layout)
		a.Model.Switch(a.installRepository(repo))
		return a
	}
	newTester := func(a *Workspace) *native.Tester {
		return native.NewTester(a.View, benchmarkWidth, benchmarkHeight)
	}
	b.Run("LogFirstFrame", func(b *testing.B) {
		var a *Workspace
		var tester *native.Tester
		for b.Loop() {
			b.StopTimer()
			a = newWorkspace(false)
			b.StartTimer()
			tester = newTester(a)
		}
		if _, ok := tester.Find("Commit graph " + repo.Head); !ok || !tester.HasText("500 commits loaded") {
			b.Fatal("first Log frame did not display the imported history")
		}
		benchmarkScreenshots(b, a, tester, "log-first-frame")
	})
	b.Run("LogScrollPage", func(b *testing.B) {
		a := newWorkspace(false)
		tester := newTester(a)
		box, ok := tester.Find("Commit log")
		if !ok || box.H <= 0 {
			b.Fatal("Log viewport is missing")
		}
		x, y := box.X+box.W/2, box.Y+box.H/2
		first, last := a.repo().log.Visible()
		if first != 0 || last <= first {
			b.Fatalf("unexpected initial Log rows %d–%d", first, last)
		}
		for b.Loop() {
			b.StopTimer()
			a.repo().log.ScrollTo(0, native.Start)
			tester.Frame()
			b.StartTimer()
			tester.Scroll(x, y, 0, box.H)
		}
		if top, _ := a.repo().log.Visible(); top < last-1 || top > last+2 {
			b.Fatalf("one-page scroll reached row %d, initial last row was %d", top, last)
		}
		benchmarkScreenshots(b, a, tester, "log-scroll-page")
	})
	b.Run("ChangesSwitch", func(b *testing.B) {
		a := newWorkspace(true)
		tester := newTester(a)
		for b.Loop() {
			b.StopTimer()
			a.Layout.HideCommit = true
			tester.Frame()
			b.StartTimer()
			if err := tester.Click("Commit tool window"); err != nil {
				b.Fatal(err)
			}
		}
		if _, ok := tester.Find("Working Changes list"); !ok || a.Layout.HideCommit {
			b.Fatal("Changes tool window did not open")
		}
		benchmarkScreenshots(b, a, tester, "changes-switch")
	})
	b.Run("DiffOpen", func(b *testing.B) {
		readFile := func(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
			if root != repo.Root || source != "working" || file.Path != diff.Path {
				done(domain.File{}, fmt.Errorf("unexpected Diff request: %s %s %s", root, source, file.Path))
				return
			}
			done(diff, ctx.Err())
		}
		var a *Workspace
		var tester *native.Tester
		var opened time.Time
		var ready time.Duration
		finishComparison := func() {
			if tester == nil {
				return
			}
			if tester.HasText("Comparing…") {
				for _, label := range []string{"Previous difference", "Next difference"} {
					if button, ok := tester.Access(label); !ok || !button.Disabled {
						b.Fatalf("%s must be disabled while comparing", label)
					}
				}
			}
			deadline := opened.Add(15 * time.Second)
			for !tester.HasText("2000 differences") {
				if time.Now().After(deadline) {
					b.Fatal("Diff toolbar did not display the completed comparison")
				}
				if tester.FramePending() {
					tester.Frame()
				} else {
					time.Sleep(time.Millisecond)
				}
			}
			ready += time.Since(opened)
		}
		for b.Loop() {
			b.StopTimer()
			finishComparison()
			a = newWorkspace(false)
			a.ReadRepositoryFile = readFile
			tester = newTester(a)
			b.StartTimer()
			opened = time.Now()
			if err := tester.Click(diff.Path); err != nil {
				b.Fatal(err)
			}
		}
		finishComparison()
		b.ReportMetric(float64(ready.Nanoseconds())/float64(b.N), "ready-ns/op")
		preview := a.repo().preview
		if preview == nil || preview.diff == nil || preview.file != diff || len(preview.diff.Hunks()) != 2_000 {
			b.Fatalf("Diff preview did not render the 2,000 changes in %s", diff.Path)
		}
		benchmarkScreenshots(b, a, tester, "diff-open")
	})
	for _, scenario := range []struct {
		name   string
		reopen bool
	}{
		{name: "DiffTabOpen"},
		{name: "DiffTabReopen", reopen: true},
	} {
		b.Run(scenario.name, func(b *testing.B) {
			var a *Workspace
			var tester *native.Tester
			var opened time.Time
			var ready time.Duration
			finishComparison := func() {
				if tester == nil {
					return
				}
				entry := a.activeDocument()
				if entry == nil || entry.diff == nil || entry.file != diff || a.repo().preview != nil {
					b.Fatal("the command did not open the requested Diff tab")
				}
				for entry.diff.Comparing() || tester.HasText("Comparing…") {
					if time.Since(opened) > 15*time.Second {
						b.Fatal("Diff tab comparison did not complete")
					}
					if tester.FramePending() {
						tester.Frame()
					} else {
						time.Sleep(time.Millisecond)
					}
				}
				ready += time.Since(opened)
				if count := len(entry.diff.Hunks()); count != 2_000 {
					b.Fatalf("Diff tab rendered %d differences, want 2000", count)
				}
			}
			for b.Loop() {
				b.StopTimer()
				finishComparison()
				a = newWorkspace(false)
				if scenario.reopen {
					previous := diff
					previous.Old, previous.New = "before\n", "after\n"
					a.openDiff("working", previous)
				}
				a.ReadRepositoryFile = func(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
					if root != repo.Root || source != "working" || file.Path != diff.Path {
						b.Fatalf("unexpected Diff request: %s %s %s", root, source, file.Path)
					}
					done(diff, ctx.Err())
				}
				tester = newTester(a)
				b.StartTimer()
				opened = time.Now()
				a.run(openDiff, commandTarget{source: "working", file: diff})
				tester.Frame()
			}
			finishComparison()
			b.ReportMetric(float64(ready.Nanoseconds())/float64(b.N), "ready-ns/op")
			if !scenario.reopen {
				benchmarkScreenshots(b, a, tester, "diff-tab-open")
			}
		})
	}
}

func benchmarkUIFixture(b *testing.B) (domain.Repository, domain.File) {
	b.Helper()
	const commits, files = 10_000, 1_000
	dir := b.TempDir()
	b.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "no-global-config"))
	b.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	b.Setenv("GIT_ATTR_NOSYSTEM", "1")
	ctx, cancel := context.WithTimeout(b.Context(), 2*time.Minute)
	defer cancel()
	run := func(input string, args ...string) {
		b.Helper()
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
			key, _, _ := strings.Cut(entry, "=")
			switch strings.ToUpper(key) {
			case "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM", "GIT_ATTR_NOSYSTEM":
				return false
			default:
				return strings.HasPrefix(strings.ToUpper(key), "GIT_")
			}
		})
		cmd.Stdin = strings.NewReader(input)
		cmd.WaitDelay = 2 * time.Second
		if output, err := cmd.CombinedOutput(); err != nil {
			b.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	var oldText, newText strings.Builder
	for line := range 2_000 * 8 {
		text := fmt.Sprintf("%05d context\n", line)
		oldText.WriteString(text)
		if line%8 == 4 {
			fmt.Fprintf(&newText, "%05d changed\n", line)
		} else {
			newText.WriteString(text)
		}
	}
	paths := make([]string, 0, files-1)
	var stream strings.Builder
	stream.WriteString("blob\nmark :10001\ndata 18\nbaseline contents\n\n")
	main := 0
	for mark := 1; mark <= commits; mark++ {
		ref, path := "refs/heads/main", "history.txt"
		if mark%100 == 98 {
			ref, path = "refs/heads/side", "side.txt"
		}
		subject := fmt.Sprintf("Benchmark commit %05d\n", mark)
		fmt.Fprintf(&stream, "commit %s\nmark :%d\ncommitter Vela Benchmark <benchmark@example.test> %d +0000\ndata %d\n%s\n",
			ref, mark, 946684800+mark, len(subject), subject)
		if main != 0 {
			fmt.Fprintf(&stream, "from :%d\n", main)
		}
		if mark%100 == 0 {
			fmt.Fprintf(&stream, "merge :%d\n", mark-2)
		}
		if mark == 1 {
			for index := 1; index < files; index++ {
				change := fmt.Sprintf("%04d 中文 file.txt", index)
				paths = append(paths, change)
				fmt.Fprintf(&stream, "M 100644 :10001 %s\n", change)
			}
			fmt.Fprintf(&stream, "M 100644 inline %s\ndata %d\n%s\n", benchmarkDiffPath, oldText.Len(), oldText.String())
		}
		fmt.Fprintf(&stream, "M 100644 inline %s\ndata %d\n%s\n\n", path, len(subject), subject)
		if mark%100 != 98 {
			main = mark
		}
	}
	stream.WriteString("done\n")
	run("", "init", "--initial-branch=main", "--object-format=sha1", "--template=", ".")
	run(stream.String(), "fast-import", "--quiet", "--done")
	run("", "read-tree", "HEAD")
	run("", "checkout-index", "--all")
	for _, path := range paths {
		if err := os.WriteFile(filepath.Join(dir, path), []byte("modified contents\n"), 0600); err != nil {
			b.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, benchmarkDiffPath), []byte(newText.String()), 0600); err != nil {
		b.Fatal(err)
	}
	git := gitcli.New()
	repo, err := git.ReadRepository(ctx, dir)
	if err != nil {
		b.Fatal(err)
	}
	if len(repo.History) != mainLogPageSize || !repo.History[0].Merge || !repo.LogHasMore || len(repo.Working) != files || len(repo.Staged) != 0 {
		b.Fatalf("UI fixture has %d commits on the first page, %d working and %d staged files", len(repo.History), len(repo.Working), len(repo.Staged))
	}
	index := slices.IndexFunc(repo.Working, func(file domain.File) bool { return file.Path == benchmarkDiffPath })
	if index < 0 {
		b.Fatal("missing Diff input in Changes")
	}
	diff, err := git.ReadFile(ctx, repo.Root, "working", repo.Working[index])
	if err != nil {
		b.Fatal(err)
	}
	return repo, diff
}

func benchmarkScreenshots(b *testing.B, a *Workspace, tester *native.Tester, name string) {
	b.Helper()
	dir := os.Getenv("VELA_SCREENSHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		b.Fatal(err)
	}
	bounds := tester.Image().Bounds()
	if bounds.Dx() != benchmarkWidth || bounds.Dy() != benchmarkHeight {
		b.Fatalf("unexpected screenshot bounds: %v", bounds)
	}
	writeScreenshot(b, tester, filepath.Join(dir, "bench-"+name+"-dark.png"))
	a.Layout.Dark = false
	tester.Frame()
	writeScreenshot(b, tester, filepath.Join(dir, "bench-"+name+"-light.png"))
}
