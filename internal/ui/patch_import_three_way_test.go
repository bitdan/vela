package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	native "github.com/egoist/mygo/ui"
	"vela/internal/adapters/gitcli"
	"vela/internal/application"
	"vela/internal/domain"
)

func patchImportThreeWayUI(t *testing.T, dark bool) (*Workspace, domain.Repository, domain.ImportedPatch) {
	t.Helper()
	a, repo := historicalWorkspace(t)
	repo.WorktreeVersion = "worktree"
	a.Model.Active().Repository = repo
	a.Layout.Appearance.FollowSystem = false
	a.Layout.Dark = dark
	var text strings.Builder
	for _, name := range []string{"clean.txt", "conflict.txt"} {
		fmt.Fprintf(&text, "diff --git a/%s b/%s\nindex %s..%s 100644\n--- a/%s\n+++ b/%s\n@@ -1 +1 @@\n-old\n+from patch\n",
			name, name, strings.Repeat("a", 40), strings.Repeat("b", 40), name, name)
	}
	doc, err := application.ParseImportedPatch(text.String())
	if err != nil {
		t.Fatal(err)
	}
	doc.Target = "Working tree"
	doc.ThreeWayReview = &domain.ImportedPatchThreeWayReview{}
	patchSource := filepath.Join(t.TempDir(), "feature.patch")
	a.PickPatchSource = func(done func(string, error)) { done(patchSource, nil) }
	return a, repo, doc
}

func patchImportThreeWayScreenshotRepo(t *testing.T, dark bool) (*Workspace, domain.Repository) {
	t.Helper()
	ctx := context.Background()
	g := gitcli.New()
	root := filepath.Join(t.TempDir(), "patch-example")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Initialize(ctx, root, "main"); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) []byte {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Vela Test", "-c", "user.email=vela@example.test",
			"-c", "commit.gpgsign=false", "-c", "core.autocrlf=false"}, args...)...)
		cmd.Dir = root
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return out
	}
	writeFile := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	base := "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\n"
	incoming := strings.Replace(base, "four", "from patch", 1)
	clean, conflicted := filepath.Join(root, "clean.txt"), filepath.Join(root, "conflict.txt")
	for _, path := range []string{clean, conflicted} {
		writeFile(path, []byte(base))
	}
	git("add", "--", "clean.txt", "conflict.txt")
	git("commit", "-m", "Patch base")
	for _, path := range []string{clean, conflicted} {
		writeFile(path, []byte(incoming))
	}
	git("commit", "-am", "Patch proposal")
	patchSource := filepath.Join(filepath.Dir(root), "feature.patch")
	writeFile(patchSource, git("diff", "--full-index", "HEAD^", "HEAD"))
	writeFile(clean, []byte("start\n"+strings.Replace(base, "two", "local two", 1)))
	writeFile(conflicted, []byte(strings.Replace(base, "four", "from HEAD", 1)))
	git("commit", "-am", "Current work")
	repo, err := g.ReadRepository(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	layout := application.DefaultLayout()
	layout.Appearance.FollowSystem, layout.Dark = false, dark
	a := New(application.New(), layout)
	a.Model.Switch(a.installRepository(repo))
	a.PickPatchSource = func(done func(string, error)) { done(patchSource, nil) }
	a.PreviewImportedPatch = func(ctx context.Context, repo domain.Repository, source, target string, done func(domain.ImportedPatch, error)) {
		done(g.PreviewImportedPatch(ctx, repo, source, target))
	}
	a.ReviewImportedPatch = func(ctx context.Context, repo domain.Repository, input domain.ImportedPatch, done func(domain.ImportedPatch, error)) {
		done(g.ReviewImportedPatch(ctx, repo, input))
	}
	a.ApplyImportedPatch = func(ctx context.Context, repo domain.Repository, confirmed domain.ImportedPatch, done func(domain.Repository, error, error)) {
		err := g.ApplyImportedPatch(ctx, repo, confirmed)
		updated, refreshErr := g.ReadRepository(context.Background(), repo.Root)
		done(updated, err, refreshErr)
	}
	a.ReadMergeDocument = func(ctx context.Context, repo domain.Repository, path string, done func(domain.MergeDocument, error)) {
		done(g.ReadMergeDocument(ctx, repo, path))
	}
	a.OperateRepository = func(ctx context.Context, repo domain.Repository, op domain.RepositoryOperation, done func(domain.Repository, error, error)) {
		err := g.ExecuteRepositoryOperation(ctx, repo, op)
		updated, refreshErr := g.ReadRepository(context.Background(), repo.Root)
		done(updated, err, refreshErr)
	}
	return a, repo
}

