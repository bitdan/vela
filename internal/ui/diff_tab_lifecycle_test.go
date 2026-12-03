package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	native "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vela/internal/application"
	"vela/internal/domain"
)

func lifecycleDiffRepo(t *testing.T, a *Workspace) (domain.Repository, domain.File) {
	t.Helper()
	g, repo := newDiffTabEntryRepository(t)
	file, ok := findFile(repo, "working", diffTabEntryPath)
	if !ok {
		t.Fatal("working Diff fixture not found")
	}
	resolved, err := g.ReadFile(t.Context(), repo.Root, "working", file)
	if err != nil {
		t.Fatal(err)
	}
	a.ReadRepository = func(ctx context.Context, root string, done func(domain.Repository, error)) {
		repository, err := g.ReadRepository(ctx, root)
		done(repository, err)
	}
	a.ReadRepositoryFile = func(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
		resolved, err := g.ReadFile(ctx, root, source, file)
		done(resolved, err)
	}
	return repo, resolved
}

func waitLifecycleDiff(t *testing.T, tt *native.Tester, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("Diff did not reach its expected state; visible texts: %v", tt.Texts())
		}
		if tt.FramePending() {
			tt.Frame()
		} else {
			time.Sleep(time.Millisecond)
		}
	}
}

func TestDiffTabBackgroundSessionRestore(t *testing.T) {
	for _, tc := range []struct {
		name             string
		real, userScroll bool
		layout           editor.DiffLayout
	}{
		{name: "real", real: true, layout: editor.DiffUnified},
		{name: "demo", layout: editor.DiffUnified},
		{name: "demo split", layout: editor.DiffSplit},
		{name: "demo user scrolling", userScroll: true, layout: editor.DiffUnified},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := New(application.New(), application.DefaultLayout())
			tt := native.NewTester(a.View, 1440, 900)
			repo := a.Model.Active().Repository
			if tc.real {
				repo, _ = lifecycleDiffRepo(t, a)
			} else {
				before, after := diffTabLargeTexts()
				repo.Working = []domain.File{{Path: diffTabEntryPath, Status: "M", Old: before, New: after}}
				a.Model.Active().Repository = repo
			}
			saved := application.RepositorySnapshot{Root: repo.Root, Name: repo.Name, ActiveTab: "diff:working:" + diffTabEntryPath,
				Tabs: []application.TabSnapshot{{Source: "working", Path: diffTabEntryPath, Pinned: true, Unified: tc.layout == editor.DiffUnified, ScrollY: 578}}}
			a.RestoreSession(application.WorkspaceSnapshot{ActiveRoot: repo.Root, ActiveRepository: repo.Name, Repositories: []application.RepositorySnapshot{saved}})
			a.StartSessionRestore()
			tt.Frame()
			assertDiffTabComparing(t, tt)
			if tc.userScroll {
				button, ok := tt.Find("Next difference")
				if !ok {
					t.Fatal("cannot locate the Diff toolbar above the viewer")
				}
				tt.Scroll(button.X+100, button.Y+button.H+80, 0, 1800)
			}
			assertDiffTabReady(t, tt)
			entry := a.activeDocument()
			if entry == nil || entry.id != saved.ActiveTab || !entry.pinned || entry.diff.Layout != tc.layout || entry.diff.ScrollY() <= 0 {
				t.Fatal("restored Diff lost its tab, pin, layout or saved scroll state")
			}
			if tc.userScroll && entry.diff.ScrollY() < 1000 {
				t.Fatalf("comparison replaced the user's scroll with the saved offset, got %g", entry.diff.ScrollY())
			}
		})
	}
}

func TestDiffTabBackgroundRefresh(t *testing.T) {
	for _, via := range []string{"open view refresh", "reopen same file"} {
		t.Run(via, func(t *testing.T) {
			a := New(application.New(), application.DefaultLayout())
			repo, file := lifecycleDiffRepo(t, a)
			a.Model.Switch(a.installRepository(repo))
			// Match the last changed line from HEAD, leaving the other 1,999 changes.
			updated := strings.Replace(file.New, "15996 context\n", "15996 changed\n", 1)
			if updated == file.New {
				t.Fatal("refresh fixture is missing the last changed line")
			}
			if err := os.WriteFile(filepath.Join(repo.Root, file.Path), []byte(updated), 0600); err != nil {
				t.Fatal(err)
			}
			tt := native.NewTester(a.View, 1440, 900)
			a.openDiff("working", file)
			tt.Frame()
			assertDiffTabComparing(t, tt)
			entry := a.activeDocument()
			entry.pinned = true
			entry.diff.Layout = editor.DiffUnified
			if via == "open view refresh" {
				a.refreshOpenFileViews(repo.Root, file.Path)
			} else {
				a.run(openDiff, commandTarget{source: "working", file: file})
			}
			tt.Frame()
			assertDiffTabComparing(t, tt)
			waitLifecycleDiff(t, tt, func() bool {
				if _, ok := tt.Find("2000 differences"); ok {
					t.Fatal("the original Diff result was displayed after refresh")
				}
				_, ok := tt.Find("1999 differences")
				return ok
			})
			if active := a.activeDocument(); active == nil || active.path != file.Path || !active.pinned || active.diff.Layout != editor.DiffUnified || active.diff.New.String() != updated {
				t.Fatal("refresh lost the selected Diff, pin, layout or newest worktree content")
			}
		})
	}
}

