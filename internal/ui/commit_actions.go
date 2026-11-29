package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

type commitChange struct {
	warnings       *application.CommitWarnings
	warningConsent string
	repo           domain.Repository
	repository     int
	changelists    application.ChangelistState
	message        string
	amend          bool
	push           bool
}

type emptyChangelistConfirmation struct {
	repository int
	ids        []string
	names      []string
}

const (
	commitMessageHistory      commandID = "git.commit-message-history"
	showCommitOptions         commandID = "workspace.show-commit-options"
	commitMessageHistoryLimit           = 25
)

func commitHistoryMessage(entry domain.Commit) string {
	if entry.Body == "" {
		return entry.Subject
	}
	return entry.Subject + "\n\n" + entry.Body
}

func (a *Workspace) commitMessageEditor(c *ui.Context, p tokens, busy, amendDisabled bool) {
	s := a.Model.Active()
	logToolbarRow(c).Label("Commit message toolbar").Children(func() {
		ui.Checkbox(c, &s.Amend, "Amend").Height(logActionSize).
			Disabled(busy || amendDisabled).
			OnChange(func() {
				if s.Amend && strings.TrimSpace(s.Message) == "" {
					s.Message = s.Repository.HeadMessage
				}
			})
		history := logCompactIcon(c, p, commandLabel(commitMessageHistory), commitIcons[commitMessageHistory])
		reason := a.disabledFor(commitMessageHistory, commandTarget{})
		tooltip := commandLabel(commitMessageHistory)
		if reason != "" {
			tooltip = reason
		}
		history.Disabled(reason != "").Tooltip(tooltip)
		toolbarPopoverMenu(history, p, func(m *ui.Menu) {
			m.MaxWidth(logFilterSelectorWidth)
			count := 0
			for _, entry := range s.Repository.History {
				message := commitHistoryMessage(entry)
				if strings.TrimSpace(message) == "" {
					continue
				}
				label := entry.Subject
				if label == "" {
					label, _, _ = strings.Cut(message, "\n")
				}
				if m.Item(label).ID("commit-message-history:" + entry.Hash).Tooltip(message).Chosen() {
					s.Message = message
				}
				count++
				if count == commitMessageHistoryLimit {
					break
				}
			}
		})
	})
	ui.TextArea(c, &s.Message).Label("Commit message").Placeholder("Commit Message").
		Height(commitMessageHeight).FillWidth().Disabled(busy)
}

func (a *Workspace) commitOptionsButton(c *ui.Context, p tokens) {
	reason := a.disabledFor(showCommitOptions, commandTarget{})
	tooltip := commandLabel(showCommitOptions)
	if reason != "" {
		tooltip = reason
	}
	logCompactIcon(c, p, commandLabel(showCommitOptions), commitIcons[showCommitOptions]).
		Disabled(reason != "").Tooltip(tooltip).OnClick(func() { a.run(showCommitOptions, commandTarget{}) })
}

func (a *Workspace) commitForm(c *ui.Context, p tokens) {
	s := a.Model.Active()
	busy := a.repositoryWrite == s.Repository.Root
	divider(c, p)
	ui.Column(c).FillWidth().Padding(commitPanelVerticalInset, gap).Gap(logToolbarGap).Children(func() {
		a.commitMessageEditor(c, p, busy, s.Repository.Head == "" || s.Repository.CurrentBranch == "Detached HEAD" && !s.Repository.Rebase.Editing())
		ui.Row(c).FillWidth().AlignItems(ui.Center).Label("Commit actions").Children(func() {
			label, access := "Commit", "Create Commit"
			if s.Amend {
				label, access = "Amend", "Amend Commit"
			}
			reason := a.disabledFor(commitRepository, commandTarget{})
			ui.PrimaryButton(c, label).Height(controlHeight).Label(access).Disabled(reason != "").Tooltip(reason).
				OnClick(func() { a.run(commitRepository, commandTarget{}) })
			if len(s.Repository.Remotes) > 0 {
				a.button(c, commitAndPush, commandLabel(commitAndPush))
			}
			ui.Box(c).Grow(1)
			a.commitOptionsButton(c, p)
		})
	})
}

func (a *Workspace) commitDisabled() string {
	s := a.Model.Active()
	switch {
	case a.CommitRepository == nil:
		return "Commit is unavailable"
	case a.repositoryWrite != "" || a.repositoryRead != nil || a.indexConfirmation != nil || a.commitConfirmation != nil || a.repositoryOperation != nil:
		return "Wait for the current Git operation to finish"
	case s.Repository.IndexVersion == "":
		return "Refresh the repository before committing"
	case s.Repository.Bisect.Active():
		return "End Bisect before committing"
	case s.Repository.CurrentBranch == "Detached HEAD" && !s.Repository.Rebase.Editing():
		return "Check out a local branch before committing"
	case s.Amend && s.Repository.Head == "":
		return "There is no commit to amend"
	case !s.Amend && len(s.Repository.Staged) == 0:
		return "No staged changes"
	case strings.TrimSpace(s.Message) == "":
		return "Enter a commit message"
	}
	if s.Amend {
		branch := s.Repository.CurrentBranch
		if s.Repository.Rebase.Editing() {
			branch = s.Repository.Rebase.Branch
		}
		protected, err := domain.ProtectedBranch(a.Layout.VersionControl.Git.ProtectedBranches, branch)
		if err != nil {
			return err.Error()
		}
		if protected {
			return "Amend is disabled on a protected branch"
		}
	}
	for _, file := range s.Repository.Working {
		if file.Status == "U" {
			return "Resolve the index conflicts before committing"
		}
	}
	if warning := a.Layout.VersionControl.Commit.Inspect(s.Message); warning != "" {
		return warning
	}
	return ""
}