func TestImportedPatchThreeWayScreenshots(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			a, repo := patchImportThreeWayScreenshotRepo(t, theme == "dark")
			const conflictPath = "conflict.txt"
			a.run(importPatch, commandTarget{})
			tt := native.NewTester(a.View, 1440, 900)
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			option := commandLabel(toggleImportedThreeWay)
			if item, ok := tt.Access(option); !ok || item.Disabled || a.patchImport.doc.ThreeWay {
				t.Fatal("3-way was not offered unchecked after direct failure")
			}
			click(option)
			if !tt.Focused(option) {
				t.Fatal("3-way checkbox did not receive focus")
			}
			tt.Key(0, native.KeySpace)
			if a.patchImport.doc.ThreeWay {
				t.Fatal("keyboard did not toggle 3-way off")
			}
			click(option)
			if button, ok := tt.Access("Apply Patch"); !ok || !button.Disabled {
				t.Fatal("apply was enabled before confirmation")
			}
			click("Apply the checked selection to the mapped paths, direction and target")
			if !tt.HasText("Clean 3-way merge") || !tt.HasText("Expected conflict") {
				t.Fatal("preview does not distinguish clean and conflicted files")
			}
			exportSessionScreenshot(t, tt, "f6-apply-patch-three-way-preview-"+theme)
			click("Apply Patch")
			if a.patchImport == nil || a.patchImport.result == nil || a.patchImport.result.kind != patchResultConflict || !tt.HasText("Patch applied with conflicts") || !strings.Contains(a.status, "1 clean · 1 conflicted") {
				t.Fatalf("conflicts did not produce a differentiated result: %q", a.status)
			}
			exportSessionScreenshot(t, tt, "f6-apply-patch-conflict-result-"+theme)
			click(commandLabel(resolveImportedPatchConflicts))
			if a.patchImport != nil || !tt.HasText("Unmerged files") || a.Model.Active().Working != conflictPath {
				t.Fatal("Resolve in Changes did not focus the imported conflict")
			}
			for _, id := range []commandID{continueMerge, abortMerge, continueRebase, abortRebase, continueSequence, abortSequence} {
				if _, ok := tt.Access(commandLabel(id)); ok {
					t.Fatalf("standalone conflict exposed %s", commandLabel(id))
				}
			}
			exportSessionScreenshot(t, tt, "f6-apply-patch-changes-"+theme)
			before := a.Layout.Commit
			tt.Press(409, 200)
			tt.Move(469, 200)
			tt.Release(469, 200)
			resized := a.Layout.Commit
			tt.Key(native.Alt, native.Key1)
			if resized <= before || !a.Layout.HideCommit {
				t.Fatal("could not resize and hide Changes")
			}
			tt.Key(native.Alt, native.Key1)
			if a.Layout.HideCommit || a.Layout.Commit != resized || !tt.HasText(conflictPath) {
				t.Fatal("restoring Changes lost the panel size or conflict")
			}
			if err := tt.RightClick(conflictPath); err != nil {
				t.Fatal(err)
			}
			click(commandLabel(openMergeEditor))
			if a.repo().mergeActive != conflictPath {
				t.Fatal("conflict did not open the three-way editor")
			}
			click(commandLabel(applyIncomingBlock))
			click("Apply Changes")
			resolved := a.Model.Active().Repository
			if resolved.ResolvingConflicts() || len(resolved.Staged) != 2 || resolved.Head != repo.Head {
				t.Fatal("resolution did not update the staged list")
			}
		})
	}
}

