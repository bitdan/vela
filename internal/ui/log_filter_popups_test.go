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
	repo.RemoteBranches = map[string]bool{"origin/main": true}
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
	// The Branches panel has its own Local group and reference labels.
	a.Layout.HideBranches = true
	tt.Frame()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("Branch")
	if !tt.Focused("Branch filter actions") || tt.HasText("Filter speed search") {
		t.Fatal("Branch should open focused on its actions before speed search")
	}
	requireLogFilterOrder(t, tt, "Select…", "HEAD", "Local", "origin/...")
	tt.Type("native feature")
	tt.Key(0, native.KeyEnter)
	if !tt.HasText("No matching actions") || len(*requests) != 0 {
		t.Fatal("Branch matched the search terms out of order or applied an empty result")
	}
	tt.Key(0, native.KeyEscape)
	click("Local")
	if !tt.Focused("Local filter actions") || !tt.HasText("feature/native-ui") {
		t.Fatal("Branch local group did not open a focused submenu")
	}
	click("Add feature/api to favorites")
	if !a.repo().logFavorites["feature/api"] || len(*requests) != 0 {
		t.Fatal("the star must update favorites without applying a Branch filter")
	}
	tt.Key(0, native.KeyEscape)
	if !tt.Focused("Branch filter actions") || tt.HasText("Local filter actions") {
		t.Fatal("Escape did not return from the Branch submenu")
	}
	click("Select…")
	if !tt.Focused("Filter by branch") {
		t.Fatal("Branch Select did not focus the multi-line editor")
	}
	tt.Type("feature/ap")
	tt.Key(0, native.KeyTab)
	tt.Key(0, native.KeyEnter)
	tt.Type("feature/nat")
	click("feature/native-ui")
	if len(*requests) != 0 {
		t.Fatal("inserting completion applied the draft")
	}
	tt.Key(native.Cmd, native.KeyEnter)
	if len(*requests) != 1 || !slices.Equal(a.repo().logBranches, []string{"feature/api", "feature/native-ui"}) {
		t.Fatalf("Branch multi-select was not applied: %+v %+v", a.repo().logBranches, *requests)
	}
	gotTips := slices.Clone((*requests)[0].Tips)
	slices.Sort(gotTips)
	if !slices.Equal(gotTips, []string{strings.Repeat("d", 40), strings.Repeat("e", 40)}) {
		t.Fatalf("Branch refs were not resolved to independent fixed tips: %v", gotTips)
	}
	click("Branch")
	requireLogFilterOrder(t, tt, "Select…", "Recent", "Favorites", "HEAD", "feature/api", "Local")
	click("Recent")
	click("feature/api|feature/native-ui")
	if len(*requests) != 2 || !slices.Equal((*requests)[1].Tips, (*requests)[0].Tips) {
		t.Fatal("the Branch recent group lost its fixed tips")
	}
	click("Branch")
	tt.Type("feat ap")
	tt.Key(native.Cmd, native.KeyEnter)
	if len(*requests) != 2 {
		t.Fatal("Ctrl+Enter applied an action list")
	}
	tt.Key(0, native.KeyEnter)
	if len(*requests) != 3 || !slices.Equal((*requests)[2].Tips, []string{strings.Repeat("e", 40)}) {
		t.Fatal("favorite Branch preset did not use the existing Log reader")
	}

	click("User")
	if !tt.Focused("User filter actions") || tt.HasText("Unloaded Author") {
		t.Fatal("User should initially show only Select, me and recents")
	}
	tt.Type("unmatched user action")
	tt.Key(0, native.KeyEnter)
	if !tt.HasText("No matching actions") || len(*requests) != 3 {
		t.Fatal("User confirmed an empty search")
	}
	tt.Key(0, native.KeyEscape)
	tt.Type("unlo auth")
	if !tt.HasText("Unloaded Author") || !a.repo().logFilterDataLoaded {
		t.Fatal("User candidates came only from loaded rows")
	}
	tt.Key(0, native.KeyEscape)
	click("me")
	me := domain.CommitLogUser{Name: "Vela Test", Email: "vela@example.test"}
	if len(*requests) != 4 || !slices.Equal((*requests)[3].Authors, []domain.CommitLogUser{me}) {
		t.Fatalf("me did not resolve to the real Git identity: %+v", *requests)
	}
	click("Clear User filter")
	click("User")
	click("Select…")
	if !tt.Focused("Filter by user") {
		t.Fatal("User Select did not focus the multi-line editor")
	}
	tt.Type("Bob|ali")
	tt.Key(0, native.KeyEnter)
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
	if !tt.HasText("Recent") {
		t.Fatal("applied User group was not remembered")
	}
	click("Select…")
	tt.Key(native.Cmd, native.KeyA)
	tt.Type("Ali")
	tt.Key(0, native.KeyEscape)
	if !tt.Focused("Filter by user") || tt.HasText("User completion") {
		t.Fatal("Escape did not close only completion and retain the draft")
	}
	tt.Key(0, native.KeyEscape)
	if !tt.Focused("User") || !slices.Equal(a.repo().logUsers, authors) {
		t.Fatal("canceling the User draft applied it or lost the toolbar focus")
	}
}

