package ui

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

const (
	confirmInteractiveRebase commandID = "git.confirm-interactive-rebase"
	cancelInteractiveRebase  commandID = "git.cancel-interactive-rebase"
	refreshInteractiveRebase commandID = "git.refresh-interactive-rebase"
	moveRebaseUp             commandID = "git.move-rebase-commit-up"
	moveRebaseDown           commandID = "git.move-rebase-commit-down"
	rebasePick               commandID = "git.rebase-pick-commit"
	rebaseEdit               commandID = "git.rebase-edit-commit"
	rebaseReword             commandID = "git.rebase-reword-commit"
	rebaseSquash             commandID = "git.rebase-squash-commit"
	rebaseFixup              commandID = "git.rebase-fixup-commit"
	rebaseDrop               commandID = "git.rebase-drop-commit"
	resetRebasePlan          commandID = "git.reset-rebase-plan"
)

type interactiveRebaseEntry struct {
	Commit, Action, Message string
}

type interactiveRebaseDialog struct {
	snapshot                                          domain.Repository
	plan                                              domain.CommitRewritePreview
	entries                                           []interactiveRebaseEntry
	request                                           *readRequest
	cancel                                            context.CancelFunc
	problem                                           string
	selected                                          int
	ack, busy                                         bool
	modified, discardOpen, rewordFocus, rewordEditing bool
	selectedFile                                      int
	split, detailsSplit                               float32
	list, descendants, files                          ui.ListState
}

func isInteractiveRebaseCommand(id commandID) bool {
	return id == rebaseFrom || id == confirmInteractiveRebase || id == cancelInteractiveRebase || id == refreshInteractiveRebase ||
		id == moveRebaseUp || id == moveRebaseDown || id == resetRebasePlan || interactiveRebaseAction(id) != ""
}

func interactiveRebaseAction(id commandID) string {
	switch id {
	case rebasePick:
		return "Pick"
	case rebaseEdit:
		return "Edit"
	case rebaseReword:
		return "Reword"
	case rebaseSquash:
		return "Squash"
	case rebaseFixup:
		return "Fixup"
	case rebaseDrop:
		return "Drop"
	}
	return ""
}

func (a *Workspace) interactiveRebaseBaseReason() string {
	repo := a.Model.Active().Repository
	if reason := a.squashBaseReason(); reason != "" {
		return strings.ReplaceAll(reason, "Squash", "Interactive Rebase")
	}
	if err := a.Layout.VersionControl.Git.SafetyPolicy().CheckOperation(repo, domain.RepositoryOperation{Kind: domain.InteractiveRebase}); err != nil {
		return err.Error()
	}
	return ""
}

func (a *Workspace) interactiveRebaseDisabled(id commandID, target commandTarget) string {
	if id == cancelInteractiveRebase {
		if a.interactiveRebase == nil {
			return "No Interactive Rebase dialog"
		}
		return ""
	}
	if reason := a.interactiveRebaseBaseReason(); reason != "" {
		return reason
	}
	if id == rebaseFrom {
		if a.PreviewCommitRewrite == nil {
			return "Interactive Rebase preview is unavailable"
		}
		if a.interactiveRebase != nil || a.squash != nil || a.repositoryOperation != nil || a.patchDialog != nil || a.patchImport != nil || a.commitConfirmation != nil {
			return "Close the current repository dialog"
		}
		selection := a.interactiveRebaseSelection(target)
		if err := application.ValidateCommitRangeSelection(selection, 1); err != nil {
			return err.Error()
		}
		for _, commit := range selection {
			if !slices.ContainsFunc(a.Model.Active().Repository.History, func(candidate domain.Commit) bool { return candidate.Hash == commit }) {
				return "Refresh and select loaded commits"
			}
		}
		return ""
	}
	dialog := a.interactiveRebase
	if dialog == nil || dialog.busy || dialog.request != nil || dialog.snapshot.Root != a.Model.Active().Repository.Root {
		return "Wait for the Interactive Rebase preview in the original repository"
	}
	if id == refreshInteractiveRebase {
		return ""
	}
	if id == resetRebasePlan {
		if !dialog.modified {
			return "The Rebase plan has no changes to reset"
		}
		return ""
	}
	if id == moveRebaseUp || id == moveRebaseDown {
		if dialog.plan.Version == "" || dialog.selected < 0 || dialog.selected >= len(dialog.entries) {
			return "Select a commit in the Rebase plan"
		}
		if id == moveRebaseUp && dialog.selected == 0 || id == moveRebaseDown && dialog.selected == len(dialog.entries)-1 {
			return "The commit is already at the edge of the plan"
		}
		return ""
	}
	if action := interactiveRebaseAction(id); action != "" {
		if dialog.plan.Version == "" || dialog.selected < 0 || dialog.selected >= len(dialog.entries) {
			return "Select a commit in the Rebase plan"
		}
		if (action == "Squash" || action == "Fixup") && dialog.selected == 0 {
			return "The first commit cannot be " + action
		}
		return ""
	}
	repo := a.Model.Active().Repository
	if dialog.rewordEditing {
		return "Apply the Reword message before starting"
	}
	if repo.Head != dialog.snapshot.Head || repo.IndexVersion != dialog.snapshot.IndexVersion || repo.WorktreeVersion != dialog.snapshot.WorktreeVersion {
		return "Repository changed; preview again"
	}
	if dialog.plan.Version == "" || !dialog.ack {
		return "Preview and confirm the final Rebase sequence"
	}
	if err := application.ValidateInteractiveRebasePlan(dialog.plan, dialog.operationSteps()); err != nil {
		return err.Error()
	}
	return ""
}

