package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	native "github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

func structuredLogFixture(t *testing.T) (*Workspace, *native.Tester, *[]domain.CommitLogSnapshot) {
	t.Helper()
	a, tt := logFixture(t, true)
	repo := &a.Model.Active().Repository
	main, nativeBranch, apiBranch := strings.Repeat("a", 40), strings.Repeat("d", 40), strings.Repeat("e", 40)
	repo.Branches = []string{"main", "feature/native-ui", "feature/api", "origin/main", "refs/tags/v1.0"}
	repo.LogSnapshot.Tips = []string{main, nativeBranch, apiBranch}
	repo.LogSnapshot.Refs = map[string][]string{main: {"main", "origin/main"}, nativeBranch: {"feature/native-ui"}, apiBranch: {"feature/api"}}
	repo.History[0].Timestamp = time.Date(2026, 11, 10, 16, 0, 0, 0, time.UTC)
	a.repo().rebuildCommitLog(*repo)
	requests := &[]domain.CommitLogSnapshot{}
	a.ReadRepositoryLog = func(_ context.Context, _ string, snapshot domain.CommitLogSnapshot, _, _ int, done func(domain.CommitLogPage, error)) {
		*requests = append(*requests, snapshot)
		done(domain.CommitLogPage{}, nil)
	}
	a.ReadRepositoryLogFilters = func(_ context.Context, _ string, _ domain.CommitLogSnapshot, done func(domain.CommitLogFilterData, error)) {
		done(domain.CommitLogFilterData{
			CurrentUser: domain.CommitLogUser{Name: "Vela Test", Email: "vela@example.test"},
			Users: []domain.CommitLogUser{
				{Name: "Alice [One]", Email: "alice+one@example.test"},
				{Name: "Bob", Email: "bob@example.test"},
				{Name: "Unloaded Author", Email: "unloaded@example.test"},
			},
			Paths: []string{"dir/literal[1] 空格.txt", "dir/other.txt", "archive/old.txt"},
		}, nil)
	}
	tt.Frame()
	return a, tt, requests
}

