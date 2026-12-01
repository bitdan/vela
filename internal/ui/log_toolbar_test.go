package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	native "github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

func TestMainLogToolbarOverflowKeepsFiltersAndCommands(t *testing.T) {
	a := New(application.New(), application.DefaultLayout())
	tt := native.NewTester(a.View, windowWidth, windowHeight)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	a.Layout.Log = 18
	tt.Frame()
	click("More Log Actions")
	if !slices.Contains(tt.Menu(), "Refresh Log") || !slices.Contains(tt.Menu(), "Go To Hash/Branch/Tag") {
		t.Fatalf("right-side actions were lost in overflow: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem("Cherry-Pick"); err == nil {
		t.Fatal("overflow bypassed the Cherry-Pick disable reason")
	}
	tt.CloseMenu()
	click("More Log Actions")
	if err := tt.ChooseMenuItem("Date"); err != nil {
		t.Fatal(err)
	}
	click("Last 7 days")
	if a.repo().logDate.preset != logDateWeek {
		t.Fatal("overflow did not apply the date preset")
	}
	click("More Log Actions")
	if err := tt.ChooseMenuItem("Paths"); err != nil {
		t.Fatal(err)
	}
	click("Select…")
	if !tt.Focused("Filter by path") {
		t.Fatal("overflow did not open the existing path editor")
	}
	tt.Key(0, native.KeyEscape)
	click("More Log Actions")
	if err := tt.ChooseMenuItem("Go To Hash/Branch/Tag"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Hash, branch or tag") {
		t.Fatal("overflow did not open the reference navigator")
	}
	tt.Type("main")
	tt.Key(0, native.KeyEnter)
	if tt.HasText("Enter hash or branch/tag name:") {
		t.Fatal("navigation did not dismiss the popup")
	}
	a.Layout.Log = 4
	tt.Frame()
	click("More Log Actions")
	if err := tt.ChooseMenuItem("Focus Log Text Filter"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Filter commits") {
		t.Fatal("the search field was unreachable in a collapsed Log")
	}
	tt.Type("only outside the log")
	tt.Key(0, native.KeyEnter)
	if a.repo().logText.filter.Text != "only outside the log" {
		t.Fatal("the collapsed search field did not apply the draft")
	}
	tt.Key(0, native.KeyEscape)
	a.Layout.Log = application.DefaultLayout().Log
	tt.Frame()
	bar, _ := tt.Find("Log toolbar")
	last, ok := tt.Find("Go To Hash/Branch/Tag")
	if !ok || last.W != logActionSize || last.H != logActionSize || last.X+last.W != bar.X+bar.W {
		t.Fatalf("restored action should be the right-aligned 22px button: bar=%+v action=%+v", bar, last)
	}
}

func TestBranchSearchKeyboardAndExpansionRestore(t *testing.T) {
	a := New(application.New(), application.DefaultLayout())
	tt := native.NewTester(a.View, windowWidth, windowHeight)
	clickFolderArrow(t, tt, "Branch folder Local/feature")
	if err := tt.Click("HEAD (Current Branch)"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Branches list") || a.Model.Active().Branch != a.Model.Active().Repository.CurrentBranch {
		t.Fatal("HEAD is not a selectable tree row")
	}
	if err := tt.RightClick("HEAD (Current Branch)"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tt.Menu(), "New Branch from 'main'…") || slices.Contains(tt.Menu(), "Checkout") {
		t.Fatalf("wrong HEAD context: %v", tt.Menu())
	}
	tt.CloseMenu()
	tt.Type("nui")
	if !tt.Focused("Filter branches") || a.repo().branchQuery != "nui" || !outlineContains(&a.repo().branchResults, "feature/native-ui") {
		t.Fatal("tree typing did not focus the field or match a non-contiguous fragment")
	}
	if err := tt.Click("Clear branch search"); err != nil {
		t.Fatal(err)
	}
	if a.repo().branchQuery != "" || outlineContains(&a.repo().branches, "feature/native-ui") {
		t.Fatal("inline clear changed the original expansion")
	}
	a.Layout.HideBranches = true
	tt.Frame()
	a.Layout.HideBranches = false
	tt.Frame()
	if outlineContains(&a.repo().branches, "feature/native-ui") || !tt.HasText("HEAD (Current Branch)") {
		t.Fatal("hiding and restoring branches lost the original outline")
	}
}

func TestMainLogSearchRetryAndEmpty(t *testing.T) {
	a, tt := logFixture(t, true)
	try := 0
	a.ReadRepositoryLog = func(_ context.Context, _ string, _ domain.CommitLogSnapshot, _, _ int, done func(domain.CommitLogPage, error)) {
		try++
		if try == 1 {
			done(domain.CommitLogPage{}, errors.New("fixture failure"))
		} else {
			done(domain.CommitLogPage{}, nil)
		}
	}
	if err := tt.Click("Filter commits"); err != nil {
		t.Fatal(err)
	}
	tt.Type("unmatched")
	tt.Key(0, native.KeyEnter)
	if !tt.HasText("Could not load commits · fixture failure") || tt.HasText("No matching commits") {
		t.Fatal("failed and empty queries look alike")
	}
	if err := tt.Click("Load More Commits"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("No matching commits") || try != 2 {
		t.Fatal("retry did not restart the failed query")
	}
}

func TestMainLogAlignmentScreenshots(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			layout := application.DefaultLayout()
			layout.Dark, layout.Appearance.FollowSystem = theme == "dark", false
			a := New(application.New(), layout)
			tt := native.NewTester(a.View, windowWidth, windowHeight)
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			capture := func(scene string) {
				t.Helper()
				tt.Frame()
				if dir := os.Getenv("VELA_SCREENSHOTS"); dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
					writeScreenshot(t, tt, filepath.Join(dir, "f2-main-log-"+theme+"-"+scene+".png"))
				}
			}
			capture("idle")
			click("Filter commits")
			tt.Type("ui")
			tt.Key(0, native.KeyEnter)
			click("Branch")
			tt.Type("feat nat")
			tt.Key(0, native.KeyEnter)
			button, found := tt.Find("Active Branch filter")
			if !found || button.W > logFilterValueWidth {
				t.Fatalf("active value was not capped: %+v", button)
			}
			capture("active")
			click("Clear Branch filter")
			if len(a.repo().logBranches) != 0 {
				t.Fatal("clear left a Branch constraint active")
			}
			click("Filter branches")
			tt.Type("native-ui")
			if !outlineContains(&a.repo().branchResults, "feature/native-ui") {
				t.Fatal("branch search row is missing")
			}
			capture("branches")
		})
	}
}

