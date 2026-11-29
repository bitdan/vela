package ui

import "vela/internal/domain"

const splitRebaseCommit commandID = "git.split-rebase-commit"

func (a *Workspace) stoppedRebaseCommandReason(id commandID, target commandTarget) string {
	repo := a.Model.Active().Repository
	if !repo.Rebase.Editing() {
		return ""
	}
	switch id {
	case push:
		if target.source == "" || target.source == repo.Rebase.Branch || target.source == "refs/heads/"+repo.Rebase.Branch {
			return domain.RebaseEditPushReason
		}
	case commitAndPush, pushUpTo:
		return domain.RebaseEditPushReason
	case newBranch, checkoutBranch, checkoutRevision, checkoutRebase, checkoutUpdate, updateBranch, updateProject, pull,
		mergeBranch, rebaseBranch, rebaseFrom, cherryPick, revertCommit, cherryPickChanges, revertChanges,
		resetRevision, startBisect, squashCommit, editCommit, fixupCommit, dropCommit, undoCommit:
		return domain.RebaseEditOperationReason
	case skipRebase:
		return "Continue or abort the stopped Edit step"
	}
	return ""
}

func rebaseEditStopTitle(state domain.RebaseState) string {
	title := "Rebase stopped for editing at " + state.EditHead[:min(8, len(state.EditHead))]
	if state.EditSubject != "" {
		title += " " + state.EditSubject
	}
	return title
}
