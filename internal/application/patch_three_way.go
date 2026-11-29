package application

import (
	"errors"
	"strings"

	"vela/internal/domain"
)

var ErrImportedPatchBaseObjects = errors.New("Patch has no base objects for a 3-way merge")
var ErrImportedPatchDirtyTargets = errors.New("3-way merge requires the target files to match HEAD in the Index and working tree")
var ErrImportedPatchDirect = errors.New("Patch applies directly")

// ImportedPatchThreeWayBases validates the application-level selection rules.
// Object availability and target cleanliness are checked against the live
// repository by the adapter. Reverse swaps which blob must be available.
func ImportedPatchThreeWayBases(doc domain.ImportedPatch, oidSize int) ([]string, error) {
	if doc.Target != "Working tree" {
		return nil, errors.New("3-way merge is only available for the Working tree target")
	}
	if len(doc.Files) == 0 {
		return nil, errors.New("Select at least one patch hunk")
	}
	for _, file := range doc.Files {
		if file.Kind != "" || file.Binary || file.OldMode != file.NewMode || len(file.Hunks) == 0 {
			return nil, errors.New("3-way merge only supports ordinary text modifications")
		}
	}
	fullID := func(id string) bool {
		return (oidSize == 40 || oidSize == 64) && len(id) == oidSize &&
			strings.Trim(id, "0123456789abcdef") == "" && strings.Trim(id, "0") != ""
	}
	bases := make([]string, len(doc.Files))
	for i, file := range doc.Files {
		if !fullID(file.OldBlob) || !fullID(file.NewBlob) {
			return nil, ErrImportedPatchBaseObjects
		}
		bases[i] = file.OldBlob
		if doc.Reverse {
			bases[i] = file.NewBlob
		}
	}
	return bases, nil
}