func TestMainLogTextSearchUsesFrozenPages(t *testing.T) {
	a, tt := logFixture(t, true)
	index := a.Model.Index
	old := domain.Commit{Hash: strings.Repeat("b", 40), Subject: "Older result", Body: "Needle in body"}
	type request struct {
		ctx   context.Context
		query domain.CommitLogTextFilter
		done  func(domain.CommitLogPage, error)
	}
	var requests []request
	a.ReadRepositoryLog = func(ctx context.Context, root string, s domain.CommitLogSnapshot, offset, limit int, done func(domain.CommitLogPage, error)) {
		if root != a.Model.Active().Repository.Root || !slices.Equal(s.Tips, a.Model.Active().Repository.LogSnapshot.Tips) || offset != 0 || limit != 500 {
			t.Fatal("wrong query identity")
		}
		requests = append(requests, request{ctx, s.Text, done})
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("Filter commits")
	tt.Type("Needle")
	if len(requests) != 0 {
		t.Fatal("typing launched a query")
	}
	tt.Key(0, native.KeyEnter)
	if len(requests) != 1 || requests[0].query.Text != "Needle" || !tt.HasText("Searching commits…") {
		t.Fatalf("Enter did not apply the draft: %+v", requests)
	}
	tt.Key(native.Cmd, native.KeyA)
	tt.Type("body")
	click("Filter branches")
	if len(requests) != 2 || requests[1].query.Text != "body" || requests[0].ctx.Err() != context.Canceled {
		t.Fatal("blur did not replace the old query")
	}
	requests[0].done(domain.CommitLogPage{Commits: []domain.Commit{{Hash: strings.Repeat("c", 40), Subject: "Stale result"}}}, nil)
	requests[1].done(domain.CommitLogPage{Commits: []domain.Commit{old}}, nil)
	tt.Frame()
	if tt.HasText("Stale result") || !tt.HasText(old.Subject) || len(a.Model.Active().Repository.History) != 1 {
		t.Fatal("result replaced ordinary history or installed a stale page")
	}
	click(old.Subject)
	if entry, ok := a.operationCommit(commandTarget{}); !ok || entry.Hash != old.Hash || !tt.HasText(old.Body) {
		t.Fatal("search result did not become the selected commit and supply its details")
	}
	click("Log Search Options")
	if err := tt.ChooseMenuItem("Regex"); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 3 || !requests[2].query.Regex {
		t.Fatal("Regex did not reapply the filter")
	}
	click("Log Search Options")
	if err := tt.ChooseMenuItem("Match Case"); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 4 || !requests[3].query.MatchCase {
		t.Fatal("Match Case did not reapply the filter")
	}
	click("Clear text filter")
	if requests[3].ctx.Err() != context.Canceled || !tt.HasText("Newest") {
		t.Fatal("clear did not cancel the query and restore ordinary history")
	}
	click("Log Search History")
	if !slices.Contains(tt.Menu(), "Needle") {
		t.Fatal("submitted text was not in history")
	}
	if err := tt.ChooseMenuItem("Needle"); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 5 || requests[4].query.Text != "Needle" || !requests[4].query.MatchCase || !requests[4].query.Regex {
		t.Fatal("recalled text did not use the selected options")
	}
	a.run(selectRepo, commandTarget{index: 0})
	if requests[4].ctx.Err() != context.Canceled {
		t.Fatal("switching repositories did not cancel the search")
	}
	requests[4].done(domain.CommitLogPage{Commits: []domain.Commit{old}}, nil)
	tt.Frame()
	if tt.HasText(old.Body) {
		t.Fatal("the previous repository's result leaked into the active one")
	}
	if s := a.Model.Sessions[index]; s.Working != "working" || s.Staged != "staged" || len(a.repos[index].tabs) != 1 {
		t.Fatal("search disturbed another panel")
	}
}

func TestLogFilterPopupsSwitchWithoutOverlap(t *testing.T) {
	a := New(application.New(), application.DefaultLayout())
	tt := native.NewTester(a.View, 1440, 900)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("User")
	if !tt.HasText("Select…") || !tt.HasText("me") || !tt.Focused("User filter actions") {
		t.Fatal("user menu did not open")
	}
	click("Date")
	if !tt.HasText("Select…") || !tt.HasText("Last 7 days") || tt.HasText("User filter actions") {
		t.Fatal("Date and User did not switch cleanly")
	}
	click("Last 7 days")
	click("Paths")
	if tt.HasText("Select Period") || !tt.HasText("Select in Tree…") || tt.HasText("Date filter actions") {
		t.Fatal("Paths and Date did not switch cleanly")
	}
	click("Select…")
	if !tt.Focused("Filter by path") || tt.HasText("Paths filter actions") {
		t.Fatal("path editor overlapped its menu")
	}
	click("Date")
	if tt.HasText("Filter by path") || !tt.HasText("Last 24 hours") {
		t.Fatal("Date overlapped the path editor")
	}
	if a.repo().logDate.preset != logDateWeek {
		t.Fatal("switching filters cleared the applied date range")
	}
	tt.Key(0, native.KeyEscape)
	if tt.HasText("Date filter actions") {
		t.Fatal("Escape left the date menu open")
	}
	click("Date")
	click("User")
	if tt.HasText("Select Period") || !tt.HasText("me") || tt.HasText("Date filter actions") {
		t.Fatal("User and Date did not switch cleanly")
	}
	if date, ok := tt.Access("Date"); !ok || date.Expanded {
		t.Fatal("Date button remained expanded after switching to User")
	}
	click("me")
	click("Date")
	click("Last 7 days")
	click("Paths")
	click("Select…")
	click("Log Sort")
	if tt.HasText("Filter by path") || !slices.Contains(tt.Menu(), "By Commit Date") {
		t.Fatal("sorting menu overlapped the path editor")
	}
	if !slices.Equal(a.repo().logUsers, []domain.CommitLogUser{{Name: "Lin", Email: "lin@example.test"}}) || a.repo().logDate.preset != logDateWeek {
		t.Fatal("switching popups cleared the applied filters")
	}
}

func TestLogToolbarOptions(t *testing.T) {
	a := New(application.New(), application.DefaultLayout())
	tt := native.NewTester(a.View, 1440, 900)
	if err := tt.Click("Log Sort"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("No Merges"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText(a.Model.Active().Repository.History[2].Subject) {
		t.Fatal("merge remained visible")
	}
	if err := tt.Click("Log View Options"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Columns", "Author"); err != nil {
		t.Fatal(err)
	}
	if !a.repo().logView.hideAuthor {
		t.Fatal("author column remained visible")
	}
	if button, ok := tt.Access("Cherry-Pick"); !ok || !button.Disabled {
		t.Fatal("real Cherry-Pick was enabled")
	}
	if err := tt.Click("Branch"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("HEAD") || !tt.HasText("Local") || !tt.Focused("Branch filter actions") {
		t.Fatal("Branch actions omitted HEAD or Local")
	}
	tt.Key(0, native.KeyEscape)
	if err := tt.Click("Date"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Last 24 hours"); err != nil {
		t.Fatal(err)
	}
	if a.repo().logDate.preset != "Last 24 hours" {
		t.Fatal("date preset not selected")
	}
	if err := tt.Click("Paths"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Select in Tree…"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Select path go.mod"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Apply path tree filter"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.repo().logPaths, []string{"go.mod"}) || len(a.repo().filteredLog) == 0 || len(a.repo().filteredLog) >= 24 {
		t.Fatal("path and date filters did not combine")
	}
}

func TestLogDateRangeAndColumns(t *testing.T) {
	a := New(application.New(), application.DefaultLayout())
	tt := native.NewTester(a.View, 1440, 900)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	branches, okBranches := tt.Find("Filter branches")
	log, okLog := tt.Find("Filter commits")
	if !okBranches || !okLog || branches.Y != log.Y {
		t.Fatalf("branch and log filters are not aligned: %v, %v", branches, log)
	}
	first := a.Model.Active().Repository.History[0]
	author, okAuthor := tt.Find("Commit author " + first.Hash)
	graph, okGraph := tt.Find("Commit graph " + first.Hash)
	date, okDate := tt.Find("Commit date " + first.Hash)
	if !okAuthor || !okGraph || !okDate || !(author.X < graph.X && graph.X < date.X) {
		t.Fatal("expected author on the left, followed by the graph, with date on the right")
	}
	click("Date")
	click("Select…")
	click("After")
	tt.Key(0, native.KeyEscape)
	if a.repo().logDate.preset != "" {
		t.Fatal("cancel applied the draft")
	}
	click("Date")
	click("Last 7 days")
	click("Date")
	click("Select…")
	click("Before date")
	click("November 2, 2026")
	if apply, ok := tt.Access("Apply date filter"); !ok || !apply.Disabled {
		t.Fatal("an inverted date range was accepted")
	}
	click("Before date")
	click("November 9, 2026")
	click("Apply date filter")
	if r := a.repo(); r.logDate.preset != logDateCustom || len(r.filteredLog) == 0 || r.filteredLog[0] < 1 {
		t.Fatal("custom range did not exclude the latest commit")
	}
	click("Date")
	click("Select…")
	click("End follows latest commit")
	click("Apply date filter")
	if r := a.repo(); !r.logDate.followLatest || len(r.filteredLog) == 0 || r.filteredLog[0] != 0 {
		t.Fatal("following the latest commit did not extend the end")
	}
	click("Date")
	click("Select…")
	click("After")
	click("Before")
	if apply, ok := tt.Access("Apply date filter"); !ok || !apply.Disabled {
		t.Fatal("an empty Select Period can be confirmed")
	}
	tt.Key(0, native.KeyEscape)
	click("Clear Date filter")
	if a.repo().logDate.preset != "" {
		t.Fatal("clearing Date left an active date filter")
	}
}
