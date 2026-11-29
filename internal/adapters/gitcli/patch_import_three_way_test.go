package gitcli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vela/internal/application"
	"vela/internal/domain"
)

const threeWayPatchName = "文件 name.txt"

const threeWayPatchBase = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\n"
const threeWayPatchIncoming = "one\ntwo\nthree\nfrom patch\nfive\nsix\nseven\neight\nnine\n"
const threeWayPatchCurrent = "one\ntwo\nthree\nfrom HEAD\nfive\nsix\nseven\neight\nnine\n"

func threeWayPatchFixture(t *testing.T, current string) (*workflowFixture, string) {
	t.Helper()
	f := newWorkflow(t)
	base, incoming := threeWayPatchBase, threeWayPatchIncoming
	if strings.Contains(current, "\r\n") {
		base = strings.ReplaceAll(base, "\n", "\r\n")
		incoming = strings.ReplaceAll(incoming, "\n", "\r\n")
	}
	f.write(threeWayPatchName, base)
	f.git("commit", "-am", "patch base")
	f.write(threeWayPatchName, incoming)
	f.git("commit", "-am", "patch source")
	patch, err := f.g.read(context.Background(), f.root, "diff", "--full-index", "HEAD^", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	f.write(threeWayPatchName, current)
	f.git("commit", "-am", "patch target")
	return f, patch
}

func TestImportedPatchThreeWayApply(t *testing.T) {
	const shifted = "start\none\nlocal two\nthree\nfour\nfive\nsix\nseven\neight\nnine\n"
	const reverseShifted = "start\none\nlocal two\nthree\nfrom patch\nfive\nsix\nseven\neight\nnine\n"
	for _, tc := range []struct {
		name, current, want string
		reverse, conflict   bool
	}{
		{"clean with shifted context", shifted, strings.Replace(shifted, "four", "from patch", 1), false, false},
		{"reverse", reverseShifted, shifted, true, false},
		{"conflict", threeWayPatchCurrent, "", false, true},
		{"CRLF conflict", strings.ReplaceAll(threeWayPatchCurrent, "\n", "\r\n"), "", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, patch := threeWayPatchFixture(t, tc.current)
			ctx := context.Background()
			repo := f.read()
			input := domain.ImportedPatch{Text: patch, Target: "Working tree", Reverse: tc.reverse}
			direct, err := f.g.ReviewImportedPatch(ctx, repo, input)
			if err == nil || direct.ThreeWayReview == nil || direct.ThreeWayReview.DisabledReason != "" {
				t.Fatalf("direct preview should fail and offer 3-way: %+v, %v", direct.ThreeWayReview, err)
			}
			input.ThreeWay = true
			preview, err := f.g.ReviewImportedPatch(ctx, repo, input)
			wantStatus := domain.PatchMergeClean
			if tc.conflict {
				wantStatus = domain.PatchMergeConflict
			}
			if err != nil || preview.Version == "" || preview.ThreeWayReview == nil || preview.ThreeWayReview.Files[threeWayPatchName] != wantStatus {
				t.Fatalf("3-way preview: %+v, %v", preview.ThreeWayReview, err)
			}
			if after := f.read(); after.IndexVersion != repo.IndexVersion || after.WorktreeVersion != repo.WorktreeVersion {
				t.Fatal("preview changed the real index or worktree")
			}
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			if err := f.g.ApplyImportedPatch(canceled, repo, preview); !errors.Is(err, context.Canceled) {
				t.Fatalf("canceled apply: %v", err)
			}
			if after := f.read(); after.IndexVersion != repo.IndexVersion || after.WorktreeVersion != repo.WorktreeVersion {
				t.Fatal("canceled apply changed the index or worktree")
			}
			err = f.g.ApplyImportedPatch(ctx, repo, preview)
			after := f.read()
			if after.Head != repo.Head || after.IndexVersion == repo.IndexVersion {
				t.Fatal("3-way changed HEAD or failed to update the index")
			}
			if !tc.conflict {
				if err != nil || len(after.Conflicts) != 0 || threeWayPatchDisk(t, f, threeWayPatchName) != tc.want ||
					f.git("show", ":0:"+threeWayPatchName)+"\n" != tc.want {
					t.Fatalf("clean 3-way did not update both targets: %v", err)
				}
				return
			}
			var conflicts *domain.ImportedPatchConflicts
			if !errors.As(err, &conflicts) || conflicts.Conflicted != 1 || conflicts.Clean != 0 ||
				len(after.Conflicts) != 1 || after.Conflicts[0].Path != threeWayPatchName ||
				len(after.MergeHeads) != 0 || after.Rebase.Active() || after.Sequencer.Active() {
				t.Fatalf("wrong standalone conflict outcome: %v, %+v", err, after.Conflicts)
			}
			doc, err := f.g.ReadMergeDocument(ctx, after, threeWayPatchName)
			incoming, resolution := threeWayPatchIncoming, "resolved\n"
			if strings.Contains(tc.current, "\r\n") {
				incoming = strings.ReplaceAll(incoming, "\n", "\r\n")
				resolution = "resolved\r\n"
			}
			if err != nil || doc.Current != tc.current || doc.Incoming != incoming || !strings.Contains(doc.Result, "<<<<<<<") {
				t.Fatalf("could not open conflict editor document: %+v, %v", doc, err)
			}
			if _, err := f.g.ReviewImportedPatch(ctx, after, input); err == nil {
				t.Fatal("another import accepted an unmerged target")
			}
			op := domain.RepositoryOperation{Kind: domain.SaveMergeResult, Source: threeWayPatchName,
				Conflict: doc.Conflict, WorktreeVersion: doc.WorktreeVersion, Result: resolution}
			if err := f.g.ExecuteRepositoryOperation(ctx, after, op); err != nil {
				t.Fatal(err)
			}
			staged, err := f.g.readBlob(ctx, repo.Root, ":0:"+threeWayPatchName)
			if resolved := f.read(); len(resolved.Conflicts) != 0 || resolved.Head != repo.Head || err != nil ||
				staged != resolution || threeWayPatchDisk(t, f, threeWayPatchName) != resolution {
				t.Fatal("resolving the standalone conflict did not stage the result")
			}
		})
	}
}

