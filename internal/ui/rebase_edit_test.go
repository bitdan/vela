package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	native "github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

func TestInteractiveRebaseEditScreenshots(t *testing.T) {
	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			a, tester, repo, ids := interactiveRebaseUIFixture(t, theme)
			click := func(label string) {
				t.Helper()
				if err := tester.Click(label); err != nil {
					t.Fatal(err)
				}
			}
			paused := repo
			paused.CurrentBranch, paused.Head, paused.HeadMessage = "Detached HEAD", ids[0], "first\n\nOriginal body\n"
			paused.IndexVersion = "edit-index"
			paused.Rebase = domain.RebaseState{Branch: "feature", Original: repo.Head, Onto: ids[3], Stopped: ids[0], EditHead: ids[0], EditSubject: "first", Step: "1"}
			a.CommitRepository = func(context.Context, domain.Repository, string, bool, func(domain.Repository, error, error)) {
				t.Fatal("unexpected Commit")
			}
			a.OperateRepository = func(_ context.Context, snapshot domain.Repository, op domain.RepositoryOperation, done func(domain.Repository, error, error)) {
				switch op.Kind {
				case domain.InteractiveRebase:
					if len(op.RebaseSteps) != 2 || op.RebaseSteps[0] != (domain.InteractiveRebaseStep{Commit: ids[0], Action: domain.RebaseEdit}) {
						t.Fatalf("Edit was not sent as a confirmed step: %+v", op.RebaseSteps)
					}
					done(paused, nil, nil)
				case domain.SplitRebaseCommit:
					if snapshot.Head != paused.Head || snapshot.Rebase != paused.Rebase {
						t.Fatalf("Split did not retain the confirmed stop: %+v", snapshot.Rebase)
					}
					split := paused
					split.Head = ids[3]
					split.Working = []domain.File{{Path: "split.txt", Status: "M"}}
					done(split, nil, nil)
				default:
					t.Fatalf("unexpected operation: %+v", op)
				}
			}
			click("Rebase action " + ids[0])
			tester.Key(0, native.KeyDown)
			tester.Key(0, native.KeyDown)
			tester.Key(0, native.KeyEnter)
			if a.interactiveRebase.entries[0].Action != "Edit" {
				t.Fatal("keyboard did not select Edit")
			}
			click("Rewrite this final sequence and its affected descendants")
			exportSessionScreenshot(t, tester, "interactive-rebase-edit-"+theme)
			click("Run Interactive Rebase")
			if !tester.HasText("Rebase stopped for editing at aaaaaaaa first") {
				t.Fatal("missing Edit stop banner")
			}
			for _, label := range []string{"Split Commit", "Continue Rebase", "Abort Rebase", "Amend last commit"} {
				if item, ok := tester.Access(label); !ok || item.Disabled {
					t.Fatalf("%s is absent or disabled during Edit: %+v; Split reason: %q", label, item, a.disabledFor(splitRebaseCommit, commandTarget{}))
				}
			}
			exportSessionScreenshot(t, tester, "rebase-stopped-for-edit-"+theme)
			a.run(toggleCommit, commandTarget{})
			tester.Frame()
			click("Show Rebase Edit controls")
			if item, ok := tester.Access("Split Commit"); !ok || item.Disabled {
				t.Fatal("status bar did not restore the Edit controls")
			}
			click("Abort Rebase")
			if !strings.Contains(a.repositoryOperation.detail, "Commits created while editing or splitting will be discarded") {
				t.Fatal("Abort confirmation omits the effect on split commits")
			}
			click("Cancel")
			if err := tester.RightClick("Log commit " + ids[0]); err != nil {
				t.Fatal(err)
			}
			if err := tester.ChooseMenuItem("Split Commit"); err != nil {
				t.Fatal(err)
			}
			click("Run Split Commit")
			if got := a.Model.Active().Message; got != paused.HeadMessage {
				t.Fatalf("Commit draft = %q; want %q", got, paused.HeadMessage)
			}
			if reason := a.disabledFor(splitRebaseCommit, commandTarget{}); reason != domain.RebaseEditChangedReason {
				t.Fatalf("Split remained available after HEAD moved: %q", reason)
			}
			if reason := a.disabledFor(continueRebase, commandTarget{}); reason != domain.RebaseEditContinueReason {
				t.Fatalf("dirty Continue reason = %q", reason)
			}
			if item, ok := tester.Access("Continue Rebase"); !ok || !item.Disabled {
				t.Fatalf("dirty Continue button is absent or enabled: %+v", item)
			}
			for _, id := range []commandID{checkoutBranch, checkoutRevision, updateProject, pull, mergeBranch, rebaseFrom, resetRevision} {
				if reason := a.disabledFor(id, commandTarget{}); reason != domain.RebaseEditOperationReason {
					t.Fatalf("%s remained available during Edit: %q", id, reason)
				}
			}
			for _, id := range []commandID{push, commitAndPush, pushUpTo} {
				if reason := a.disabledFor(id, commandTarget{source: "feature"}); reason != domain.RebaseEditPushReason {
					t.Fatalf("%s did not explain the Push restriction: %q", id, reason)
				}
			}
		})
	}
}

func TestInteractiveRebaseEditContinueFailureKeepsStop(t *testing.T) {
	a, tester, repo, ids := interactiveRebaseUIFixture(t, "dark")
	a.run(cancelInteractiveRebase, commandTarget{})
	repo.CurrentBranch, repo.Head, repo.IndexVersion = "Detached HEAD", ids[0], "edit-index"
	repo.Rebase = domain.RebaseState{Branch: "feature", Original: ids[2], Onto: ids[3], Stopped: ids[0], EditHead: ids[0], EditSubject: "first"}
	a.installRepository(repo)
	var finish func(domain.Repository, error, error)
	a.OperateRepository = func(_ context.Context, _ domain.Repository, op domain.RepositoryOperation, done func(domain.Repository, error, error)) {
		if op.Kind != domain.ContinueRebase {
			t.Fatalf("unexpected operation: %v", op.Kind)
		}
		finish = done
	}
	tester.Frame()
	for _, label := range []string{"Continue Rebase", "Run Continue Rebase"} {
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if item, ok := tester.Access("Run Continue Rebase"); finish == nil || !ok || !item.Disabled {
		t.Fatal("Continue was available while Git was pending")
	}
	finish(repo, errors.New("Git refused to continue"), nil)
	tester.Frame()
	if a.Model.Active().Repository.Rebase != repo.Rebase || !tester.HasText("Continue Rebase · Git refused to continue") {
		t.Fatal("Continue failure did not report the error and preserve the Edit stop")
	}
}
