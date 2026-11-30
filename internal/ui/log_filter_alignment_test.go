package ui

import (
	"context"
	"slices"
	"strings"
	"testing"

	native "github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

func TestG2LogFilterCompletionAndOutsideCancel(t *testing.T) {
	a, tt, requests := structuredLogFixture(t)
	for _, label := range []string{"Branch", "Select…"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	tt.Key(native.Ctrl, native.KeySpace)
	if !tt.HasText("Branch completion") {
		t.Fatal("manual completion did not open at the empty value")
	}
	tt.Key(0, native.KeyEscape)
	tt.Type("feature/unknown")
	tt.Key(native.Cmd, native.KeyEnter)
	if !tt.HasText("unknown or ambiguous") || !tt.Focused("Filter by branch") || len(*requests) != 0 {
		t.Fatal("unrecognized ref did not stay in the editor without querying Git")
	}
	tt.Key(native.Cmd, native.KeyA)
	tt.Type("feature/ap")
	if err := tt.Click("Filter commits"); err != nil {
		t.Fatal(err)
	}
	if a.repo().logFilterEditor != nil || !tt.Focused("Filter commits") || len(*requests) != 0 {
		t.Fatal("outside click applied the Branch draft or took focus from the new control")
	}
}

func TestG2DateOneSidedAndPathTreeLoading(t *testing.T) {
	a, tt, requests := structuredLogFixture(t)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("Date")
	click("Select…")
	if okButton, ok := tt.Access("Apply date filter"); !ok || !okButton.Disabled {
		t.Fatal("no date bounds should disable OK")
	}
	tt.Key(0, native.KeySpace)
	tt.Key(0, native.KeyEnter)
	if len(*requests) != 1 || (*requests)[0].After.IsZero() || !(*requests)[0].Before.IsZero() {
		t.Fatalf("keyboard OK did not apply just After: %+v", *requests)
	}
	var complete func(domain.CommitLogFilterData, error)
	a.ReadRepositoryLogFilters = func(_ context.Context, _ string, _ domain.CommitLogSnapshot, done func(domain.CommitLogFilterData, error)) {
		complete = done
	}
	repo := &a.Model.Active().Repository
	repo.Project, repo.ProjectDirectories = nil, nil
	for i := range repo.History {
		repo.History[i].Files = nil
	}
	a.repo().rebuildCommitLog(*repo)
	click("Paths")
	click("Select in Tree…")
	if complete == nil || !tt.HasText("Loading Log filter choices…") {
		t.Fatal("missing path candidate loading state")
	}
	if okButton, ok := tt.Access("Apply path tree filter"); !ok || !okButton.Disabled {
		t.Fatal("empty path chooser enabled OK")
	}
	tt.Key(0, native.KeyEnter)
	if len(*requests) != 1 {
		t.Fatal("Enter applied the empty path chooser")
	}
	complete(domain.CommitLogFilterData{Paths: []string{"历史/旧文件.go"}}, nil)
	tt.Frame()
	if !tt.HasText("历史") || !tt.Focused("Log path tree") {
		t.Fatal("candidate callback did not populate the open and focused tree")
	}
	tt.Key(0, native.KeyHome)
	tt.Key(0, native.KeySpace)
	tt.Key(0, native.KeyEscape)
	if a.repo().logPathChooser != nil || len(*requests) != 1 || len(a.repo().logPaths) != 0 {
		t.Fatal("Escape applied the path tree draft")
	}
	click("Paths")
	click("Select in Tree…")
	tt.Key(0, native.KeySpace)
	tt.Key(0, native.KeyEnter)
	if len(*requests) != 2 || !slices.Equal((*requests)[1].Paths, []string{"历史"}) || !(*requests)[1].After.Equal((*requests)[0].After) {
		t.Fatalf("keyboard OK did not send the checked literal scope: %+v", *requests)
	}
}

func TestG2ReferencePickerSearchFocusAndSettings(t *testing.T) {
	a, repo := comparisonEntryWorkspace(t)
	repo.Branches = append(repo.Branches, "feature/CamelCase")
	repo.Refs["refs/heads/feature/CamelCase"] = strings.Repeat("f", 40)
	a.Model.Active().Repository = repo
	next := repo
	next.CurrentBranch, next.Head = "topic", repo.Refs["refs/heads/topic"]
	a.installRepository(next)
	if !slices.Equal(a.repo().recentCheckouts, []string{"topic", "main"}) {
		t.Fatal("the picker did not record the observed checkout in repository order")
	}
	var readSource string
	a.ReadRepositoryFile = func(_ context.Context, _, source string, _ domain.File, _ func(domain.File, error)) {
		readSource = source
	}
	a.openCode("project", domain.File{Path: "a.go", New: "package disk\n"})
	tt := native.NewTester(a.View, windowWidth, windowHeight)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("Current branch")
	if !tt.Focused("Reference choices") || !tt.HasText("Recent") ||
		a.refPicker.selected < 0 || a.refPicker.outline.Item(a.refPicker.selected) != "main" {
		t.Fatal("top-bar picker did not focus the previous branch in the recent group")
	}
	tt.Key(0, native.KeySpace)
	if !a.repo().logFavorites["main"] || a.refPicker.menuRef != "" {
		t.Fatal("Space should toggle a favorite without opening a command menu")
	}
	click("Toggle Local Branches")
	if _, ok := tt.Find("Reference feature/CamelCase"); ok {
		t.Fatal("single click did not collapse a reference group")
	}
	tt.Type("fCC")
	if _, ok := tt.Find("Reference feature/CamelCase"); !ok || !tt.Focused("Reference choices") {
		t.Fatal("camel-case speed search failed or moved tree focus")
	}
	tt.Key(native.Cmd, native.KeyEnter)
	if a.refPicker.menuRef != "" {
		t.Fatal("Ctrl+Enter opened a branch operation")
	}
	tt.Key(0, native.KeyEscape)
	if _, ok := tt.Find("Reference feature/CamelCase"); ok || a.refPicker == nil {
		t.Fatal("clearing search did not restore the collapsed group")
	}
	tt.Key(native.Cmd, native.KeyF)
	if !tt.Focused("Search for branches") {
		t.Fatal("Ctrl+F did not focus the persistent search")
	}
	tt.Type("no matching ref")
	if !tt.HasText("Branch not found") {
		t.Fatal("top-bar picker omitted empty search feedback")
	}
	tt.Key(0, native.KeyEscape)
	tt.Key(0, native.KeyDown)
	if !tt.Focused("Reference choices") {
		t.Fatal("Down did not return from the search field to the tree")
	}
	grip, ok := tt.Find("Resize popup")
	if !ok {
		t.Fatal("reference picker has no resize grip")
	}
	x, y := grip.X+grip.W/2, grip.Y+grip.H/2
	tt.Press(x, y)
	tt.Move(x+36, y+24)
	tt.Release(x+36, y+24)
	if bounds, ok := tt.Find("Current Branch Popup"); !ok || bounds.W <= branchPopupWidth || bounds.H <= branchPopupHeight {
		t.Fatalf("reference popup did not resize: %+v", bounds)
	}
	click("Branch Popup Settings")
	if !slices.Equal(tt.Menu(), []string{"Group by Directory", "Show Recent Branches", "Show Tags", "Restore Popup Size"}) {
		t.Fatalf("reference popup settings order: %v", tt.Menu())
	}
	if err := tt.ChooseMenuItem("Restore Popup Size"); err != nil {
		t.Fatal(err)
	}
	if bounds, ok := tt.Find("Current Branch Popup"); !ok || bounds.W != branchPopupWidth || bounds.H != branchPopupHeight {
		t.Fatalf("default reference popup size was not restored: %+v", bounds)
	}
	click("Branch Popup Settings")
	if err := tt.ChooseMenuItem("Show Tags"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, native.KeyEscape)
	if !tt.Focused("Current branch") {
		t.Fatal("top-bar picker close did not restore toolbar focus")
	}
	if err := tt.RightClick("Source editor"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Git", commandLabel(compareBranch)); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Reference choices") || !tt.HasText("Search for branches") || tt.HasText("Reference v1.0") || tt.HasText("Reference topic") {
		t.Fatal("file picker ignored shared tag display or included the current branch")
	}
	tt.Type("not present")
	tt.Key(0, native.KeyEnter)
	if !tt.HasText("'not present' not found") || readSource != "" {
		t.Fatal("file picker confirmed an empty match")
	}
	tt.Key(0, native.KeyEscape)
	click("Reference main")
	if readSource != "local:"+repo.Head || a.refPicker != nil || a.Model.Active().Repository.Head != next.Head {
		t.Fatalf("file picker did not use the recent reference's fixed OID: %q", readSource)
	}
}