func threeWayPatchDisk(t *testing.T, f *workflowFixture, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.root, path))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestImportedPatchThreeWayGitCheckAndConflictStages(t *testing.T) {
	f, patch := threeWayPatchFixture(t, threeWayPatchCurrent)
	ctx := context.Background()
	t.Log(f.git("--version"))
	before := f.git("ls-files", "-s")
	check, err := f.g.runInput(ctx, f.root, patch, "-c", "core.autocrlf=false", "apply", "--check", "--3way", "-")
	t.Logf("conflicting --check --3way exit %d: %s", check.exitCode, strings.TrimSpace(check.stderr))
	if err != nil || check.exitCode != 0 || f.git("ls-files", "-s") != before || threeWayPatchDisk(t, f, threeWayPatchName) != threeWayPatchCurrent {
		t.Fatalf("--check --3way did not leave index and worktree unchanged: %v", err)
	}
	base := f.git("rev-parse", "HEAD^^:"+threeWayPatchName)
	abbreviated := strings.Replace(patch, base+"..", base[:12]+"..", 1)
	if check, err := f.g.runInput(ctx, f.root, abbreviated, "apply", "--3way", "--check", "-"); err != nil {
		t.Fatalf("Git rejected a uniquely abbreviated base (Vela requires full IDs): %d %v", check.exitCode, err)
	}
	missing := strings.Replace(patch, base+"..", strings.Repeat("f", len(base))+"..", 1)
	if check, err := f.g.runInput(ctx, f.root, missing, "apply", "--3way", "--check", "-"); err == nil || check.exitCode != 1 {
		t.Fatalf("Git accepted a missing base for this nonapplicable patch: %d %v", check.exitCode, err)
	}
	withoutIndex := patch[:strings.Index(patch, "\nindex ")] + patch[strings.Index(patch, "\n--- "):]
	if check, err := f.g.runInput(ctx, f.root, withoutIndex, "apply", "--3way", "--check", "-"); err == nil || check.exitCode != 1 {
		t.Fatalf("Git accepted this nonapplicable patch without base metadata: %d %v", check.exitCode, err)
	}
	out, err := f.g.runInput(ctx, f.root, patch, "-c", "core.autocrlf=false", "apply", "--3way", "-")
	if err == nil || out.exitCode != 1 {
		t.Fatalf("conflicted apply exit %d: %v", out.exitCode, err)
	}
	for stage, want := range map[string]string{"1": threeWayPatchBase, "2": threeWayPatchCurrent, "3": threeWayPatchIncoming} {
		if got := f.git("show", ":"+stage+":"+threeWayPatchName); got+"\n" != want {
			t.Errorf("stage %s = %q, want %q", stage, got, want)
		}
	}
	if disk := threeWayPatchDisk(t, f, threeWayPatchName); !strings.Contains(disk, "<<<<<<<") || !strings.Contains(disk, ">>>>>>>") {
		t.Errorf("missing conflict markers: %q", disk)
	}
}

