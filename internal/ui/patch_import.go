package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vela/internal/application"
	"vela/internal/domain"
)

const (
	previewImportedPatch commandID = "patch.import-preview"
	applyImportedPatch   commandID = "patch.import-apply"
	browseImportedPatch  commandID = "patch.import-browse"
	toggleImportedDiff   commandID = "patch.import-toggle-diff"

	resolveImportedPatchConflicts commandID = "patch.import-resolve-conflicts"
)

type patchImportResultKind uint8

const (
	patchResultFailed patchImportResultKind = iota + 1
	patchResultClean
	patchResultConflict
)

type patchImportResult struct {
	kind         patchImportResultKind
	title        string
	detail       string
	conflictPath []string
}

type patchImportDialog struct {
	directory, stripDepth    string
	input                    domain.ImportedPatch
	chosen                   map[string][]bool
	rows                     []patchImportRow
	reverse, showDiff        bool
	focusTree                bool
	mappingOpen              bool
	open, picking, busy, ack bool
	snapshot                 domain.Repository
	source, target, message  string
	doc                      domain.ImportedPatch
	preview                  *editor.State
	result                   *patchImportResult
	diffSplit                float32
	pathsList                ui.ListState
	selectedPath             int
	request                  *readRequest
}

func (a *Workspace) stopPatchImport() {
	if s := a.patchImport; s != nil && !s.busy {
		stopRead(&s.request)
		a.patchImport = nil
	}
}

func (a *Workspace) patchImportDisabled(id commandID) string {
	repo := a.Model.Active().Repository
	if repo.Root == "" || a.PickPatchSource == nil || a.PreviewImportedPatch == nil || a.ApplyImportedPatch == nil || a.ReviewImportedPatch == nil {
		return "Open a local repository with patch import available"
	}
	if repo.IndexVersion == "" || repo.WorktreeVersion == "" {
		return "Refresh the repository first"
	}
	if a.repositoryWrite != "" || a.repositoryRead != nil || repo.Bisect.Active() {
		return "Finish the current repository operation first"
	}
	if id == importPatch {
		if repo.ResolvingConflicts() {
			return "Finish the current repository operation first"
		}
		if a.patchImport != nil || a.patchExport != nil || a.patchDialog != nil || a.repositoryOperation != nil || a.indexConfirmation != nil || a.commitConfirmation != nil || a.repositoryInit != nil || a.repositoryClone != nil || a.projectFile != nil || a.sourceDecision != nil {
			return "Close the current repository dialog first"
		}
		return ""
	}
	s := a.patchImport
	if id == resolveImportedPatchConflicts {
		if s == nil || s.result == nil || s.result.kind != patchResultConflict {
			return "No imported patch conflicts to resolve"
		}
		if s.snapshot.Root != repo.Root || len(repo.Conflicts) == 0 {
			return "Refresh the original repository Changes first"
		}
		return ""
	}
	if repo.ResolvingConflicts() {
		return "Finish the current repository operation first"
	}
	if s == nil || s.busy || s.picking || s.request != nil || s.snapshot.Root != repo.Root {
		return "Wait for a patch file in the original repository"
	}
	if id == browseImportedPatch {
		return ""
	}
	if s.result != nil {
		return "Close or review the patch result first"
	}
	if s.source == "" {
		return "Choose a patch file first"
	}
	if isPatchSelectionCommand(id) && s.input.Text == "" {
		return "Read a patch before selecting its changes"
	}
	if id == toggleImportedDiff && s.doc.Text == "" {
		return "Select at least one patch hunk to show its diff"
	}
	if id == toggleImportedThreeWay {
		if s.doc.ThreeWayReview == nil {
			if s.doc.Version != "" && !s.doc.ThreeWay {
				return application.ErrImportedPatchDirect.Error()
			}
			return "Preview this target to check whether it needs a 3-way merge"
		}
		return s.doc.ThreeWayReview.DisabledReason
	}
	if (id == previewImportedPatch || id == applyImportedPatch) && s.input.Text != "" && s.doc.Text == "" {
		if s.message != "" {
			return s.message
		}
		return "Select at least one patch hunk"
	}
	if id == applyImportedPatch {
		if s.doc.Version == "" || s.doc.Target != s.target || s.doc.Reverse != s.reverse || !s.patchMappingMatches() || !s.ack {
			return "Preview this target and confirm applying the patch"
		}
		for _, path := range s.doc.Paths {
			if a.projectFileDirty(repo.Root, path) {
				return "Save or discard unsaved target documents first"
			}
			if entry := a.repo().preview; entry != nil && entry.source == "project" && projectPathContains(path, entry.path) && entry.modified() {
				return "Save or discard unsaved target documents first"
			}
		}
	}
	return ""
}