func (a *Workspace) requestCommit(push bool) {
	s := a.Model.Active()
	lists := application.CloneChangelists(s.Changelists)
	lists.Normalize(s.Repository)
	change := &commitChange{repo: s.Repository, repository: a.Model.Index, changelists: lists, message: s.Message, amend: s.Amend, push: push}
	if change.amend {
		a.commitConfirmation = change
		return
	}
	a.applyCommit(change)
}

func (a *Workspace) confirmAmend(c *ui.Context) {
	change := a.commitConfirmation
	if change.warnings != nil {
		a.commitWarningDialog(c)
		return
	}
	message := fmt.Sprintf("Replace commit %s on %s in %s using the commit message and the current index (%s staged).",
		change.repo.Head[:min(8, len(change.repo.Head))], change.repo.CurrentBranch, change.repo.Name, fileCount(len(change.repo.Staged)))
	open := true
	result := ui.AlertDialog(c, &open, "Amend last commit?", message, "Cancel", "Replace Commit")
	if !open || result == 1 {
		a.commitConfirmation = nil
	}
	if result == 1 && a.repositoryWrite == "" && a.Model.Active().Repository.Root == change.repo.Root {
		a.applyCommit(change)
	}
}

func (a *Workspace) applyCommit(change *commitChange) {
	root := change.repo.Root
	progress, success, failure := "Creating commit…", "Created commit", "Commit failed"
	if change.amend {
		progress, success, failure = "Amending commit…", "Amended commit", "Amend failed"
	}
	ctx, cancel := context.WithCancel(context.Background())
	ctx = application.WithCommitWarningConsent(ctx, change.warningConsent)
	showPushDialog := a.Layout.VersionControl.Git.ShowPushDialog
	a.beginRepositoryWrite(root, progress, cancel)
	a.CommitRepository(ctx, change.repo, change.message, change.amend, func(repo domain.Repository, err, refreshErr error) {
		wasCanceled := ctx.Err() != nil
		var warnings *application.CommitWarnings
		if errors.As(err, &warnings) {
			a.finishRepositoryWrite(root, repo, refreshErr, "Commit requires warning confirmation")
			if !wasCanceled && refreshErr == nil && a.Model.Active().Repository.Root == root {
				change.warnings = warnings
				a.commitConfirmation = change
			}
			return
		}
		message := success
		if err != nil {
			message = failure + " · " + err.Error()
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
				message = "Git did not confirm the operation · " + err.Error()
			}
		} else {
			for i := range a.Model.Sessions {
				s := &a.Model.Sessions[i]
				if s.Repository.Root == root && s.Message == change.message {
					s.Message, s.Amend = "", false
					break
				}
			}
			message += " on " + change.repo.CurrentBranch
		}
		a.finishRepositoryWrite(root, repo, refreshErr, message)
		if err == nil && refreshErr == nil && repo.Root == root {
			a.reconcileCommittedChangelists(change, repo)
		}
		if change.push && !wasCanceled && err == nil && refreshErr == nil && a.Model.Active().Repository.Root == root && repo.CurrentBranch == change.repo.CurrentBranch &&
			a.disabledFor(push, commandTarget{}) == "" {
			a.openRepositoryOperation(push, commandTarget{})
			a.repositoryOperation.afterCommit = true
			upstream := repo.Upstreams[repo.CurrentBranch]
			op := a.repositoryOperation.op
			if !showPushDialog && upstream.Remote != "" && upstream.Remote != "." && upstream.Branch != "" && upstream == change.repo.Upstreams[change.repo.CurrentBranch] && repo.RemoteVersion != "" && repo.RemoteVersion == change.repo.RemoteVersion && op.Branch == repo.CurrentBranch && op.Remote == upstream.Remote && op.Target == upstream.Branch && !op.SetUpstream {
				a.applyRepositoryOperation(a.repositoryOperation)
			}
		}
	})
}

func (a *Workspace) reconcileCommittedChangelists(change *commitChange, repo domain.Repository) {
	if change.repository < 0 || change.repository >= len(a.Model.Sessions) {
		return
	}
	session := &a.Model.Sessions[change.repository]
	if session.Repository.Root != change.repo.Root {
		return
	}
	// The request-time snapshot only identifies which lists the commit used;
	// policies apply to the current state so later list edits are not lost.
	affected := change.changelists.CommitOwners(change.repo)
	empty := session.Changelists.ApplyCommit(affected, repo)
	if len(empty) == 0 {
		return
	}
	switch session.Changelists.Policy().EmptyInactive {
	case "Remove":
		a.removeEmptyChangelists(change.repository, empty)
	case "Show options":
		confirmation := &emptyChangelistConfirmation{repository: change.repository, ids: slices.Clone(empty)}
		for _, id := range empty {
			for _, list := range session.Changelists.Lists {
				if list.ID == id {
					confirmation.names = append(confirmation.names, list.Name)
				}
			}
		}
		a.emptyChangelists = confirmation
	}
}
