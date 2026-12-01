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
	"vela/internal/adapters"
	"vela/internal/application"
	"vela/internal/domain"
)

const g1FirstRef, g1SecondRef = "refs/heads/alpha", "refs/heads/zeta"

func branchPairWorkspace(t *testing.T) (*Workspace, domain.Repository) {
	t.Helper()
	a, repo := historicalWorkspace(t)
	repo.Name = "vela"
	repo.Branches = []string{"main", "alpha", "zeta", "alpha-alias", "origin/alpha", "refs/remotes/origin/alpha", "refs/tags/v1"}
	repo.Refs = map[string]string{
		"refs/heads/main": repo.Head, g1FirstRef: strings.Repeat("c", 40), g1SecondRef: strings.Repeat("d", 40),
		"refs/heads/alpha-alias": strings.Repeat("c", 40), "refs/heads/origin/alpha": strings.Repeat("e", 40),
		"refs/remotes/origin/alpha": strings.Repeat("f", 40), "refs/tags/v1": repo.Head,
	}
	repo.RemoteBranches = map[string]bool{"refs/remotes/origin/alpha": true}
	a.Model.Active().Repository = repo
	a.OperateRepository = func(context.Context, domain.Repository, domain.RepositoryOperation, func(domain.Repository, error, error)) {
		t.Fatal("branch comparison dispatched a Git write")
	}
	changed := []domain.File{
		{Path: "docs/overview.md", Status: "M"},
		{Path: "docs/removed.md", Status: "D"},
		{Path: "internal/cache/cache.go", OldPath: "internal/cache/lookup.go", Status: "R"},
		{Path: "internal/cache/store.go", Status: "A"},
	}
	a.ReadRepositoryBranchPair = func(_ context.Context, snapshot domain.Repository, first, second string, includeFiles bool, done func(domain.RevisionComparison, error)) {
		result := domain.RevisionComparison{Left: snapshot.Refs[first], Right: snapshot.Refs[second]}
		if includeFiles && result.Left != result.Right {
			result.Files = changed
		}
		done(result, nil)
	}
	a.ReadRepositoryComparisonCommits = func(_ context.Context, _ string, comparison domain.RevisionComparison, _, _ int, done func(domain.CommitLogPage, error)) {
		var commits []domain.Commit
		if comparison.Left != comparison.Right {
			subjects := []string{"Add cache invalidation", "Keep warmed entries after reads", "Avoid duplicate lookups", "Cover shared cache keys"}
			if comparison.Left == repo.Refs[g1SecondRef] {
				subjects = []string{"Document branch workflow", "Add repository overview", "Explain the update policy", "Organize setup notes"}
			}
			for i, subject := range subjects {
				hash := comparison.Left
				if i > 0 {
					hash = string('0'+rune(i)) + hash[1:]
				}
				commits = append(commits, domain.Commit{Hash: hash, Subject: subject, Author: "Lin", Date: "2026-11-30"})
			}
			for i := 0; i < len(commits)-1; i++ {
				commits[i].ParentHashes = []string{commits[i+1].Hash}
			}
		}
		done(domain.CommitLogPage{Commits: commits}, nil)
	}
	a.ReadRepositoryRevisionChanges = func(_ context.Context, _, _ string, _ int, done func([]domain.File, error)) {
		done(changed, nil)
	}
	return a, repo
}

func g1BranchRow(t *testing.T, tt *native.Tester, a *Workspace, name string) (float32, float32) {
	t.Helper()
	// Use the actual tree rows. The header and both comparison Logs can show
	// identical ref text while the tree is visible.
	head, ok := tt.Find("HEAD (Current Branch)")
	list, visible := tt.Find("Branches list")
	if !ok || !visible {
		t.Fatal("branch tree is missing")
	}
	outline := a.repo().branchOutline()
	for i := range outline.Rows() {
		if outline.Item(i) == name {
			y := head.Y + head.H/2 + float32(i)*rowHeight
			if y < list.Y || y >= list.Y+list.H {
				t.Fatalf("branch tree row %q is clipped", name)
			}
			return list.X + list.W/2, y
		}
	}
	t.Fatalf("branch tree has no row %q", name)
	return 0, 0
}