func TestDiffTabBackgroundMovedSplit(t *testing.T) {
	a := New(application.New(), application.DefaultLayout())
	repo, file := lifecycleDiffRepo(t, a)
	a.Model.Switch(a.installRepository(repo))
	tt := native.NewTester(a.View, 1440, 900)
	a.openDiff("working", file)
	id := a.activeDocument().id
	a.run(moveRight, commandTarget{tabID: id})
	tt.Frame()
	assertDiffTabReady(t, tt)
	if !tt.HasText("Editor Workspace") || a.repo().split == nil {
		t.Fatal("the Diff should only be shown in the moved split")
	}
	clickDiffTabControl(t, tt, "Unified Diff")
	button, ok := tt.Find("Next difference")
	if !ok {
		t.Fatal("cannot locate the moved Diff viewer")
	}
	tt.Scroll(button.X+100, button.Y+button.H+80, 0, 1800)
	main := a.activeDocument()
	if main.diffScrollY() < 1000 {
		t.Fatalf("the hidden tab did not see the moved viewer's scroll, got %g", main.diffScrollY())
	}

	updated := file.New
	for _, step := range []struct {
		line, count string
		update      func()
	}{
		{line: "15996", count: "1999 differences", update: func() { a.refreshOpenFileViews(repo.Root, file.Path) }},
		{line: "15988", count: "1998 differences", update: func() { a.run(openDiff, commandTarget{source: "working", file: file}) }},
	} {
		updated = strings.Replace(updated, step.line+" context\n", step.line+" changed\n", 1)
		if err := os.WriteFile(filepath.Join(repo.Root, file.Path), []byte(updated), 0600); err != nil {
			t.Fatal(err)
		}
		step.update()
		tt.Frame()
		assertDiffTabComparing(t, tt)
		waitDiffTabText(t, tt, step.count)
		main, moved := a.activeDocument(), a.repo().split
		if !tt.HasText("Editor Workspace") || main == nil || moved == nil || main.file != moved.file || main.file.New != updated {
			t.Fatal("the hidden tab and its moved split did not retain the same updated file")
		}
		if main.diffScrollY() < 1000 || main.diffScrollY() != moved.diffScrollY() || moved.diff.Layout != editor.DiffUnified {
			t.Fatal("refresh lost the moved split's layout or shared scroll position")
		}
	}
}

func TestDiffTabBackgroundCloseAndRepositorySwitch(t *testing.T) {
	for _, action := range []string{"close", "switch"} {
		t.Run(action, func(t *testing.T) {
			a := New(application.New(), application.DefaultLayout())
			tt := native.NewTester(a.View, 1440, 900)
			before, after := diffTabLargeTexts()
			file := domain.File{Path: diffTabEntryPath, Status: "M", Old: before, New: after}
			a.openDiff("working", file)
			original := a.activeDocument().diff
			tt.Frame()
			assertDiffTabComparing(t, tt)
			if action == "close" {
				clickDiffTabControl(t, tt, "Close "+file.Path)
			} else {
				clickDiffTabControl(t, tt, "Switch repository")
				if err := tt.ChooseMenuItem("sandbox"); err != nil {
					t.Fatal(err)
				}
			}
			waitLifecycleDiff(t, tt, func() bool { return !original.Comparing() })
			tt.Frame()
			if _, ok := tt.Find("2000 differences"); ok {
				t.Fatal("a comparison from a detached view reached the active editor")
			}
			if active := a.activeDocument(); active != nil && active.path == file.Path {
				t.Fatal("a comparison from a detached view changed the active tab")
			}
			if action == "switch" && a.Model.Active().Repository.Name != "sandbox" {
				t.Fatal("a comparison from the previous repository undid repository navigation")
			}
		})
	}
}
