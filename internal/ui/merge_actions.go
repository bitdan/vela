package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

const chooseMergeSource = "Select a branch or tag"

func findMergeConflict(repo domain.Repository, path string) (domain.MergeConflict, bool) {
	for _, conflict := range repo.Conflicts {
		if conflict.Path == path {
			return conflict, true
		}
	}
	return domain.MergeConflict{}, false
}

func (s *repositoryOperationDialog) configureMerge(repo domain.Repository, id commandID, target commandTarget) {
	s.label = commandLabel(id)
	switch id {
	case mergeBranch:
		s.label = "Merge"
		s.detail = "Merge the selected source into the target branch. The source and target are revalidated before Git starts."
		s.op.Kind = domain.StartMerge
		s.mergeSource = target.source
		if s.mergeSource == "" {
			s.mergeSource = chooseMergeSource
		}
	case continueMerge:
		s.op.Kind = domain.ContinueMerge
		s.detail = "Finish the merge on " + repo.CurrentBranch + " using the staged files and Git's merge message."
	case abortMerge:
		s.op.Kind = domain.AbortMerge
		s.detail = "Abort the merge on " + repo.CurrentBranch + " and restore the pre-merge state. Changes made while resolving conflicts may be lost."
	default:
		conflict, _ := findMergeConflict(repo, target.file.Path)
		s.op.Source = conflict.Path
		switch id {
		case acceptCurrent:
			s.op.Kind = domain.AcceptCurrent
			s.label = conflictActionLabel(repo, id)
			side, _ := conflictPaneLabels(repo.Rebase, repo.Sequencer)
			side = strings.ToLower(side)
			s.detail = conflictSideDetail(conflict.Path, side, conflict.Current == "")
		case acceptIncoming:
			s.op.Kind = domain.AcceptIncoming
			s.label = conflictActionLabel(repo, id)
			_, side := conflictPaneLabels(repo.Rebase, repo.Sequencer)
			side = strings.ToLower(side)
			s.detail = conflictSideDetail(conflict.Path, side, conflict.Incoming == "")
		case markResolved:
			s.op.Kind = domain.MarkResolved
			s.detail = fmt.Sprintf("Stage the working tree version or deletion of %q as the resolution.", conflict.Path)
		}
	}
}

func conflictActionLabel(repo domain.Repository, id commandID) string {
	if repo.Rebase.Active() || repo.Sequencer.Active() {
		left, right := conflictPaneLabels(repo.Rebase, repo.Sequencer)
		if id == acceptCurrent {
			return "Accept " + left
		}
		if id == acceptIncoming {
			return "Accept " + right
		}
	}
	return commandLabel(id)
}

func (s *repositoryOperationDialog) configureRebase(repo domain.Repository, id commandID, target commandTarget) {
	s.label = commandLabel(id)
	commit := repo.Rebase.Stopped[:min(8, len(repo.Rebase.Stopped))]
	if commit == "" {
		commit = "the current commit"
	}
	switch id {
	case rebaseBranch:
		s.label, s.op.Kind = "Rebase", domain.StartRebase
		s.detail = "Replay " + repo.CurrentBranch + " onto the selected branch or tag. Replayed commits may receive new IDs."
		s.mergeSource = target.source
		if s.mergeSource == "" {
			s.mergeSource = chooseMergeSource
		}
	case continueRebase:
		s.op.Kind = domain.ContinueRebase
		s.detail = "Continue rebasing " + repo.Rebase.Branch + " with the staged resolution."
		if repo.Rebase.Editing() {
			s.detail = "Resume rebasing " + repo.Rebase.Branch + " after editing " + commit + "."
		}
	case splitRebaseCommit:
		s.op.Kind = domain.SplitRebaseCommit
		s.detail = "Split " + repo.Head + " · " + repo.Rebase.EditSubject + ". Move HEAD to its parent and keep the changes in the working tree so you can stage and commit them in parts."
		if repo.HeadIsRoot {
			s.detail = "Split root commit " + repo.Head + " · " + repo.Rebase.EditSubject + ". Empty the Index and keep all working files. Stage the first part and use Amend to replace the root, then commit the remaining files."
		}
	case skipRebase:
		s.op.Kind = domain.SkipRebase
		s.detail = "Skip " + commit + " while rebasing " + repo.Rebase.Branch + ". Its changes and any resolution for this step will be discarded."
	case abortRebase:
		s.op.Kind = domain.AbortRebase
		s.detail = "Restore " + repo.Rebase.Branch + " and the working tree to their pre-rebase state. Commits created while editing or splitting will be discarded. Uncommitted changes made during this rebase may be lost."
	}
}

