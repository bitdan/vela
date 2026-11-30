package ui

import (
	"slices"

	"vela/internal/domain"
)

func isRepositoryOperationCommand(id commandID) bool {
	switch id {
	case newBranch, checkoutBranch, checkoutRebase, checkoutUpdate, fetch, pull, push, updateBranch, updateProject,
		addRemote, editRemote, removeRemote, renameRemote, editRemoteURLs,
		renameBranch, deleteBranch, newTag,
		mergeBranch, continueMerge, abortMerge, rebaseBranch, continueRebase, skipRebase, abortRebase, splitRebaseCommit, acceptCurrent, acceptIncoming, markResolved,
		cherryPick, revertCommit, continueSequence, skipSequence, abortSequence, resetRevision, stashChanges, unstashChanges, dropStash,
		newWorktree, showWorktrees, removeWorktree, startBisect, bisectGood, bisectBad, bisectSkip, resetBisect, createBisectWorktree:
		return true
	}
	return false
}

func (a *Workspace) repositoryCommandDisabled(id commandID, target commandTarget) (reason string, handled bool) {
	if isRepositoryOperationCommand(id) {
		return a.repositoryOperationDisabled(id, target), true
	}
	switch id {
	case showBisectCandidate:
		repo := a.Model.Active().Repository
		if !repo.Bisect.Active() || !slices.ContainsFunc(repo.History, func(c domain.Commit) bool { return c.Hash == repo.Bisect.Candidate }) {
			return "Candidate is outside the loaded log. Inspect its OID using Git", true
		}
		return "", true
	case openWorktree:
		if a.ReadRepository == nil || a.repositoryWrite != "" {
			return "Wait for Git or connect the repository reader", true
		}
		if !slices.ContainsFunc(a.Model.Active().Repository.Worktrees, func(w domain.Worktree) bool { return w.Path == target.source && !w.Bare && !w.Prunable }) {
			return "Select an available worktree", true
		}
		return "", true
	case commitMock, previewFileCommit, showIgnored, newScratch:
		return "Available in a later Git phase", true
	case stageChanges, unstageChanges:
		return a.indexDisabled(id == stageChanges, target), true
	case commitRepository:
		return a.commitDisabled(), true
	case commitAndPush:
		if a.OperateRepository == nil || len(a.Model.Active().Repository.Remotes) == 0 {
			return "Configure a remote before committing and pushing", true
		}
		return a.commitDisabled(), true
	case refreshChanges, refreshLog, retryHistory:
		if a.repositoryWrite == a.Model.Active().Repository.Root {
			return "Wait for the Git operation to finish", true
		}
	case branchDiff, compareCurrentBranch, showChangesToParents:
		return "This comparison is unavailable for local repositories", true
	case showLoading, showError:
		return "Available in the sample workspace", true
	case previewDiff, openDiff:
		if target.source == "project" {
			if source, _ := a.projectChange(target.file.Path); source == "" {
				return "This file has no local changes", true
			}
		}
	case openRevision:
		if target.file.Status == "D" {
			return "The file was deleted at this revision", true
		}
	}
	return "", false
}

func (a *Workspace) runRepositoryCommand(id commandID, target commandTarget) bool {
	if isRepositoryOperationCommand(id) {
		a.openRepositoryOperation(id, target)
		return true
	}
	switch id {
	case copyPatch, createPatch:
		a.requestPatchExport(id, target)
	case showBlame:
		a.readFileForCommand(id, target)
	case fileHistory:
		a.openFileHistory(target)
	case showBisectCandidate:
		a.selectBisectCandidate()
	case openWorktree:
		a.loadRepository(target.source, false)
	case commitRepository, commitAndPush:
		a.requestCommit(id == commitAndPush)
	case stageChanges, unstageChanges:
		a.requestIndexChange(id == stageChanges, target)
	case previewDiff, openDiff, openCode, openRightSplit, openRevision, compareLocal, compareBefore:
		if a.ReadRepositoryFile != nil {
			a.readFileForCommand(id, target)
		}
	case refreshChanges, refreshLog, retryHistory:
		if a.ReadRepository != nil {
			a.loadRepository(a.Model.Active().Repository.Root, true)
		}
	default:
		return false
	}
	return true
}