func requireLogFilterOrder(t *testing.T, tt *native.Tester, labels ...string) {
	t.Helper()
	var last float32 = -1
	for _, label := range labels {
		if row, ok := tt.Find(label); !ok || row.Y <= last {
			t.Fatalf("wrong action order %v at %q (%+v, present %v)", labels, label, row, ok)
		} else {
			last = row.Y
		}
	}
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
	requireLogFilterOrder(t, tt, "Select…", "Last 24 hours", "Last 7 days")
	if !tt.Focused("Date filter actions") {
		t.Fatal("Date action list lacks keyboard focus")
	}
	tt.Type("unmatched date action")
	tt.Key(0, native.KeyEnter)
	if !tt.HasText("No matching actions") || len(*requests) != 0 {
		t.Fatal("Date confirmed an empty search")
	}
	tt.Key(0, native.KeyEscape)
	if menu := a.repo().logFilterMenu; menu == nil || menu.main.query != "" || !tt.Focused("Date filter actions") || menu.main.selected != 0 {
		t.Fatalf("clearing Date search did not restore the focused list's first action: menu open %v, focus %v, Select visible %v",
			menu != nil, tt.Focused("Date filter actions"), tt.HasText("Select…"))
	}
	tt.Key(0, native.KeyEnter)
	if !tt.HasText("Select Period") || !tt.Focused("After") {
		t.Fatalf("Date Select did not open focused Select Period: dialog %v, focus %v, queries %d",
			tt.HasText("Select Period"), tt.Focused("After"), len(*requests))
	}
	click("After")
	tt.Key(0, native.KeyEscape)
	if len(*requests) != 0 || a.repo().logDate.preset != "" {
		t.Fatal("canceling Select Period applied its draft")
	}
	click("Date")
	click("Last 7 days")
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
	requireLogFilterOrder(t, tt, "Select…", "Select in Tree…")
	if !tt.Focused("Paths filter actions") || tt.HasText("Roots") {
		t.Fatal("single-repository Paths popup should focus the action list and omit Roots")
	}
	tt.Type("unmatched path action")
	tt.Key(0, native.KeyEnter)
	if !tt.HasText("No matching actions") || len(*requests) != 2 {
		t.Fatal("Paths confirmed an empty search")
	}
	tt.Key(0, native.KeyEscape)
	click("Select…")
	if !tt.Focused("Filter by path") {
		t.Fatal("Paths Select did not focus the multi-line editor")
	}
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
	if recent, ok := tt.AccessByRole(native.RoleMenuItemCheckBox, "dir/literal[1] 空格.txt"); !ok || !recent.Checked {
		t.Fatalf("the applied Paths recent group should be checked: %+v, present %v", recent, ok)
	}
	click("Select in Tree…")
	if !tt.HasText("Select Paths to Filter by") || !tt.HasText("archive") || !tt.Focused("Log path tree") {
		t.Fatal("path tree omitted queried historical paths")
	}
	tt.Key(0, native.KeyHome)
	tt.Key(0, native.KeySpace)
	click("Select path dir")
	chooser := a.repo().logPathChooser
	const childPath = "dir/other.txt"
	isCoveredChild := func() bool {
		return chooser.index >= 0 && chooser.index < chooser.outline.Rows() && chooser.outline.Item(chooser.index) == childPath
	}
	tt.Key(0, native.KeyHome)
	for range chooser.outline.Rows() {
		if isCoveredChild() {
			break
		}
		tt.Key(0, native.KeyDown)
	}
	if !isCoveredChild() {
		t.Fatal("the covered child's row could not be selected")
	}
	// MyGo exposes the outline's tree item and treats the nested checkbox as presentational.
	leaf, ok := tt.Find("Select path " + childPath)
	if state, covered := logPathCheckState(chooser, childPath); !ok || state != native.CheckOn || !covered {
		t.Fatal("the folder should cover its checked child")
	}
	tt.ClickAt(leaf.X+leaf.W/2, leaf.Y+leaf.H/2)
	tt.Key(0, native.KeySpace)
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
	if err := tt.Click("Select…"); err != nil {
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
	if !tt.HasText("Could not load Log filter choices · fixture failure") {
		t.Fatal("candidate query error was not visible")
	}
	if err := tt.Click("Retry Log filter choices"); err != nil {
		t.Fatal(err)
	}
	tt.Type("repo user")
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

func TestG2FilterAndReferenceScreenshots(t *testing.T) {
	dir := os.Getenv("VELA_SCREENSHOTS")
	if dir == "" {
		t.Skip("set VELA_SCREENSHOTS to export PNGs")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			layout := application.DefaultLayout()
			layout.Dark, layout.Appearance.FollowSystem = theme == "dark", false
			a := New(application.New(), layout)
			a.repo().logFavorites = map[string]bool{"feature/native-ui": true}
			a.repo().logRecentBranches = [][]string{{"feature/native-ui", "main"}}
			a.repo().logRecentUsers = [][]domain.CommitLogUser{{{Name: "Lin", Email: "lin@example.test"}, {Name: "Mei", Email: "mei@example.test"}}}
			a.repo().logRecentPaths = [][]string{{"cmd/vela", "docs/overview.md"}}
			tt := native.NewTester(a.View, windowWidth, windowHeight)
			capture := func(scene string) {
				t.Helper()
				tt.Frame()
				writeScreenshot(t, tt, filepath.Join(dir, "g2-"+scene+"-"+theme+".png"))
			}
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			click("Branch")
			capture("branch-actions")
			click("Recent")
			capture("branch-recent")
			tt.Key(0, native.KeyEscape)
			tt.Type("fnu")
			capture("branch-search")
			tt.Key(0, native.KeyEscape)
			click("Select…")
			tt.Type("main\nfeat")
			capture("branch-editor")
			tt.Key(0, native.KeyEscape)
			tt.Key(0, native.KeyEscape)
			click("User")
			capture("user-actions")
			tt.Type("lin")
			capture("user-search")
			tt.Key(0, native.KeyEscape)
			click("Select…")
			tt.Type("Li")
			capture("user-editor")
			tt.Key(0, native.KeyEscape)
			tt.Key(0, native.KeyEscape)
			click("Date")
			capture("date-actions")
			click("Last 7 days")
			click("Date")
			click("Select…")
			capture("date-period")
			tt.Key(0, native.KeyEscape)
			click("Paths")
			click("cmd/vela + 1")
			click("Paths")
			capture("paths-actions")
			click("Select…")
			tt.Key(native.Cmd, native.KeyA)
			tt.Type("docs/overview.md")
			capture("paths-editor")
			tt.Key(0, native.KeyEscape)
			click("Paths")
			click("Select in Tree…")
			tt.Key(0, native.KeySpace)
			capture("paths-tree")

			picker, repo := comparisonEntryWorkspace(t)
			picker.Layout = layout
			repo.Branches = append(repo.Branches, "feature/native-ui")
			repo.Refs["refs/heads/feature/native-ui"] = strings.Repeat("f", 40)
			picker.Model.Active().Repository = repo
			picker.repo().recentCheckouts = []string{"main", "topic"}
			picker.ReadRepositoryFile = func(context.Context, string, string, domain.File, func(domain.File, error)) {
				t.Fatal("capturing the file picker confirmed a reference")
			}
			picker.openCode("project", domain.File{Path: "a.go", New: "package disk\n"})
			tt = native.NewTester(picker.View, windowWidth, windowHeight)
			click("Current branch")
			capture("current-ref-picker")
			tt.Key(0, native.KeyEscape)
			if err := tt.RightClick("Source editor"); err != nil {
				t.Fatal(err)
			}
			if err := tt.ChooseMenuItem("Git", commandLabel(compareBranch)); err != nil {
				t.Fatal(err)
			}
			capture("file-ref-picker")
			if picker.Model.Active().Repository.Head != repo.Head {
				t.Fatal("capturing a picker changed HEAD")
			}
		})
	}
}
