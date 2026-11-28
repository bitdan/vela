package domain

import "fmt"

// ImportedPatch contains the exact bounded input and a target-specific preview
// fingerprint. Version is issued by the adapter after repository preflight.
type ImportedPatch struct {
	Text, Target, Version string
	Directory             string
	Strip                 int
	Reverse               bool
	ThreeWay              bool
	ThreeWayReview        *ImportedPatchThreeWayReview
	Files                 []PatchDocument
	Paths                 []string
	Modes                 map[string]string
	Hunks                 int
}

// A review is attached when direct application failed. Files are keyed by
// mapped destination and populated by the checked three-way preview.
type ImportedPatchThreeWayReview struct {
	DisabledReason string
	Files          map[string]PatchMergeStatus
}

type PatchMergeStatus uint8

const (
	PatchAppliesDirectly PatchMergeStatus = iota + 1
	PatchMergeClean
	PatchMergeConflict
)

// ImportedPatchConflicts reports a completed Git apply that left unmerged
// index entries. Git returns a nonzero status for this outcome.
type ImportedPatchConflicts struct {
	Clean, Conflicted int
}

func (c *ImportedPatchConflicts) Error() string {
	return fmt.Sprintf("3-way patch applied · %d clean · %d conflicted", c.Clean, c.Conflicted)
}
