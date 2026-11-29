package ui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	native "github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

func applyPatchDialogFixture(t *testing.T, dark bool) (*Workspace, domain.ImportedPatch) {
	t.Helper()
	a, repo := historicalWorkspace(t)
	repo.WorktreeVersion = "disk"
	a.Model.Active().Repository = repo
	a.Layout.Appearance.FollowSystem = false
	a.Layout.Dark = dark
	header := "diff --git a/src/file.txt b/src/file.txt\nindex a..b 100644\n--- a/src/file.txt\n+++ b/src/file.txt\n"
	text := header + "@@ -1 +1 @@\n-old\n+first\n@@ -20 +20 @@\n-old\n+second\n"
	doc, err := application.ParseImportedPatch(text)
	if err != nil {
		t.Fatal(err)
	}
	return a, doc
}

func TestApplyPatchDialogStructureBrowseMappingAndCleanResult(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			a, doc := applyPatchDialogFixture(t, theme == "dark")
			firstSource := filepath.Join(t.TempDir(), "first.patch")
			secondSource := filepath.Join(t.TempDir(), "second.patch")
			paths := []string{firstSource, secondSource, ""}
			a.PickPatchSource = func(done func(string, error)) {
				path := paths[0]
				paths = paths[1:]
				done(path, nil)
			}
			var previewSources []string
			a.PreviewImportedPatch = func(_ context.Context, _ domain.Repository, source, target string, done func(domain.ImportedPatch, error)) {
				previewSources = append(previewSources, source)
				doc.Target, doc.Version = target, "source-preview"
				done(doc, nil)
			}
			a.ReviewImportedPatch = func(_ context.Context, _ domain.Repository, input domain.ImportedPatch, done func(domain.ImportedPatch, error)) {
				input.Version = "reviewed"
				done(input, nil)
			}
			var applied domain.ImportedPatch
			a.ApplyImportedPatch = func(_ context.Context, repo domain.Repository, input domain.ImportedPatch, done func(domain.Repository, error, error)) {
				applied = input
				done(repo, nil, nil)
			}
			a.run(importPatch, commandTarget{})
			tt := native.NewTester(a.View, 1440, 900)
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			if !tt.Focused("Imported patch file and hunk selection") {
				t.Fatal("loaded patch did not focus the checked file/hunk tree")
			}
			if toolbar, ok := tt.Find("Apply Patch review toolbar"); !ok || toolbar.H != logToolbarHeight {
				t.Fatalf("review toolbar does not use the shared compact height: %+v", toolbar)
			}
			if list, ok := tt.Find("Imported patch file and hunk selection"); !ok || list.H <= 5*rowHeight {
				t.Fatalf("checked tree is not the primary review area: %+v", list)
			}
			if _, ok := tt.Access("Imported patch preview"); ok {
				t.Fatal("raw patch diff is visible before it is requested")
			}
			exportSessionScreenshot(t, tt, "f6-apply-patch-review-"+theme)

			click("@@ -20 +20 @@")
			if a.patchImport.doc.Version != "" || len(a.patchImport.doc.Files[0].Hunks) != 1 {
				t.Fatal("hunk selection retained a stale preview")
			}
			click(commandLabel(browseImportedPatch))
			if a.patchImport.source != secondSource || len(previewSources) != 2 || previewSources[1] != secondSource || !a.patchImport.chosen["src/file.txt"][1] {
				t.Fatal("Browse did not reload the new source with a fresh selection")
			}
			click(commandLabel(browseImportedPatch))
			if a.patchImport == nil || a.patchImport.source != secondSource {
				t.Fatal("canceling Browse discarded the current patch")
			}

			click(commandLabel(selectImportedAll))
			click(commandLabel(clearImportedSelection))
			if a.patchImport.doc.Text != "" || !tt.HasText("Selected 0 of 1 files") {
				t.Fatal("empty selection did not update the review totals")
			}
			if button, ok := tt.Access("Apply Patch"); !ok || !button.Disabled {
				t.Fatal("empty selection enabled Apply Patch")
			}
			if button, ok := tt.Access(commandLabel(toggleImportedDiff)); !ok || !button.Disabled {
				t.Fatal("empty selection enabled the diff action")
			}
			click(commandLabel(selectImportedAll))
			click("Change Directory Paths")
			if !tt.Focused("Patch destination directory") {
				t.Fatal("mapping popup did not focus its target folder")
			}
			tt.Type("mapped")
			click("Patch strip depth")
			tt.Key(0, native.KeyDown)
			tt.Key(0, native.KeyEnter)
			if a.patchImport.directory != "mapped" || a.patchImport.doc.Directory != "mapped" || a.patchImport.doc.Strip != 2 || a.patchImport.doc.Version != "" || a.patchImport.ack {
				t.Fatal("mapping did not invalidate the previous preview and confirmation")
			}
			if got := a.patchImport.selectedPatchMapping(); got != "src/file.txt → mapped/file.txt" {
				t.Fatalf("mapped path = %q", got)
			}
			click("Change Directory Paths")
			click(commandLabel(toggleImportedDiff))
			if _, ok := tt.Access("Imported patch preview"); !ok || !tt.HasText("Source diff · src/file.txt → mapped/file.txt") {
				t.Fatal("on-demand diff does not show the selected mapped path")
			}
			if list, ok := tt.Find("Imported patch file and hunk selection"); !ok || list.H < 3*rowHeight {
				t.Fatalf("on-demand diff collapsed the checked tree: %+v", list)
			}
			exportSessionScreenshot(t, tt, "f6-apply-patch-diff-"+theme)
			click(commandLabel(toggleImportedReverse))
			if !a.patchImport.reverse || !a.patchImport.doc.Reverse || a.patchImport.doc.Version != "" || a.patchImport.ack {
				t.Fatal("reverse reused a stale preview or confirmation")
			}
			click("Preview Target")
			click("Apply the checked selection to the mapped paths, direction and target")
			click("Apply Patch")
			if applied.Version != "reviewed" || applied.Directory != "mapped" || applied.Strip != 2 || !applied.Reverse {
				t.Fatal("Apply Patch did not use the confirmed mapping and direction")
			}
			if a.patchImport == nil || a.patchImport.result == nil || a.patchImport.result.kind != patchResultClean || !tt.HasText("Patch applied cleanly") {
				t.Fatal("clean apply did not produce a clean result")
			}
			if _, ok := tt.Access(commandLabel(resolveImportedPatchConflicts)); ok {
				t.Fatal("clean result exposed Resolve in Changes")
			}
			exportSessionScreenshot(t, tt, "f6-apply-patch-clean-result-"+theme)
			click("Close")
			if a.patchImport != nil {
				t.Fatal("closing the clean result left the dialog open")
			}
		})
	}
}