func TestImportedPatchThreeWayDisabled(t *testing.T) {
	f, patch := threeWayPatchFixture(t, threeWayPatchCurrent)
	ctx := context.Background()
	base := f.git("rev-parse", "HEAD^^:"+threeWayPatchName)
	incoming := f.git("rev-parse", "HEAD^:"+threeWayPatchName)
	missing := strings.Repeat("f", len(base))
	add := "diff --git a/new.txt b/new.txt\nnew file mode 100644\nindex 0000000..1234567\n--- /dev/null\n+++ b/new.txt\n@@ -0,0 +1 @@\n+new\n"
	repo := f.read()
	assertDisabled := func(repo domain.Repository, input domain.ImportedPatch, reason string) {
		t.Helper()
		preview, err := f.g.ReviewImportedPatch(ctx, repo, input)
		if err == nil || preview.Version != "" || preview.ThreeWayReview == nil || !strings.Contains(preview.ThreeWayReview.DisabledReason, reason) {
			t.Fatalf("expected disabled reason %q: %+v, %v", reason, preview.ThreeWayReview, err)
		}
	}
	for _, tc := range []struct {
		name, text, target, reason string
		reverse                    bool
	}{
		{"abbreviated", strings.Replace(patch, base+"..", base[:7]+"..", 1), "Working tree", application.ErrImportedPatchBaseObjects.Error(), false},
		{"missing base", strings.Replace(patch, base+"..", missing+"..", 1), "Working tree", application.ErrImportedPatchBaseObjects.Error(), false},
		{"commit is not a blob", strings.Replace(patch, base+"..", repo.Head+"..", 1), "Working tree", application.ErrImportedPatchBaseObjects.Error(), false},
		{"missing reverse base", strings.Replace(patch, ".."+incoming, ".."+missing, 1), "Working tree", application.ErrImportedPatchBaseObjects.Error(), true},
		{"structural selection", patch + add, "Working tree", "ordinary text modifications", false},
		{"index only", patch, "Index only", "Working tree target", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertDisabled(repo, domain.ImportedPatch{Text: tc.text, Target: tc.target, Reverse: tc.reverse}, tc.reason)
		})
	}
	input := domain.ImportedPatch{Text: patch, Target: "Working tree"}
	f.git("config", "merge.text.driver", "false")
	assertDisabled(repo, input, "built-in text merge driver")
	f.git("config", "--unset", "merge.text.driver")
	f.write(threeWayPatchName, threeWayPatchCurrent+"unstaged\n")
	assertDisabled(f.read(), input, application.ErrImportedPatchDirtyTargets.Error())
	f.git("add", "--", threeWayPatchName)
	assertDisabled(f.read(), input, application.ErrImportedPatchDirtyTargets.Error())
	f.write(threeWayPatchName, threeWayPatchBase)
	f.git("commit", "-am", "base applies directly again")
	repo = f.read()
	direct, err := f.g.ReviewImportedPatch(ctx, repo, input)
	if err != nil || direct.Version == "" || direct.ThreeWayReview != nil {
		t.Fatalf("working direct apply should hide the 3-way option: %+v, %v", direct.ThreeWayReview, err)
	}
	direct.ThreeWay = true
	if err := f.g.ApplyImportedPatch(ctx, repo, direct); err == nil {
		t.Fatal("a direct confirmation authorized a 3-way write")
	}
}

