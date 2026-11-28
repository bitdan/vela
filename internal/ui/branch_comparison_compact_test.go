package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	native "github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

func compactComparisonFixture(t *testing.T) (*Workspace, domain.Repository) {
	t.Helper()
	a, r := historicalWorkspace(t)
	r.Refs = map[string]string{"refs/heads/topic": strings.Repeat("c", 40)}
	a.Model.Active().Repository = r
	a.ReadRepositoryComparison = func(_ context.Context, _ domain.Repository, _, _ string, done func(domain.RevisionComparison, error)) {
		done(domain.RevisionComparison{Left: r.Refs["refs/heads/topic"], Right: r.Head}, nil)
	}
	return a, r
}

func TestCompactComparisonDraftsAndFocus(t *testing.T) {
	a, _ := compactComparisonFixture(t)
	var queries []domain.RevisionComparison
	a.ReadRepositoryComparisonCommits = func(_ context.Context, _ string, c domain.RevisionComparison, _, _ int, done func(domain.CommitLogPage, error)) {
		queries = append(queries, c)
		done(domain.CommitLogPage{Commits: []domain.Commit{{Hash: c.Left, Subject: "Update comparison"}}}, nil)
	}
	a.run(compareCurrentBranch, commandTarget{source: "topic"})
	s := a.comparisonTarget(commandTarget{})
	tt := native.NewTester(a.View, 1440, 900)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("User topic")
	if !tt.Focused("Comparison author filter topic") {
		t.Fatal("User popup did not focus its editor")
	}
	tt.Type("Top Developer")
	tt.Key(0, native.KeyEscape)
	tt.Frame()
	if _, ok := tt.Find("Comparison author filter topic"); ok || !tt.Focused("User topic") {
		t.Fatalf("After Escape: User popup visible=%t, trigger focused=%t", ok, tt.Focused("User topic"))
	}
	click("Paths main")
	if !tt.Focused("Comparison path filter main") {
		t.Fatal("Paths popup did not focus its editor")
	}
	tt.Type("src/底部 file.go")
	tt.Key(0, native.KeyEscape)
	if len(queries) != 2 || s.sides[0].draft.Author != "Top Developer" || s.sides[1].draft.Path != "src/底部 file.go" {
		t.Fatal("Editing drafts submitted a query or lost a criterion")
	}
	click("Date topic")
	if !tt.Focused("Comparison start date topic") {
		t.Fatal("Date popup did not focus the start date")
	}
	tt.Type("2026-11-01")
	click("Comparison end date topic")
	tt.Type("2026-11-28")
	click("Apply Comparison Filters topic")
	top := domain.ComparisonLogFilter{Author: "Top Developer", Since: "2026-11-01", Until: "2026-11-28"}
	if len(queries) != 3 || queries[2].Filter != top || s.filters[1] != (domain.ComparisonLogFilter{}) || s.sides[1].draft.Path != "src/底部 file.go" {
		t.Fatal("Applying top filters changed the bottom query or its draft")
	}
	click("Paths main")
	click("Apply Comparison Filters main")
	bottom := domain.ComparisonLogFilter{Path: "src/底部 file.go"}
	if len(queries) != 4 || queries[3].Filter != bottom || s.filters[0] != top {
		t.Fatal("Applying the bottom path changed the top filters")
	}
	click("User topic")
	click("Clear Comparison Filters topic")
	if len(queries) != 5 || queries[4].Filter != (domain.ComparisonLogFilter{}) || s.filters[1] != bottom {
		t.Fatal("Clearing the top filters changed the bottom filters")
	}
}

