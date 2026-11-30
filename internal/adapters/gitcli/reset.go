package gitcli

import (
	"context"
	"errors"
	"strings"

	"vela/internal/domain"
)

func (g *Executor) verifyWorktree(ctx context.Context, repo domain.Repository) error {
	if repo.WorktreeVersion == "" {
		return errors.New("refresh the repository before changing working files")
	}
	version, err := g.worktreeVersion(ctx, repo.Root)
	if err != nil {
		return err
	}
	if version != repo.WorktreeVersion {
		return ErrStaleIndex
	}
	return nil
}

func (g *Executor) reset(ctx context.Context, repo domain.Repository, index string, op domain.RepositoryOperation) error {
	if repo.Head == "" || repo.CurrentBranch == "Detached HEAD" {
		return errors.New("check out a local branch with a commit before resetting")
	}
	if err := g.checkOperationState(ctx, repo.Root, "", false); err != nil {
		return err
	}
	if op.Mode == "Soft" && len(conflictsFromIndex(index)) > 0 {
		return errors.New("resolve index conflicts before Soft reset; Mixed or Hard can clear unmerged entries")
	}
	if err := g.verifyWorktree(ctx, repo); err != nil {
		return err
	}
	switch op.Mode {
	case "Soft", "Mixed", "Hard":
	default:
		return errors.New("choose Soft, Mixed or Hard reset")
	}
	target, err := g.resolveSource(ctx, repo, op.Source)
	if err != nil {
		return err
	}
	if op.Mode == "Hard" {
		if err := g.protectWorktreePaths(ctx, repo.Root, repo.Head, target); err != nil {
			return err
		}
		if err := rejectSubmoduleIndex(index); err != nil {
			return err
		}
	}
	return g.runOperation(ctx, repo.Root, "-c", "submodule.recurse=false", "reset", "--"+strings.ToLower(op.Mode), target, "--")
}

func rejectSubmoduleIndex(index string) error {
	for _, entry := range nulFields(index) {
		if strings.HasPrefix(entry, "160000 ") {
			return errors.New("use Git to perform this operation in a repository containing submodules")
		}
	}
	return nil
}

func (g *Executor) rejectHiddenIndexFlags(ctx context.Context, root string) error {
	flags, err := g.read(ctx, root, "ls-files", "-v", "-z")
	if err != nil {
		return err
	}
	for _, row := range nulFields(flags) {
		if len(row) > 0 && (row[0] == 'S' || row[0] >= 'a' && row[0] <= 'z') {
			return errors.New("restore normal index flags before this operation; hidden tracked edits may exist")
		}
	}
	return nil
}