func clickG1Branch(t *testing.T, tt *native.Tester, a *Workspace, mods native.Modifiers, name string) {
	t.Helper()
	x, y := g1BranchRow(t, tt, a, name)
	tt.ClickAtWith(mods, x, y)
}

func rightClickG1Branch(t *testing.T, tt *native.Tester, a *Workspace, name string) {
	t.Helper()
	x, y := g1BranchRow(t, tt, a, name)
	tt.RightClickAt(x, y)
}

func selectBranchPair(t *testing.T, tt *native.Tester, a *Workspace, first, second string) {
	t.Helper()
	clickG1Branch(t, tt, a, 0, first)
	clickG1Branch(t, tt, a, native.Cmd, second)
}

func checkBranchPairMenu(t *testing.T, tt *native.Tester) {
	t.Helper()
	if got := tt.Menu(); !slices.Equal(got, []string{"Compare Branches", "Show Files Diff"}) {
		t.Fatalf("unexpected pair menu: %v", got)
	}
}

func TestG1BranchPairSelectionAndTabs(t *testing.T) {
	a, repo := branchPairWorkspace(t)
	original := a.ReadRepositoryBranchPair
	var reads []branchPair
	var lastContext context.Context
	var complete func(domain.RevisionComparison, error)
	a.ReadRepositoryBranchPair = func(ctx context.Context, snapshot domain.Repository, first, second string, includeFiles bool, done func(domain.RevisionComparison, error)) {
		reads = append(reads, branchPair{snapshot.Root, first, second})
		lastContext = ctx
		if first == g1FirstRef {
			complete = done
			return
		}
		original(ctx, snapshot, first, second, includeFiles, done)
	}
	tt := native.NewTester(a.View, windowWidth, windowHeight)
	selectBranchPair(t, tt, a, "zeta", "alpha")
	if !tt.Focused("Branches list") {
		t.Fatal("multi-selection lost tree focus")
	}
	if got := a.repo().selectedBranches().order; !slices.Equal(got, []string{"zeta", "alpha"}) {
		t.Fatalf("unexpected tree selection: %q", got)
	}
	// As in the IDEA dashboard, a right-click outside a multiple selection keeps it.
	rightClickG1Branch(t, tt, a, "alpha-alias")
	checkBranchPairMenu(t, tt)
	if err := tt.ChooseMenuItem("Compare Branches"); err != nil {
		t.Fatal(err)
	}
	first := a.comparisonTarget(commandTarget{})
	if first == nil || comparisonTabTitle(first) != "Compare: zeta and alpha" || len(reads) != 1 ||
		first.sides[0].comparison.Left != repo.Refs[g1SecondRef] || first.sides[1].comparison.Left != repo.Refs[g1FirstRef] {
		t.Fatalf("wrong ordered comparison: %v, %v", first, reads)
	}
	rightClickG1Branch(t, tt, a, "alpha")
	if err := tt.ChooseMenuItem("Compare Branches"); err != nil {
		t.Fatal(err)
	}
	if a.comparisonTarget(commandTarget{}) != first || len(reads) != 1 || len(a.repo().tabs) != 1 {
		t.Fatal("same ordered pair did not reuse the open tab and its frozen comparison")
	}
	branchesBefore, _ := tt.Find("Branches list")
	a.Layout.Branches += 8
	tt.Frame()
	if branchesAfter, _ := tt.Find("Branches list"); branchesAfter.W <= branchesBefore.W {
		t.Fatal("resizing the branch panel did not expand the tree")
	}
	a.run(toggleBranches, commandTarget{})
	tt.Frame()
	a.run(toggleBranches, commandTarget{})
	tt.Frame()
	if !slices.Equal(a.repo().selectedBranches().order, []string{"zeta", "alpha"}) {
		t.Fatal("resizing or hiding the tree lost branch selection order")
	}
	clickG1Branch(t, tt, a, 0, "zeta")
	tt.Key(native.Shift, native.KeyUp)
	tt.Key(native.Shift, native.KeyF10)
	checkBranchPairMenu(t, tt)
	tt.Key(0, native.KeyHome)
	tt.Key(0, native.KeyEnter)
	second := a.comparisonTarget(commandTarget{})
	if second == nil || second == first || comparisonTabTitle(second) != "Compare: alpha and zeta" || len(reads) != 2 || complete == nil {
		t.Fatalf("keyboard comparison failed to open the reversed pair: %v", reads)
	}
	if !tt.HasText("Reading branch identities…") {
		t.Fatal("pending comparison did not show loading state")
	}
	if err := tt.Click("Close Compare: alpha and zeta"); err != nil {
		t.Fatal(err)
	}
	if lastContext.Err() == nil || a.repo().tabIndex(second.tabID) != -1 {
		t.Fatal("closing the pair did not cancel the capture")
	}
	complete(domain.RevisionComparison{Left: repo.Refs[g1FirstRef], Right: repo.Refs[g1SecondRef]}, nil)
	if second.ready || a.comparisonTarget(commandTarget{}) != first {
		t.Fatal("a closed pair installed a late result")
	}
}