func TestCompactComparisonPagesAtEndAndRetries(t *testing.T) {
	a, r := compactComparisonFixture(t)
	var offsets []int
	var next func(domain.CommitLogPage, error)
	page := func(offset, count int, more bool) domain.CommitLogPage {
		commits := make([]domain.Commit, count)
		for i := range commits {
			n := offset + i + 1
			commits[i] = domain.Commit{Hash: fmt.Sprintf("%040x", n), Subject: fmt.Sprintf("Topic commit %d", n)}
		}
		return domain.CommitLogPage{Commits: commits, HasMore: more}
	}
	a.ReadRepositoryComparisonCommits = func(_ context.Context, _ string, c domain.RevisionComparison, offset, limit int, done func(domain.CommitLogPage, error)) {
		if limit != 100 {
			t.Fatalf("page limit = %d", limit)
		}
		if c.Left == r.Head {
			done(domain.CommitLogPage{Commits: []domain.Commit{{Hash: c.Left, Subject: "Main commit"}}}, nil)
			return
		}
		offsets = append(offsets, offset)
		if offset != 0 {
			next = done
			return
		}
		done(page(0, limit, true), nil)
	}
	a.run(compareCurrentBranch, commandTarget{source: "topic"})
	s := a.comparisonTarget(commandTarget{})
	tt := native.NewTester(a.View, 1440, 900)
	tt.Frame()
	if len(offsets) != 1 {
		t.Fatal("Loaded a second page before reaching the end")
	}
	if err := tt.Click("Comparison commit topic " + s.sides[0].commits[0].Hash); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, native.KeyEnd)
	tt.Frame()
	tt.Frame()
	if len(offsets) != 2 || offsets[1] != 100 || next == nil {
		t.Fatalf("Reaching the end did not load page 2: %v", offsets)
	}
	if _, ok := tt.Find("Reading commits…"); !ok {
		t.Fatal("Missing pagination progress")
	}
	if err := tt.Click("Cancel Branch Comparison topic"); err != nil {
		t.Fatal(err)
	}
	next(domain.CommitLogPage{}, errors.New("late result after cancellation"))
	tt.Frame()
	if len(offsets) != 2 || s.sides[0].message != "Commit query cancelled." {
		t.Fatalf("A cancelled request retried automatically or published a late result: %v %q", offsets, s.sides[0].message)
	}
	if err := tt.Click("Retry comparison commits topic"); err != nil {
		t.Fatal(err)
	}
	next(domain.CommitLogPage{}, errors.New("page unavailable"))
	tt.Frame()
	tt.Frame()
	if len(offsets) != 3 || offsets[2] != 100 || !strings.Contains(s.sides[0].message, "page unavailable") {
		t.Fatalf("Failed page retried automatically or did not expose the failure: %v %q", offsets, s.sides[0].message)
	}
	if err := tt.Click("Retry comparison commits topic"); err != nil {
		t.Fatal(err)
	}
	next(page(100, 100, true), nil)
	tt.Frame()
	tt.Frame()
	top, bottom := s.sides[0], s.sides[1]
	if len(offsets) != 4 || offsets[3] != 100 || len(top.commits) != 200 || !top.more || top.selected != 99 || len(bottom.commits) != 1 || bottom.selected != 0 {
		t.Fatalf("Retry lost commits, selection or direction isolation: %v, %d/%d, %d/%d", offsets, len(top.commits), len(bottom.commits), top.selected, bottom.selected)
	}
	if err := tt.Click("Comparison commit topic " + top.commits[99].Hash); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, native.KeyEnd)
	tt.Frame()
	if len(offsets) != 5 || offsets[4] != 200 {
		t.Fatalf("Reaching the new end did not load page 3: %v", offsets)
	}
	next(page(200, 1, false), nil)
	tt.Frame()
	if len(top.commits) != 201 || top.more || top.selected != 199 {
		t.Fatal("Last page was not appended with selection preserved")
	}
}

func TestCompactComparisonSwitchesFromMergeParentToSingleParent(t *testing.T) {
	a, r := compactComparisonFixture(t)
	left, prev := r.Refs["refs/heads/topic"], strings.Repeat("d", 40)
	firstParent, secondParent := strings.Repeat("e", 40), strings.Repeat("f", 40)
	a.ReadRepositoryComparisonCommits = func(_ context.Context, _ string, c domain.RevisionComparison, _, _ int, done func(domain.CommitLogPage, error)) {
		if c.Left == r.Head {
			done(domain.CommitLogPage{}, nil)
			return
		}
		done(domain.CommitLogPage{Commits: []domain.Commit{
			{Hash: left, Subject: "Merge", ParentHashes: []string{prev, secondParent}},
			{Hash: prev, Subject: "Previous", ParentHashes: []string{firstParent}},
		}}, nil)
	}
	a.ReadRepositoryRevisionChanges = func(_ context.Context, _, _ string, _ int, done func([]domain.File, error)) {
		done([]domain.File{{Path: "file.go", Status: "M"}}, nil)
	}
	var diffSource string
	a.ReadRepositoryFile = func(_ context.Context, _, source string, _ domain.File, _ func(domain.File, error)) {
		diffSource = source
	}
	a.run(compareCurrentBranch, commandTarget{source: "topic"})
	tt := native.NewTester(a.View, 1440, 900)
	if err := tt.Click("Parent 1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Parent 2"); !ok {
		t.Fatal("The merge parent did not change")
	}
	if err := tt.Click("Comparison commit topic " + prev); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("Comparison file topic file.go"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Show Diff"); err != nil {
		t.Fatal(err)
	}
	if want := (domain.RevisionComparison{Left: firstParent, Right: prev}).Source(); diffSource != want {
		t.Fatalf("Diff source = %q, want %q", diffSource, want)
	}
}