func (a *Workspace) interactiveRebaseSelection(target commandTarget) []string {
	selection := slices.Sorted(a.repo().logChosen.All())
	if target.source != "" && !a.repo().logChosen.Has(target.source) {
		selection = []string{target.source}
	}
	if len(selection) == 0 {
		if commit, found := a.operationCommit(target); found {
			selection = []string{commit.Hash}
		}
	}
	return selection
}

func (a *Workspace) runInteractiveRebase(id commandID, target commandTarget) {
	switch id {
	case rebaseFrom:
		a.interactiveRebase = &interactiveRebaseDialog{split: rebaseDialogSplit, detailsSplit: rebaseDetailsSplit, selectedFile: -1}
		a.previewInteractiveRebase(a.interactiveRebaseSelection(target))
	case refreshInteractiveRebase:
		a.previewInteractiveRebase(nil)
	case moveRebaseUp, moveRebaseDown:
		dialog := a.interactiveRebase
		offset := -1
		if id == moveRebaseDown {
			offset = 1
		}
		other := dialog.selected + offset
		dialog.entries[dialog.selected], dialog.entries[other] = dialog.entries[other], dialog.entries[dialog.selected]
		dialog.selected = other
		dialog.ack = false
		dialog.modified = true
		dialog.rewordFocus = false
		dialog.rewordEditing = false
	case resetRebasePlan:
		dialog := a.interactiveRebase
		selected := ""
		if dialog.selected >= 0 && dialog.selected < len(dialog.entries) {
			selected = dialog.entries[dialog.selected].Commit
		}
		dialog.entries = nil
		for _, commit := range dialog.plan.RebaseCommits {
			dialog.entries = append(dialog.entries, interactiveRebaseEntry{Commit: commit.Commit, Action: "Pick", Message: commit.Message})
		}
		dialog.selected = 0
		for index, entry := range dialog.entries {
			if entry.Commit == selected {
				dialog.selected = index
				break
			}
		}
		dialog.ack = false
		dialog.modified = false
		dialog.rewordFocus = false
		dialog.rewordEditing = false
		dialog.selectedFile = -1
	case confirmInteractiveRebase:
		a.applyInteractiveRebase()
	case cancelInteractiveRebase:
		dialog := a.interactiveRebase
		if dialog.busy {
			if dialog.cancel != nil {
				dialog.cancel()
			}
			dialog.problem = "Cancellation requested; waiting for Git and refresh"
		} else if dialog.modified {
			dialog.discardOpen = true
		} else {
			stopRead(&dialog.request)
			a.interactiveRebase = nil
		}
	default:
		action := interactiveRebaseAction(id)
		dialog := a.interactiveRebase
		entry := &dialog.entries[dialog.selected]
		if entry.Action != action {
			entry.Action = action
			dialog.modified = true
			dialog.ack = false
		}
		dialog.rewordFocus = action == "Reword"
		dialog.rewordEditing = action == "Reword"
	}
}