func (a *Workspace) choosePatchSource() {
	a.stopPatchExports()
	s := &patchImportDialog{open: true, target: "Working tree", stripDepth: "1", snapshot: a.Model.Active().Repository, selectedPath: -1, diffSplit: patchDialogReviewSplit}
	a.patchImport = s
	a.pickPatchSource(s, true)
}

func (a *Workspace) browsePatchImport() {
	if a.patchImportDisabled(browseImportedPatch) != "" {
		return
	}
	a.pickPatchSource(a.patchImport, false)
}

func (a *Workspace) pickPatchSource(s *patchImportDialog, initial bool) {
	s.picking = true
	s.message = ""
	navigation := a.repositoryNavigation
	a.PickPatchSource(func(path string, err error) {
		if a.patchImport != s || navigation != a.repositoryNavigation || s.snapshot.Root != a.Model.Active().Repository.Root {
			return
		}
		s.picking = false
		if err != nil {
			s.message = "Could not choose patch · " + err.Error()
			return
		}
		if path == "" {
			if initial {
				a.stopPatchImport()
			}
			return
		}
		s.source = path
		s.input, s.doc = domain.ImportedPatch{}, domain.ImportedPatch{}
		s.chosen, s.rows, s.preview = nil, nil, nil
		s.result, s.showDiff, s.mappingOpen = nil, false, false
		s.ack = false
		a.previewPatchImport()
	})
}

func (a *Workspace) previewPatchImport() {
	if a.patchImportDisabled(previewImportedPatch) != "" {
		return
	}
	s := a.patchImport
	if s.input.Text != "" {
		a.reviewSelectedPatch()
		return
	}
	// An explicit new preview may follow a failed apply and its repository
	// refresh. Capture that refreshed identity before asking for confirmation.
	s.snapshot = a.Model.Active().Repository
	s.doc, s.preview, s.ack, s.message = domain.ImportedPatch{}, nil, false, ""
	s.chosen, s.rows = nil, nil
	s.pathsList, s.selectedPath = ui.ListState{}, -1
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	request := &readRequest{cancel: cancel}
	s.request = request
	target, navigation := s.target, a.repositoryNavigation
	a.PreviewImportedPatch(ctx, s.snapshot, s.source, target, func(doc domain.ImportedPatch, err error) {
		if a.patchImport != s || s.request != request || navigation != a.repositoryNavigation || s.snapshot.Root != a.Model.Active().Repository.Root {
			return
		}
		s.request = nil
		if err == nil {
			err = ctx.Err()
		}
		cancel()
		if err != nil {
			s.message = "Could not preview patch · " + err.Error()
			doc.Version = ""
		}
		if doc.Text == "" {
			return
		}
		s.doc = doc
		s.input = doc
		s.chosen = make(map[string][]bool)
		for i, file := range doc.Files {
			s.rows = append(s.rows, patchImportRow{file: i, hunk: -1})
			s.chosen[file.Path] = make([]bool, application.ImportedPatchUnits(file))
			for j := range s.chosen[file.Path] {
				s.chosen[file.Path][j] = true
				if file.Kind == "" {
					s.rows = append(s.rows, patchImportRow{file: i, hunk: j})
				}
			}
		}
		if len(s.rows) > 0 {
			s.selectedPath = 0
		}
		s.focusTree = true
		s.setPatchPreview(doc.Text)
	})
}

func (s *patchImportDialog) setPatchPreview(text string) {
	if len(text) > 256<<10 {
		text = text[:256<<10]
		for !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
	}
	s.preview = &editor.State{Buffer: editor.NewBuffer(text), ReadOnly: true}
}

func (a *Workspace) reviewSelectedPatch() {
	s := a.patchImport
	if s.doc.Text == "" {
		return
	}
	s.snapshot = a.Model.Active().Repository
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	request := &readRequest{cancel: cancel}
	s.request = request
	input, navigation := s.doc, a.repositoryNavigation
	s.doc.Version, s.ack, s.message = "", false, ""
	a.ReviewImportedPatch(ctx, s.snapshot, input, func(doc domain.ImportedPatch, err error) {
		if a.patchImport != s || s.request != request || navigation != a.repositoryNavigation || s.snapshot.Root != a.Model.Active().Repository.Root {
			return
		}
		s.request = nil
		if err == nil {
			err = ctx.Err()
		}
		cancel()
		if doc.Text != "" {
			s.doc = doc
		}
		if err != nil {
			s.message = "Could not check selected patch · " + err.Error()
			s.doc.Version = ""
			return
		}
	})
}

func (a *Workspace) rebuildImportedPatch() {
	s := a.patchImport
	s.ack, s.message = false, ""
	selection := make(map[string][]int)
	for path, chosen := range s.chosen {
		for i, yes := range chosen {
			if yes {
				selection[path] = append(selection[path], i)
			}
		}
	}
	doc, err := application.SelectParsedImportedPatch(s.input, selection)
	if err == nil {
		var depth int
		depth, err = s.patchStripDepth()
		if err == nil {
			doc, err = application.RelocateParsedImportedPatch(doc, depth, s.directory)
		} else {
			doc = domain.ImportedPatch{}
		}
	}
	doc.Target, doc.Reverse = s.target, s.reverse
	s.doc = doc
	if err != nil {
		s.message = err.Error()
	}
	s.setPatchPreview(doc.Text)
}