func TestImportedPatchThreeWayCancelRefresh(t *testing.T) {
	a, repo, doc := patchImportThreeWayUI(t, true)
	a.PreviewImportedPatch = func(_ context.Context, _ domain.Repository, _, _ string, done func(domain.ImportedPatch, error)) {
		done(doc, errors.New("direct check failed"))
	}
	a.ReviewImportedPatch = func(_ context.Context, _ domain.Repository, input domain.ImportedPatch, done func(domain.ImportedPatch, error)) {
		input.Version = "checked"
		done(input, nil)
	}
	var applyCtx context.Context
	var complete func(domain.Repository, error, error)
	a.ApplyImportedPatch = func(ctx context.Context, _ domain.Repository, _ domain.ImportedPatch, done func(domain.Repository, error, error)) {
		applyCtx, complete = ctx, done
	}
	a.run(importPatch, commandTarget{})
	tt := native.NewTester(a.View, 1440, 900)
	for _, label := range []string{commandLabel(toggleImportedThreeWay), "Apply the checked selection to the mapped paths, direction and target", "Apply Patch", "Cancel"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if applyCtx == nil || !errors.Is(applyCtx.Err(), context.Canceled) || a.patchImport == nil || !a.patchImport.busy {
		t.Fatal("Cancel did not request cancellation and wait for refresh")
	}
	repo.Working = []domain.File{{Path: "conflict.txt", Status: "U"}}
	repo.Conflicts = []domain.MergeConflict{{Path: "conflict.txt", Base: "base", Current: "ours", Incoming: "theirs"}}
	repo.Staged = []domain.File{{Path: "clean.txt", Status: "M"}, {Path: "unrelated.txt", Status: "M"}}
	complete(repo, context.Canceled, nil)
	tt.Frame()
	if a.patchImport == nil || a.patchImport.result == nil || a.patchImport.result.kind != patchResultConflict || !strings.Contains(a.status, "1 staged · 1 conflicted after refresh") {
		t.Fatalf("canceled import did not report refreshed changes: %q", a.status)
	}
	if err := tt.Click(commandLabel(resolveImportedPatchConflicts)); err != nil {
		t.Fatal(err)
	}
	if a.patchImport != nil || !tt.HasText("Unmerged files") || a.Model.Active().Working != "conflict.txt" {
		t.Fatal("canceled conflict result did not resolve into Changes")
	}
}

func TestImportedPatchThreeWayDisabledAndLateReview(t *testing.T) {
	a, _, doc := patchImportThreeWayUI(t, true)
	doc.ThreeWayReview.DisabledReason = application.ErrImportedPatchBaseObjects.Error()
	a.PreviewImportedPatch = func(_ context.Context, _ domain.Repository, _, _ string, done func(domain.ImportedPatch, error)) {
		done(doc, errors.New("direct check failed"))
	}
	var complete func(domain.ImportedPatch, error)
	var checkCtx context.Context
	a.ReviewImportedPatch = func(ctx context.Context, _ domain.Repository, _ domain.ImportedPatch, done func(domain.ImportedPatch, error)) {
		complete, checkCtx = done, ctx
	}
	a.ApplyImportedPatch = func(context.Context, domain.Repository, domain.ImportedPatch, func(domain.Repository, error, error)) {
		t.Fatal("unverified patch was applied")
	}
	a.run(importPatch, commandTarget{})
	tt := native.NewTester(a.View, 1440, 900)
	option := commandLabel(toggleImportedThreeWay)
	if item, ok := tt.Access(option); !ok || !item.Disabled || !tt.HasText(doc.ThreeWayReview.DisabledReason) {
		t.Fatal("disabled 3-way option is missing its base-object reason")
	}
	if err := tt.Click("Preview Target"); err != nil {
		t.Fatal(err)
	}
	if complete == nil || !tt.HasText("Reading and checking patch") {
		t.Fatal("review did not expose the loading state")
	}
	tt.Key(0, native.KeyEscape)
	if a.patchImport != nil || checkCtx.Err() == nil {
		t.Fatal("Escape did not cancel the pending review")
	}
	doc.Version = "late"
	complete(doc, nil)
	if a.patchImport != nil {
		t.Fatal("late preview reopened a canceled import")
	}
	doc.ThreeWayReview, doc.Version = nil, "direct"
	a.PreviewImportedPatch = func(_ context.Context, _ domain.Repository, _, _ string, done func(domain.ImportedPatch, error)) {
		done(doc, nil)
	}
	a.run(importPatch, commandTarget{})
	tt.Frame()
	if _, ok := tt.Access(option); ok || a.patchImportDisabled(toggleImportedThreeWay) != application.ErrImportedPatchDirect.Error() {
		t.Fatal("directly applicable patch exposed a 3-way option")
	}
}