func (a *Workspace) previewInteractiveRebase(selection []string) {
	dialog := a.interactiveRebase
	dialog.snapshot = a.Model.Active().Repository
	if selection == nil {
		selection = interactiveRebaseSelection(dialog.entries)
	}
	dialog.plan = domain.CommitRewritePreview{}
	dialog.entries = nil
	dialog.selected = 0
	dialog.ack = false
	dialog.problem = ""
	dialog.modified = false
	dialog.discardOpen = false
	dialog.rewordFocus = false
	dialog.rewordEditing = false
	dialog.selectedFile = -1
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	request := &readRequest{cancel: cancel}
	stopRead(&dialog.request)
	dialog.request = request
	a.PreviewCommitRewrite(ctx, dialog.snapshot, domain.InteractiveRebase, slices.Clone(selection), func(plan domain.CommitRewritePreview, err error) {
		if a.interactiveRebase != dialog || dialog.request != request || a.Model.Active().Repository.Root != dialog.snapshot.Root {
			return
		}
		if err == nil {
			err = ctx.Err()
		}
		stopRead(&dialog.request)
		if err != nil {
			dialog.problem = "Could not preview Interactive Rebase · " + err.Error()
			return
		}
		actual := slices.Clone(plan.Selected)
		expected := slices.Clone(selection)
		slices.Sort(actual)
		slices.Sort(expected)
		if plan.Version == "" || len(plan.RebaseCommits) != len(plan.Selected) || !slices.Equal(actual, expected) || len(plan.Selected)+len(plan.Replay) > 1000 {
			dialog.problem = "Git returned an invalid Interactive Rebase preview"
			return
		}
		for index, commit := range plan.RebaseCommits {
			if commit.Commit != plan.Selected[len(plan.Selected)-1-index] {
				dialog.problem = "Git returned an invalid Interactive Rebase commit identity"
				return
			}
		}
		dialog.plan = plan
		for _, commit := range plan.RebaseCommits {
			dialog.entries = append(dialog.entries, interactiveRebaseEntry{Commit: commit.Commit, Action: "Pick", Message: commit.Message})
		}
		dialog.modified = false
	})
}

func interactiveRebaseSelection(entries []interactiveRebaseEntry) []string {
	selection := make([]string, len(entries))
	for index, entry := range entries {
		selection[index] = entry.Commit
	}
	return selection
}

func (dialog *interactiveRebaseDialog) operationSteps() []domain.InteractiveRebaseStep {
	steps := make([]domain.InteractiveRebaseStep, len(dialog.entries))
	for index, entry := range dialog.entries {
		steps[index] = domain.InteractiveRebaseStep{Commit: entry.Commit, Action: domain.InteractiveRebaseAction(entry.Action)}
		if entry.Action == "Reword" {
			steps[index].Message = entry.Message
		}
	}
	return steps
}

func (a *Workspace) applyInteractiveRebase() {
	dialog := a.interactiveRebase
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	dialog.cancel = cancel
	dialog.busy = true
	dialog.problem = ""
	restoreEditors := a.lockShelfEditors()
	op := domain.RepositoryOperation{Kind: domain.InteractiveRebase, RebaseSteps: dialog.operationSteps(), RebaseVersion: dialog.plan.Version, ConfirmRewrite: dialog.ack}
	a.beginRepositoryWrite(dialog.snapshot.Root, "Interactive Rebase…", cancel)
	a.OperateRepository(ctx, dialog.snapshot, op, func(updated domain.Repository, err, refreshErr error) {
		cancel()
		restoreEditors()
		dialog.cancel = nil
		dialog.busy = false
		message := "Interactive Rebase completed"
		if err != nil {
			message = "Interactive Rebase stopped · " + err.Error()
			dialog.problem = message
			dialog.plan.Version = ""
			dialog.ack = false
		}
		if updated.Rebase.Editing() && refreshErr == nil {
			message = rebaseEditStopTitle(updated.Rebase)
			if err != nil {
				message += " · " + err.Error()
			}
		} else if updated.Rebase.Active() {
			message += " · Rebase is paused; resolve and use Continue, Skip or Abort"
		}
		a.finishRepositoryWrite(dialog.snapshot.Root, updated, refreshErr, message)
		a.refreshHistoricalWriteViews(dialog.snapshot.Root, op)
		if err == nil || updated.Rebase.Active() || a.Model.Active().Repository.Root != dialog.snapshot.Root {
			if a.interactiveRebase == dialog {
				a.interactiveRebase = nil
			}
		}
		if err == nil {
			for index, session := range a.Model.Sessions {
				if session.Repository.Root == dialog.snapshot.Root {
					a.repos[index].logChosen.Clear()
				}
			}
		}
		if refreshErr == nil && updated.Rebase.Editing() && a.Model.Active().Repository.Root == dialog.snapshot.Root {
			a.run(showCommit, commandTarget{})
		}
	})
}

func rebaseSubject(message string) string {
	subject, _, _ := strings.Cut(message, "\n")
	return strings.TrimSpace(subject)
}