func TestImportedPatchThreeWayMixedRelocatedSelection(t *testing.T) {
	ctx := context.Background()
	f := newWorkflow(t)
	for _, dir := range []string{"source", "target"} {
		if err := os.Mkdir(filepath.Join(f.root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	names := []string{"a direct.txt", "b clean 文件.txt", "c conflict.txt"}
	base := threeWayPatchBase
	for i := 10; i <= 30; i++ {
		base += fmt.Sprintf("line %d\n", i)
	}
	incoming := strings.Replace(base, "four", "from patch", 1)
	for _, name := range names {
		f.write("source/"+name, base)
		f.write("target/"+name, base)
	}
	f.git("add", ".")
	f.git("commit", "-m", "patch bases and targets")
	for i, name := range names {
		text := incoming
		if i == 1 {
			text = strings.Replace(text, "line 29", "unselected change", 1)
		}
		f.write("source/"+name, text)
	}
	f.git("commit", "-am", "patch source")
	patch := f.git("diff", "--full-index", "HEAD^", "HEAD") + "\n"
	shifted := "start\n" + strings.Replace(base, "two", "local two", 1)
	f.write("target/"+names[1], shifted)
	f.write("target/"+names[2], strings.Replace(base, "four", "from HEAD", 1))
	f.git("commit", "-am", "patch targets")
	f.write(threeWayPatchName, "unrelated staged\n")
	f.git("add", "--", threeWayPatchName)
	f.write(threeWayPatchName, "unrelated unstaged\n")
	repo := f.read()
	input, err := application.SelectImportedPatch(patch, map[string][]int{"source/" + names[0]: {0}, "source/" + names[1]: {0}, "source/" + names[2]: {0}})
	if err != nil {
		t.Fatal(err)
	}
	input.Target, input.Directory, input.Strip, input.ThreeWay = "Working tree", "target", 2, true
	objects := f.git("cat-file", "--batch-all-objects", "--batch-check")
	doc, err := f.g.ReviewImportedPatch(ctx, repo, input)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []domain.PatchMergeStatus{domain.PatchAppliesDirectly, domain.PatchMergeClean, domain.PatchMergeConflict} {
		if got := doc.ThreeWayReview.Files["target/"+names[i]]; got != want {
			t.Errorf("%s preview status %v, want %v", names[i], got, want)
		}
	}
	if f.git("cat-file", "--batch-all-objects", "--batch-check") != objects {
		t.Fatal("preview created objects in the real repository")
	}
	f.write("target/"+names[1], shifted+"late edit\n")
	if err := f.g.ApplyImportedPatch(ctx, repo, doc); err == nil || threeWayPatchDisk(t, f, "target/"+names[1]) != shifted+"late edit\n" {
		t.Fatalf("a stale preview overwrote the changed target: %v", err)
	}
	f.write("target/"+names[1], shifted)
	repo = f.read()
	doc, err = f.g.ReviewImportedPatch(ctx, repo, input)
	if err != nil {
		t.Fatal(err)
	}
	var outcome *domain.ImportedPatchConflicts
	if err := f.g.ApplyImportedPatch(ctx, repo, doc); !errors.As(err, &outcome) || outcome.Clean != 2 || outcome.Conflicted != 1 {
		t.Fatalf("expected a mixed result: %v", err)
	}
	for i, want := range []string{incoming, strings.Replace(shifted, "four", "from patch", 1)} {
		name := "target/" + names[i]
		if disk, stage := threeWayPatchDisk(t, f, name), f.git("show", ":0:"+name)+"\n"; disk != want || stage != want {
			t.Errorf("%s disk/index mismatch: %q / %q", name, disk, stage)
		}
	}
	if after := f.read(); after.Head != repo.Head || len(after.Conflicts) != 1 || after.Conflicts[0].Path != "target/"+names[2] ||
		f.git("show", ":0:"+threeWayPatchName) != "unrelated staged" || threeWayPatchDisk(t, f, threeWayPatchName) != "unrelated unstaged\n" {
		t.Fatal("mixed import changed unrelated files, moved HEAD or lost the mapped conflict")
	}
}