func (a *Workspace) applyPatchImport() {
	if a.patchImportDisabled(applyImportedPatch) != "" {
		return
	}
	s := a.patchImport
	locked := map[*editor.State]bool{}
	lock := func(entry *tab) {
		if entry == nil || entry.source != "project" || entry.code == nil {
			return
		}
		for _, path := range s.doc.Paths {
			if projectPathContains(path, entry.path) {
				if _, ok := locked[entry.code]; !ok {
					locked[entry.code] = entry.code.ReadOnly
					entry.code.ReadOnly = true
				}
			}
		}
	}
	for i := range a.repo().tabs {
		lock(&a.repo().tabs[i])
	}
	lock(a.repo().split)
	lock(a.repo().preview)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	s.busy, s.message = true, ""
	a.beginRepositoryWrite(s.snapshot.Root, "Applying imported patch…", cancel)
	a.ApplyImportedPatch(ctx, s.snapshot, s.doc, func(updated domain.Repository, err, refreshErr error) {
		canceled := ctx.Err() != nil
		cancel()
		s.busy = false
		for state, readOnly := range locked {
			state.ReadOnly = readOnly
		}
		message := "Applied patch to " + s.doc.Target
		if s.doc.Reverse {
			message = "Applied reverse patch to " + s.doc.Target
		}
		message += fmt.Sprintf(" · -p%d", s.doc.Strip)
		if s.doc.Directory != "" {
			message += " · " + s.doc.Directory
		}
		result := &patchImportResult{kind: patchResultFailed, title: "Patch import failed"}
		var conflicts *domain.ImportedPatchConflicts
		if errors.As(err, &conflicts) {
			message = conflicts.Error()
			result.kind, result.title = patchResultConflict, "Patch applied with conflicts"
			result.conflictPath = importedPatchConflictPaths(updated, s.doc.Paths)
		} else if err != nil {
			message = "Patch import failed · " + err.Error()
			if s.doc.ThreeWay && refreshErr == nil && updated.Root == s.snapshot.Root {
				unmerged, staged := 0, 0
				for _, conflict := range updated.Conflicts {
					if slices.Contains(s.doc.Paths, conflict.Path) {
						unmerged++
					}
				}
				for _, file := range updated.Staged {
					if slices.Contains(s.doc.Paths, file.Path) {
						staged++
					}
				}
				message += fmt.Sprintf(" · %d staged · %d conflicted after refresh", staged, unmerged)
				if unmerged > 0 {
					result.kind, result.title = patchResultConflict, "Patch applied with conflicts"
					result.conflictPath = importedPatchConflictPaths(updated, s.doc.Paths)
				}
			}
			s.doc.Version, s.ack = "", false
		} else {
			if s.doc.ThreeWay {
				message = fmt.Sprintf("3-way patch applied · %d clean · 0 conflicted", len(s.doc.Files))
			}
			result.kind, result.title = patchResultClean, "Patch applied cleanly"
		}
		if canceled && (err == nil || conflicts != nil) {
			message += " · completed after cancellation request"
		}
		result.detail = message
		if refreshErr != nil {
			result.detail += " · Could not refresh: " + refreshErr.Error()
		}
		s.message, s.result = result.detail, result
		a.finishRepositoryWrite(s.snapshot.Root, updated, refreshErr, message)
		// Refresh even after failure/cancellation: Git may have written files
		// before interruption. The existing reader preserves subsequent edits.
		for _, path := range s.doc.Paths {
			a.refreshOpenFileViews(s.snapshot.Root, path)
		}
	})
}

func importedPatchConflictPaths(repo domain.Repository, selected []string) []string {
	var paths []string
	for _, conflict := range repo.Conflicts {
		if slices.Contains(selected, conflict.Path) {
			paths = append(paths, conflict.Path)
		}
	}
	return paths
}

func (a *Workspace) resolvePatchImportConflicts() {
	if a.patchImportDisabled(resolveImportedPatchConflicts) != "" {
		return
	}
	paths := slices.Clone(a.patchImport.result.conflictPath)
	a.stopPatchImport()
	a.run(showCommit, commandTarget{})
	repo := a.Model.Active().Repository
	for _, conflict := range repo.Conflicts {
		if len(paths) != 0 && !slices.Contains(paths, conflict.Path) {
			continue
		}
		a.Model.Active().Working = conflict.Path
		a.repo().commitSource = "working"
		a.repo().locateSelected = true
		break
	}
}
