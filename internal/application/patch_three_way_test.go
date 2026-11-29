package application

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestImportedPatchThreeWaySelectionAndBaseDirection(t *testing.T) {
	for _, size := range []int{40, 64} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			oldID, newID := strings.Repeat("a", size), strings.Repeat("b", size)
			header := "diff --git a/src/file.txt b/src/file.txt\nindex " + oldID + ".." + newID + " 100644\n--- a/src/file.txt\n+++ b/src/file.txt\n"
			first := "@@ -1 +1 @@\n-old\n+new\n"
			text := header + first + "@@ -20 +20 @@\n-old\n+other\n"
			doc, err := SelectImportedPatch(text, map[string][]int{"src/file.txt": {0}})
			if err != nil || doc.Text != header+first {
				t.Fatalf("selection lost full IDs or changed body: %q, %v", doc.Text, err)
			}
			doc, err = RelocateImportedPatch(doc.Text, 2, "target")
			if err != nil || !slices.Equal(doc.Paths, []string{"target/file.txt"}) {
				t.Fatalf("relocation: %v, %v", doc.Paths, err)
			}
			doc.Target = "Working tree"
			for _, reverse := range []bool{false, true} {
				doc.Reverse = reverse
				want := oldID
				if reverse {
					want = newID
				}
				bases, err := ImportedPatchThreeWayBases(doc, size)
				if err != nil || !slices.Equal(bases, []string{want}) {
					t.Fatalf("reverse=%t: bases = %v, %v", reverse, bases, err)
				}
			}
			wrongSize := 104 - size
			if _, err := ImportedPatchThreeWayBases(doc, wrongSize); !errors.Is(err, ErrImportedPatchBaseObjects) {
				t.Fatalf("accepted IDs from the wrong object format: %v", err)
			}
			mode := "diff --git a/src/file.txt b/src/file.txt\nold mode 100644\nnew mode 100755\nindex " + oldID + ".." + newID + "\n--- a/src/file.txt\n+++ b/src/file.txt\n" + first
			modeDoc, err := RelocateImportedPatch(mode, 1, "")
			if err != nil || modeDoc.Files[0].OldMode == modeDoc.Files[0].NewMode {
				t.Fatalf("mode-change fixture did not parse as a mode change: %+v, %v", modeDoc.Files, err)
			}
			modeDoc.Target = "Working tree"
			if _, err := ImportedPatchThreeWayBases(modeDoc, size); err == nil || !strings.Contains(err.Error(), "ordinary text modifications") {
				t.Fatalf("accepted a mode change for 3-way merge: %v", err)
			}
		})
	}
}