func TestApplyPatchDialogFailedResultReviewAndCancel(t *testing.T) {
	a, doc := applyPatchDialogFixture(t, true)
	a.PickPatchSource = func(done func(string, error)) { done(filepath.Join(t.TempDir(), "failure.patch"), nil) }
	a.PreviewImportedPatch = func(_ context.Context, _ domain.Repository, _ string, target string, done func(domain.ImportedPatch, error)) {
		doc.Target, doc.Version = target, "preview"
		done(doc, nil)
	}
	a.ReviewImportedPatch = func(_ context.Context, _ domain.Repository, input domain.ImportedPatch, done func(domain.ImportedPatch, error)) {
		input.Version = "reviewed"
		done(input, nil)
	}
	a.ApplyImportedPatch = func(_ context.Context, repo domain.Repository, _ domain.ImportedPatch, done func(domain.Repository, error, error)) {
		done(repo, errors.New("write failed"), nil)
	}
	a.run(importPatch, commandTarget{})
	tt := native.NewTester(a.View, 1440, 900)
	for _, label := range []string{"Apply the checked selection to the mapped paths, direction and target", "Apply Patch"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if a.patchImport == nil || a.patchImport.result == nil || a.patchImport.result.kind != patchResultFailed || !tt.HasText("Patch import failed") || !tt.HasText("write failed") {
		t.Fatal("failed apply did not produce a distinct failure result")
	}
	if a.patchImport.doc.Version != "" || a.patchImport.ack {
		t.Fatal("failed result retained write authority")
	}
	if err := tt.Click("Review Patch"); err != nil {
		t.Fatal(err)
	}
	if a.patchImport == nil || a.patchImport.result != nil || !tt.HasText("Patch import failed") || a.patchImportDisabled(applyImportedPatch) == "" {
		t.Fatal("Review Patch did not return to an invalidated review")
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if a.patchImport != nil {
		t.Fatal("Cancel did not close the patch dialog")
	}
}

func TestApplyPatchDialogSourceReadErrorKeepsEmptyReview(t *testing.T) {
	a, _ := applyPatchDialogFixture(t, false)
	a.PickPatchSource = func(done func(string, error)) { done(filepath.Join(t.TempDir(), "missing.patch"), nil) }
	a.PreviewImportedPatch = func(_ context.Context, _ domain.Repository, _ string, _ string, done func(domain.ImportedPatch, error)) {
		done(domain.ImportedPatch{}, errors.New("not a patch"))
	}
	a.ReviewImportedPatch = func(_ context.Context, _ domain.Repository, input domain.ImportedPatch, done func(domain.ImportedPatch, error)) {
		done(input, nil)
	}
	a.ApplyImportedPatch = func(context.Context, domain.Repository, domain.ImportedPatch, func(domain.Repository, error, error)) {
	}
	a.run(importPatch, commandTarget{})
	tt := native.NewTester(a.View, 1440, 900)
	if a.patchImport == nil {
		t.Fatal("patch dialog did not open")
	}
	if !tt.HasText("No changes detected") || !tt.HasText("Could not preview patch") || !strings.Contains(a.patchImport.message, "not a patch") {
		t.Fatal("source failure did not preserve an empty, actionable review")
	}
	if button, ok := tt.Access(commandLabel(browseImportedPatch)); !ok || button.Disabled {
		t.Fatal("empty review did not retain Browse")
	}
	if button, ok := tt.Access("Apply Patch"); !ok || !button.Disabled {
		t.Fatal("empty source failure enabled Apply Patch")
	}
}

func TestImportPatchDisabledWhileResolvingConflicts(t *testing.T) {
	a, _ := applyPatchDialogFixture(t, true)
	a.PickPatchSource = func(func(string, error)) {}
	a.PreviewImportedPatch = func(context.Context, domain.Repository, string, string, func(domain.ImportedPatch, error)) {}
	a.ApplyImportedPatch = func(context.Context, domain.Repository, domain.ImportedPatch, func(domain.Repository, error, error)) {}
	a.ReviewImportedPatch = func(context.Context, domain.Repository, domain.ImportedPatch, func(domain.ImportedPatch, error)) {}
	if reason := a.patchImportDisabled(importPatch); reason != "" {
		t.Fatalf("Import Patch should be enabled before the conflict: %q", reason)
	}
	a.Model.Active().Repository.Conflicts = []domain.MergeConflict{{Path: "src/file.txt"}}
	if reason := a.patchImportDisabled(importPatch); reason != "Finish the current repository operation first" {
		t.Fatalf("Import Patch must stay disabled while conflicts are open: %q", reason)
	}
}