func TestCompactComparisonScreenshots(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			a, r := compactComparisonFixture(t)
			a.Layout.Dark = theme == "dark"
			a.Layout.Appearance.FollowSystem = false
			emptyTopic := false
			a.ReadRepositoryComparisonCommits = func(_ context.Context, _ string, c domain.RevisionComparison, _, _ int, done func(domain.CommitLogPage, error)) {
				if c.Filter.Author != "" || emptyTopic && c.Left != r.Head {
					done(domain.CommitLogPage{}, nil)
					return
				}
				if c.Filter.Path != "" {
					done(domain.CommitLogPage{}, errors.New("The comparison range could not be read."))
					return
				}
				subjects := []string{"Document the fixed comparison range", "Keep comparison selections independent", "Load the next page at the end of the list", "Use the selected parent for changed-file diffs", "Restore the comparison tab with its original tips"}
				commits := make([]domain.Commit, len(subjects))
				for i, subject := range subjects {
					commits[i] = domain.Commit{
						Hash: fmt.Sprintf("%040x", i+1), Subject: subject, Author: "Alex Chen", AuthorEmail: "alex@example.com",
						Timestamp: time.Date(2026, 11, 28-i, 10, 30, 0, 0, time.UTC),
					}
				}
				commits[0].Hash = c.Left
				if c.Left == r.Head {
					commits[0].Subject = "Refresh the repository toolbar"
				}
				for i := 0; i < len(commits)-1; i++ {
					commits[i].ParentHashes = []string{commits[i+1].Hash}
				}
				done(domain.CommitLogPage{Commits: commits}, nil)
			}
			a.ReadRepositoryComparisonChanges = func(_ context.Context, _ string, c domain.RevisionComparison, _ []string, done func([]domain.ComparisonChangeGroup, error)) {
				done([]domain.ComparisonChangeGroup{{
					Title: "Commit " + c.Left[:8], Source: c.Left,
					Files: []domain.File{{Path: "internal/ui/branch_comparison_view.go", Status: "M"}, {Path: "README.md", Status: "A"}},
				}}, nil)
			}
			a.ReadRepositoryFile = func(context.Context, string, string, domain.File, func(domain.File, error)) {}
			a.ReadRepositoryRevisionTree = func(context.Context, string, string, string, func(domain.RevisionTree, error)) {}
			a.run(compareCurrentBranch, commandTarget{source: "topic"})
			s := a.comparisonTarget(commandTarget{})
			tt := native.NewTester(a.View, windowWidth, windowHeight)
			capture := func(scene string) {
				t.Helper()
				tt.Frame()
				if dir := os.Getenv("VELA_SCREENSHOTS"); dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
					writeScreenshot(t, tt, filepath.Join(dir, "f1-comparison-"+theme+"-"+scene+".png"))
				}
			}
			capture("populated")
			for i, branch := range []string{"topic", "main"} {
				list, ok := tt.Find("Comparison commits " + branch)
				if !ok {
					t.Fatalf("Missing %s list", branch)
				}
				for _, commit := range s.sides[i].commits[:3] {
					row, ok := tt.Find("Comparison commit " + branch + " " + commit.Hash)
					if !ok || row.H != rowHeight || row.Y < list.Y || row.Y+row.H > list.Y+list.H {
						t.Fatalf("%s row %s is not fully visible: row=%+v list=%+v", branch, commit.Hash, row, list)
					}
				}
			}
			if err := tt.Click("User topic"); err != nil {
				t.Fatal(err)
			}
			capture("filter")
			tt.Key(0, native.KeyEscape)
			top := commandTarget{tabID: s.tabID, source: "0"}
			bottom := commandTarget{tabID: s.tabID, source: "1"}
			s.sides[0].draft.Author = "Unknown author"
			a.run(applyComparisonFilters, top)
			s.sides[1].draft.Path = "src/file.go"
			a.run(applyComparisonFilters, bottom)
			tt.Frame()
			if _, ok := tt.Find("No commits match the applied filters"); !ok {
				t.Fatal("Missing filtered empty state")
			}
			if _, ok := tt.Find("Retry comparison commits main"); !ok {
				t.Fatal("Missing failed page retry")
			}
			emptyTopic = true
			a.run(clearComparisonFilters, top)
			capture("empty-error")
			if _, ok := tt.Find("main contains all commits from topic"); !ok {
				t.Fatal("Missing branch-specific empty state")
			}
			emptyTopic = false
			a.run(clearComparisonFilters, top)
			a.run(clearComparisonFilters, bottom)
			tt.Frame()
			left, _ := tt.Find("Comparison toolbar topic")
			right, _ := tt.Find("Changed Files topic")
			x, y := (left.X+left.W+right.X)/2, left.Y+left.H+rowHeight
			tt.Press(x, y)
			tt.Move(x-34, y)
			tt.Release(x-34, y)
			split := s.sides[0].split
			if split >= comparisonPaneSplit {
				t.Fatalf("Comparison split did not resize: %g", split)
			}
			a.Layout.HideCommit, a.Layout.HideGit = true, true
			tt.SetSize(1280, 800)
			a.run(restoreLayout, commandTarget{})
			tt.SetSize(windowWidth, windowHeight)
			if a.Layout.HideCommit || a.Layout.HideGit || s.sides[0].split != split || a.comparisonTarget(commandTarget{}) != s {
				t.Fatal("Hiding and restoring tool windows lost the comparison or its split")
			}
		})
	}
}