func TestG1BranchPairAvailability(t *testing.T) {
	a, repo := branchPairWorkspace(t)
	a.Layout.Top = 52
	tt := native.NewTester(a.View, windowWidth, windowHeight)
	checkDisabled := func() {
		t.Helper()
		checkBranchPairMenu(t, tt)
		pair := branchPairForSelection(repo, a.repo().selectedBranches().order)
		for _, id := range []commandID{compareBranches, showBranchFilesDiff} {
			if reason := a.disabledFor(id, commandTarget{branchPair: pair}); reason != "Select branches from the same repository" {
				t.Fatalf("incorrect disabled reason for %s: %q", id, reason)
			}
			if err := tt.ChooseMenuItem(commandLabel(id)); err == nil || !strings.Contains(err.Error(), "disabled") {
				t.Fatalf("expected disabled menu item %s, got %v", id, err)
			}
		}
		tt.CloseMenu()
	}
	selectBranchPair(t, tt, a, headBranchNode, "main")
	if got := a.repo().selectedBranches().order; !slices.Equal(got, []string{headBranchNode, "main"}) {
		t.Fatalf("did not select HEAD and main in the tree: %q", got)
	}
	rightClickG1Branch(t, tt, a, "main")
	checkDisabled()
	selectBranchPair(t, tt, a, "origin/alpha", "refs/remotes/origin/alpha")
	tt.Key(0, native.KeyContextMenu)
	if got := a.repo().selectedBranches().order; !slices.Equal(got, []string{"origin/alpha", "refs/remotes/origin/alpha"}) {
		t.Fatalf("did not select the local and remote same-name branches: %q", got)
	}
	checkDisabled()
	selectBranchPair(t, tt, a, "alpha", "zeta")
	clickG1Branch(t, tt, a, native.Cmd, "alpha-alias")
	rightClickG1Branch(t, tt, a, "alpha")
	if len(a.repo().selectedBranches().order) != 3 || slices.Contains(tt.Menu(), "Compare Branches") {
		t.Fatalf("a three-row selection exposed the pair menu: %v", tt.Menu())
	}
	selectBranchPair(t, tt, a, "alpha", "refs/tags/v1")
	rightClickG1Branch(t, tt, a, "refs/tags/v1")
	if slices.Contains(tt.Menu(), "Compare Branches") || slices.Contains(tt.Menu(), "Show Files Diff") {
		t.Fatal("a tag was offered for branch-pair comparison")
	}
	selectBranchPair(t, tt, a, "alpha", "alpha-alias")
	rightClickG1Branch(t, tt, a, "alpha")
	checkBranchPairMenu(t, tt)
	if err := tt.ChooseMenuItem("Compare Branches"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("alpha-alias contains all commits from alpha") || !tt.HasText("alpha contains all commits from alpha-alias") {
		t.Fatal("different references to the same object did not show two empty ranges")
	}
	selectBranchPair(t, tt, a, headBranchNode, "alpha")
	rightClickG1Branch(t, tt, a, "alpha")
	if err := tt.ChooseMenuItem("Compare Branches"); err != nil {
		t.Fatal(err)
	}
	if s := a.comparisonTarget(commandTarget{}); s == nil || s.ref != g1FirstRef || s.rightRef != "refs/heads/main" {
		t.Fatal("HEAD must be the second endpoint even if selected first")
	}
}

func TestG1BranchFilesDiffTester(t *testing.T) {
	a, repo := branchPairWorkspace(t)
	original := a.ReadRepositoryBranchPair
	var complete func(domain.RevisionComparison, error)
	var attempts int
	a.ReadRepositoryBranchPair = func(ctx context.Context, snapshot domain.Repository, first, second string, includeFiles bool, done func(domain.RevisionComparison, error)) {
		attempts++
		if !includeFiles || first != g1FirstRef || second != g1SecondRef {
			t.Fatalf("not a file read for the selected pair: %s, %s", first, second)
		}
		if attempts == 1 {
			complete = done
			return
		}
		original(ctx, snapshot, first, second, includeFiles, done)
	}
	a.ReadRepositoryFile = func(_ context.Context, root, source string, file domain.File, done func(domain.File, error)) {
		left, right, ok := domain.ParseComparisonSource(source)
		if !ok || root != repo.Root || left != repo.Refs[g1FirstRef] || right != repo.Refs[g1SecondRef] || file.Path != "docs/overview.md" {
			t.Fatalf("file Diff lost its ordered object or path identity: %s, %+v", source, file)
		}
		file.Old, file.New = "alpha\n", "zeta\n"
		done(file, nil)
	}
	tt := native.NewTester(a.View, windowWidth, windowHeight)
	selectBranchPair(t, tt, a, "alpha", "zeta")
	rightClickG1Branch(t, tt, a, "zeta")
	if err := tt.ChooseMenuItem("Show Files Diff"); err != nil {
		t.Fatal(err)
	}
	s := a.comparisonTarget(commandTarget{})
	if s == nil || s.mode != branchFilesMode || complete == nil || !tt.HasText("Reading branch differences…") ||
		a.disabledFor(openComparisonEntry, commandTarget{tabID: s.tabID}) == "" {
		t.Fatal("file comparison did not show its loading state or disabled Diff action")
	}
	complete(domain.RevisionComparison{}, errors.New("fixture read error"))
	tt.Frame()
	if !tt.HasText("Could not compare branches · fixture read error") {
		t.Fatal("failed file comparison did not expose a retryable error")
	}
	if err := tt.Click("Reload Branch Comparison"); err != nil {
		t.Fatal(err)
	}
	if !s.ready || s.comparison.Left != repo.Refs[g1FirstRef] || s.comparison.Right != repo.Refs[g1SecondRef] ||
		a.disabledFor(openComparisonEntry, commandTarget{tabID: s.tabID}) == "" {
		t.Fatal("reload did not recover or a Diff was enabled before file selection")
	}
	if err := tt.Click("Group By"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Directory"); err != nil {
		t.Fatal(err)
	}
	if !s.flatFiles || !tt.HasText("internal/cache/lookup.go → internal/cache/cache.go") {
		t.Fatal("flat file results did not retain the repository-relative rename paths")
	}
	if err := tt.Click("Branch File change docs/overview.md"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Branch File changes") {
		t.Fatal("changed-file selection did not focus the tree")
	}
	tt.Key(0, native.KeyEnter)
	if entry := a.activeDocument(); entry == nil || entry.diff == nil || entry.diff.Old.String() != "alpha\n" || entry.diff.New.String() != "zeta\n" {
		t.Fatal("the file Diff did not open with alpha on the left and zeta on the right")
	}
	rightClickG1Branch(t, tt, a, "alpha")
	if err := tt.ChooseMenuItem("Show Files Diff"); err != nil {
		t.Fatal(err)
	}
	if a.comparisonTarget(commandTarget{}) != s || attempts != 2 || s.selected < 0 {
		t.Fatal("reopening the result did not preserve the selected file and frozen pair")
	}
	selectBranchPair(t, tt, a, "alpha", "alpha-alias")
	rightClickG1Branch(t, tt, a, "alpha")
	a.ReadRepositoryBranchPair = original
	if err := tt.ChooseMenuItem("Show Files Diff"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("No differences") {
		t.Fatal("equal branch trees did not show the empty result")
	}
}

func TestG1BranchPairSessionRestoresBothRefs(t *testing.T) {
	a, repo := branchPairWorkspace(t)
	target := commandTarget{branchPair: branchPair{repo.Root, g1FirstRef, g1SecondRef}}
	a.run(compareBranches, target)
	s := a.comparisonTarget(commandTarget{})
	s.sides[0].draft = domain.ComparisonLogFilter{Author: "Lin"}
	a.run(applyComparisonFilters, commandTarget{tabID: s.tabID})
	s.sides[1].draft.Path = "docs/overview.md"
	path := filepath.Join(t.TempDir(), "session.json")
	if err := adapters.SaveSession(path, a.SessionSnapshot()); err != nil {
		t.Fatal(err)
	}
	saved, err := adapters.LoadSession(path)
	if err != nil {
		t.Fatal(err)
	}
	restored := New(application.NewWorkspace(), application.DefaultLayout())
	restored.RestoreSession(saved)
	oldFirst, oldSecond := repo.Refs[g1FirstRef], repo.Refs[g1SecondRef]
	repo.Refs[g1FirstRef], repo.Refs[g1SecondRef] = strings.Repeat("1", 40), strings.Repeat("2", 40)
	repo.CurrentBranch = "elsewhere"
	restored.ReadRepository = func(_ context.Context, _ string, done func(domain.Repository, error)) { done(repo, nil) }
	restored.ReadRepositoryComparisonCommits = a.ReadRepositoryComparisonCommits
	var captures int
	restored.ReadRepositoryBranchPair = func(ctx context.Context, snapshot domain.Repository, first, second string, includeFiles bool, done func(domain.RevisionComparison, error)) {
		captures++
		if first != g1FirstRef || second != g1SecondRef {
			t.Fatalf("reload used a different branch pair: %s, %s", first, second)
		}
		a.ReadRepositoryBranchPair(ctx, snapshot, first, second, includeFiles, done)
	}
	restored.StartSessionRestore()
	recovered := restored.comparisonTarget(commandTarget{})
	if recovered == nil || recovered.ref != g1FirstRef || recovered.rightRef != g1SecondRef || recovered.comparison.Left != oldFirst ||
		recovered.comparison.Right != oldSecond || recovered.sides[0].comparison.Filter.Author != "Lin" ||
		recovered.sides[1].draft.Path != "docs/overview.md" || captures != 0 {
		t.Fatal("session restore lost the ordered refs, frozen tips or independent filters")
	}
	restored.run(compareBranches, target)
	if len(restored.repo().tabs) != 1 || restored.comparisonTarget(commandTarget{}) != recovered || captures != 0 {
		t.Fatal("a restored pair was recaptured instead of reused")
	}
	restored.run(reloadBranchComparison, commandTarget{tabID: recovered.tabID})
	if captures != 1 || recovered.comparison.Left != repo.Refs[g1FirstRef] || recovered.comparison.Right != repo.Refs[g1SecondRef] ||
		recovered.sides[0].comparison.Filter.Author != "Lin" || comparisonTabTitle(recovered) != "Compare: alpha and zeta" {
		t.Fatal("explicit reload did not keep the ordered branch refs and applied filters")
	}
}

func TestG1BranchPairScreenshots(t *testing.T) {
	dir := os.Getenv("VELA_SCREENSHOTS")
	if dir == "" {
		t.Skip("set VELA_SCREENSHOTS to export PNGs")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			a, _ := branchPairWorkspace(t)
			a.Layout.Dark = theme == "dark"
			a.Layout.Appearance.FollowSystem = false
			a.ReadRepositoryFile = func(_ context.Context, _, _ string, file domain.File, done func(domain.File, error)) {
				file.Old, file.New = "# Repository overview\n", "# Branch workflows\n"
				done(file, nil)
			}
			tt := native.NewTester(a.View, windowWidth, windowHeight)
			capture := func(scene string) {
				writeScreenshot(t, tt, filepath.Join(dir, "g1-"+scene+"-"+theme+".png"))
			}
			selectBranchPair(t, tt, a, "alpha", "zeta")
			rightClickG1Branch(t, tt, a, "zeta")
			checkBranchPairMenu(t, tt)
			capture("branches-menu")
			if err := tt.ChooseMenuItem("Compare Branches"); err != nil {
				t.Fatal(err)
			}
			capture("comparison")
			rightClickG1Branch(t, tt, a, "zeta")
			if err := tt.ChooseMenuItem("Show Files Diff"); err != nil {
				t.Fatal(err)
			}
			if err := tt.Click("Branch File change docs/overview.md"); err != nil {
				t.Fatal(err)
			}
			capture("files")
		})
	}
}