func TestLogStructuredFilterSelectors(t *testing.T) {
	a, tt, requests := structuredLogFixture(t)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("Branch")
	if err := tt.ChooseMenuItem("Select…"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Search branches") || !tt.HasText("feature/native-ui") {
		t.Fatal("Branch Select did not open a searchable repository selector")
	}
	click("Add feature/api to favorites")
	click("Select Branch feature/api")
	click("Select Branch feature/native-ui")
	click("Apply Branch filter")
	if len(*requests) != 1 || !slices.Equal(a.repo().logBranches, []string{"feature/api", "feature/native-ui"}) {
		t.Fatalf("Branch multi-select was not applied: %+v %+v", a.repo().logBranches, *requests)
	}
	gotTips := slices.Clone((*requests)[0].Tips)
	slices.Sort(gotTips)
	if !slices.Equal(gotTips, []string{strings.Repeat("d", 40), strings.Repeat("e", 40)}) {
		t.Fatalf("Branch refs were not resolved to independent fixed tips: %v", gotTips)
	}
	click("Branch")
	if !slices.Contains(tt.Menu(), "Recent") || !slices.Contains(tt.Menu(), "Favorites") {
		t.Fatalf("Branch recents/favorites missing: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem("Favorites", "feature/api"); err != nil {
		t.Fatal(err)
	}
	if len(*requests) != 2 || !slices.Equal((*requests)[1].Tips, []string{strings.Repeat("e", 40)}) {
		t.Fatal("favorite Branch preset did not use the existing Log reader")
	}

	click("User")
	if err := tt.ChooseMenuItem("Select…"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Unloaded Author") || !a.repo().logFilterDataLoaded {
		t.Fatal("User candidates came only from loaded rows")
	}
	click("Cancel User filter")
	click("User")
	if err := tt.ChooseMenuItem("me"); err != nil {
		t.Fatal(err)
	}
	me := domain.CommitLogUser{Name: "Vela Test", Email: "vela@example.test"}
	if len(*requests) != 3 || !slices.Equal((*requests)[2].Authors, []domain.CommitLogUser{me}) {
		t.Fatalf("me did not resolve to the real Git identity: %+v", *requests)
	}
	click("Clear User filter")
	click("User")
	if err := tt.ChooseMenuItem("Select…"); err != nil {
		t.Fatal(err)
	}
	click("Select User Bob")
	click("Search users")
	tt.Type("alice")
	tt.Key(0, native.KeyDown)
	tt.Key(0, native.KeySpace)
	beforeKeyboardApply := len(*requests)
	tt.Key(native.Cmd, native.KeyEnter)
	if len(*requests) != beforeKeyboardApply+1 {
		t.Fatalf("keyboard User selection did not apply: %d", len(*requests))
	}
	authors := (*requests)[len(*requests)-1].Authors
	if !slices.Contains(authors, domain.CommitLogUser{Name: "Alice [One]", Email: "alice+one@example.test"}) ||
		!slices.Contains(authors, domain.CommitLogUser{Name: "Bob", Email: "bob@example.test"}) || slices.Contains(authors, me) {
		t.Fatalf("User multi-select lost selections or retained a cleared me filter: %+v", authors)
	}
	click("User")
	if !slices.Contains(tt.Menu(), "Recent") {
		t.Fatal("applied User group was not remembered")
	}
	tt.CloseMenu()
}

func TestLogStructuredDateAndPaths(t *testing.T) {
	a, tt, requests := structuredLogFixture(t)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("Date")
	if !slices.Equal(tt.Menu(), []string{"Select…", "Last 24 hours", "Last 7 days"}) {
		t.Fatalf("Date preset menu order: %v", tt.Menu())
	}
	click("Select…")
	if !tt.HasText("Select Period") {
		t.Fatal("Date Select did not open Select Period")
	}
	click("Last 7 days")
	click("Cancel date filter")
	if len(*requests) != 0 || a.repo().logDate.preset != "" {
		t.Fatal("canceling Select Period applied its draft")
	}
	click("Date")
	click("Select…")
	click("Last 7 days")
	click("Apply date filter")
	if len(*requests) != 1 || a.repo().logDate.preset != logDateWeek {
		t.Fatal("Select Period Apply did not start a Git query")
	}
	latest := a.Model.Active().Repository.History[0].Timestamp
	if !(*requests)[0].After.Equal(latest.Add(-7*24*time.Hour)) || !(*requests)[0].Before.Equal(latest.Add(time.Minute)) {
		t.Fatalf("Date query used the wrong Log time base: %+v", (*requests)[0])
	}
	click("Date")
	click("Last 24 hours")
	if len(*requests) != 2 || !(*requests)[1].After.Equal(latest.Add(-24*time.Hour)) {
		t.Fatal("Last 24 hours did not apply directly")
	}

	click("Paths")
	if slices.Contains(tt.Menu(), "Roots") || slices.Contains(tt.Menu(), a.Model.Active().Repository.Name) {
		t.Fatalf("single-repository Paths menu contains a root switch: %v", tt.Menu())
	}
	click("Select…")
	tt.Type("../outside")
	tt.Key(native.Cmd, native.KeyEnter)
	if !tt.HasText("choose literal repository-relative") || len(*requests) != 2 {
		t.Fatal("unsafe path input reached the Log reader")
	}
	tt.Key(native.Cmd, native.KeyA)
	tt.Type(`dir\literal[1] 空格.txt`)
	tt.Key(native.Cmd, native.KeyEnter)
	if len(*requests) != 3 || !slices.Equal((*requests)[2].Paths, []string{"dir/literal[1] 空格.txt"}) {
		t.Fatalf("path editor did not normalize and query the path: %+v", *requests)
	}
	click("Paths")
	click("Select in Tree…")
	if !tt.HasText("Select Paths to Filter by") || !tt.HasText("archive") {
		t.Fatal("path tree omitted queried historical paths")
	}
	click("Select path archive")
	click("Select path dir")
	click("Apply path tree filter")
	if len(*requests) != 4 || !slices.Equal((*requests)[3].Paths, []string{"archive", "dir"}) {
		t.Fatalf("checked path tree selection was not applied: %+v", (*requests)[3])
	}
	if (*requests)[3].After.IsZero() || len((*requests)[3].Authors) != 0 {
		t.Fatal("Paths query did not preserve the Date filter or invent a User filter")
	}
}

func TestLogFilterDataLateResultIsIgnored(t *testing.T) {
	a, tt, _ := structuredLogFixture(t)
	var requestContext context.Context
	var finish func(domain.CommitLogFilterData, error)
	a.ReadRepositoryLogFilters = func(ctx context.Context, _ string, _ domain.CommitLogSnapshot, done func(domain.CommitLogFilterData, error)) {
		requestContext, finish = ctx, done
	}
	if err := tt.Click("User"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Select…"); err != nil {
		t.Fatal(err)
	}
	a.run(selectRepo, commandTarget{index: 0})
	if requestContext.Err() != context.Canceled {
		t.Fatal("switching repositories did not cancel candidate loading")
	}
	finish(domain.CommitLogFilterData{CurrentUser: domain.CommitLogUser{Name: "Stale"}}, nil)
	tt.Frame()
	if a.repo().logFilterDataLoaded || a.Model.Active().Repository.Root != "" {
		t.Fatal("late candidate data crossed repository identity")
	}
}

func TestLogFilterDataErrorRetries(t *testing.T) {
	a, tt, _ := structuredLogFixture(t)
	calls := 0
	a.ReadRepositoryLogFilters = func(_ context.Context, _ string, _ domain.CommitLogSnapshot, done func(domain.CommitLogFilterData, error)) {
		calls++
		if calls == 1 {
			done(domain.CommitLogFilterData{}, errors.New("fixture failure"))
			return
		}
		done(domain.CommitLogFilterData{Users: []domain.CommitLogUser{{Name: "Repository User", Email: "user@example.test"}}}, nil)
	}
	if err := tt.Click("User"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Select…"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Could not load Log filter choices · fixture failure") {
		t.Fatal("candidate query error was not visible")
	}
	if err := tt.Click("Retry Log filter choices"); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || !a.repo().logFilterDataLoaded || !tt.HasText("Repository User") {
		t.Fatal("candidate retry did not replace the error with repository choices")
	}
}

func TestLogFirstParentToggleCancelsFrozenQuery(t *testing.T) {
	a, tt, _ := structuredLogFixture(t)
	var queryContext context.Context
	a.ReadRepositoryLog = func(ctx context.Context, _ string, snapshot domain.CommitLogSnapshot, _, _ int, _ func(domain.CommitLogPage, error)) {
		queryContext = ctx
		if !snapshot.FirstParent || len(snapshot.Tips) != 1 || snapshot.Tips[0] != strings.Repeat("a", 40) {
			t.Fatalf("First Parent query escaped the current fixed tip: %+v", snapshot)
		}
	}
	if err := tt.Click("Log Sort"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("First Parent"); err != nil {
		t.Fatal(err)
	}
	if queryContext == nil || !a.searchingMainLog() {
		t.Fatal("First Parent did not use the repository Log query")
	}
	if err := tt.Click("Log Sort"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("First Parent"); err != nil {
		t.Fatal(err)
	}
	if queryContext.Err() != context.Canceled || a.searchingMainLog() {
		t.Fatal("turning First Parent off left its old query active")
	}
}

func TestLogDateUnavailableKeepsStableDisabledSlot(t *testing.T) {
	a, tt, _ := structuredLogFixture(t)
	a.Model.Active().Repository.History = nil
	tt.Frame()
	date, ok := tt.Access("Date")
	if !ok || !date.Disabled || date.Description != "No commit time is available" {
		t.Fatalf("Date without a history time base: %+v, %v", date, ok)
	}
}

func TestLogStructuredFilterScreenshots(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			layout := application.DefaultLayout()
			layout.Dark, layout.Appearance.FollowSystem = theme == "dark", false
			a := New(application.New(), layout)
			a.repo().logFavorites = map[string]bool{"feature/native-ui": true}
			tt := native.NewTester(a.View, windowWidth, windowHeight)
			capture := func(scene string) {
				t.Helper()
				tt.Frame()
				if dir := os.Getenv("VELA_SCREENSHOTS"); dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
					writeScreenshot(t, tt, filepath.Join(dir, "f3-log-"+theme+"-"+scene+".png"))
				}
			}
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			click("Branch")
			click("Select…")
			capture("branch")
			click("Cancel Branch filter")
			click("User")
			click("Select…")
			capture("user")
			click("Cancel User filter")
			click("Date")
			capture("date-menu")
			click("Select…")
			capture("date-period")
			click("Cancel date filter")
			click("Paths")
			click("Select…")
			capture("paths-editor")
			click("Cancel Paths filter")
			click("Paths")
			click("Select in Tree…")
			capture("paths-tree")
		})
	}
}