func conflictSideDetail(path, side string, deleted bool) string {
	if deleted {
		return fmt.Sprintf("Delete %q as resolved by the %s side. Any working edits to this file will be lost.", path, side)
	}
	return fmt.Sprintf("Replace %q with the %s version and stage it. Any working edits to this file will be lost.", path, side)
}

func (a *Workspace) mergeControls(c *ui.Context, p tokens) {
	s := a.Model.Active()
	repo := s.Repository
	title := "Merge in progress"
	actions := []commandID{continueMerge, abortMerge}
	if repo.Rebase.Editing() {
		title = rebaseEditStopTitle(repo.Rebase)
		actions = []commandID{splitRebaseCommit, continueRebase, abortRebase}
	} else if repo.Rebase.Active() {
		title = "Rebasing " + repo.Rebase.Branch
		if len(repo.Conflicts) > 0 {
			title = "Rebase stopped due to conflicts"
		}
		actions = []commandID{continueRebase, skipRebase, abortRebase}
	} else if repo.Sequencer.Active() {
		title = sequenceTitle(repo.Sequencer) + " in progress"
		if repo.Sequencer.Remaining > 1 {
			title += fmt.Sprintf(" · %d commits remaining", repo.Sequencer.Remaining)
		}
		actions = []commandID{continueSequence, skipSequence, abortSequence}
	} else if len(repo.MergeHeads) == 0 {
		title = "Unmerged files · resolve and stage, then commit"
		actions = nil
	}
	ui.Column(c).FillWidth().Padding(gap, inset).Gap(gap).Children(func() {
		if !repo.Rebase.Editing() {
			title += " · " + fileCount(len(repo.Conflicts)) + " unresolved"
		}
		ui.Text(c, title).FillWidth().Bold()
		ui.Row(c).Gap(gap).Wrap().Children(func() {
			if len(repo.Conflicts) > 0 && (len(repo.MergeHeads) > 0 || repo.Rebase.Active()) {
				target := commandTarget{source: "working", file: domain.File{Path: repo.Conflicts[0].Path, Status: "U"}}
				reason := a.disabledFor(openMergeEditor, target)
				for _, conflict := range repo.Conflicts {
					candidate := commandTarget{source: "working", file: domain.File{Path: conflict.Path, Status: "U"}}
					if candidateReason := a.disabledFor(openMergeEditor, candidate); candidateReason == "" {
						target, reason = candidate, ""
						break
					}
				}
				ui.Button(c.Key("resolve-conflicts"), "Resolve Conflicts").Height(controlHeight).Label("Resolve Conflicts").Disabled(reason != "").Tooltip(reason).OnClick(func() {
					a.run(openMergeEditor, target)
				})
			}
			for _, id := range actions {
				a.button(c, id, sequenceActionLabel(repo, id))
			}
		})
		if i := slices.IndexFunc(repo.Conflicts, func(conflict domain.MergeConflict) bool { return conflict.Path == s.Working }); i >= 0 {
			target := commandTarget{source: "working", file: domain.File{Path: s.Working, Status: "U"}}
			ui.Row(c).Gap(gap).Wrap().Children(func() {
				for _, id := range []commandID{acceptCurrent, acceptIncoming, markResolved} {
					label := conflictActionLabel(repo, id)
					reason := a.disabledFor(id, target)
					ui.Button(c.Key(string(id)), label).Disabled(reason != "").Tooltip(reason).OnClick(func() { a.run(id, target) })
				}
			})
		}
	})
	divider(c, p)
}
