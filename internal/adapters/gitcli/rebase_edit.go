package gitcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"vela/internal/domain"
)

func readRebaseEdit(dir string, state *domain.RebaseState) error {
	if state.Stopped == "" {
		return nil
	}
	amend, err := os.ReadFile(filepath.Join(dir, "amend"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	done, err := os.ReadFile(filepath.Join(dir, "done"))
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimSpace(string(done)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || (fields[0] != "edit" && fields[0] != "e") || !strings.HasPrefix(state.Stopped, fields[1]) {
			return nil
		}
		head := strings.TrimSpace(string(amend))
		if !validObjectID(head) || len(head) != len(state.Stopped) {
			return errors.New("invalid Rebase Edit metadata")
		}
		state.EditHead = head
		state.EditSubject = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(line, fields[0])), fields[1]))
		return nil
	}
	return nil
}

func (g *Executor) rebaseState(ctx context.Context, root string) (domain.RebaseState, error) {
	dir, err := g.gitDirectory(ctx, root)
	if err != nil {
		return domain.RebaseState{}, err
	}
	return rebaseAt(dir)
}

func (g *Executor) guardRebaseEditOperation(ctx context.Context, repo domain.Repository, op domain.RepositoryOperation) error {
	if repo.CurrentBranch != "Detached HEAD" && op.Kind != domain.PushBranch {
		return nil
	}
	switch op.Kind {
	case domain.CreateBranch, domain.CheckoutBranch, domain.CheckoutRevision, domain.CheckoutUpdate, domain.CheckoutRebase,
		domain.PullBranch, domain.UpdateTrackedBranch, domain.StartMerge, domain.StartRebase, domain.InteractiveRebase,
		domain.StartCherryPick, domain.StartRevert, domain.CherryPickSelected, domain.RevertSelected,
		domain.ResetRevision, domain.StartBisect, domain.SquashCommits, domain.RewordCommit, domain.FixupCommits,
		domain.DropCommit, domain.UndoCommit, domain.PushBranch:
	default:
		return nil
	}
	state, err := g.rebaseState(ctx, repo.Root)
	if err != nil || !state.Editing() {
		return err
	}
	if op.Kind == domain.PushBranch {
		if op.Branch == state.Branch || op.Branch == "" || op.Branch == repo.CurrentBranch {
			return errors.New(domain.RebaseEditPushReason)
		}
		return nil
	}
	return errors.New(domain.RebaseEditOperationReason)
}

func (g *Executor) splitRebaseCommit(ctx context.Context, repo domain.Repository) error {
	if !repo.Rebase.Editing() {
		return errors.New("Rebase is not stopped for editing")
	}
	if repo.Head != repo.Rebase.EditHead {
		return errors.New(domain.RebaseEditChangedReason)
	}
	ctx = canonicalHistory(ctx)
	parents, err := g.read(ctx, repo.Root, "show", "-s", "--no-show-signature", "--format=%P", repo.Head, "--")
	if err != nil {
		return err
	}
	ids := strings.Fields(parents)
	if len(ids) > 1 || (len(ids) == 1 && !validObjectID(ids[0])) {
		return errors.New("Split Commit requires a commit with at most one parent")
	}
	if err := g.rejectHiddenIndexFlags(ctx, repo.Root); err != nil {
		return err
	}
	if _, _, err := g.verifyCheckout(ctx, repo); err != nil {
		return err
	}
	if err := g.verifyRebase(ctx, repo); err != nil {
		return err
	}
	if err := g.requireCleanTrackedFor(ctx, repo.Root, domain.RebaseEditSplitDirtyReason); err != nil {
		return err
	}
	if len(ids) == 0 {
		// The first replacement is an Amend, so it remains a root commit.
		return g.runOperation(ctx, repo.Root, "read-tree", "--empty")
	}
	return g.runOperation(ctx, repo.Root, "-c", "submodule.recurse=false", "reset", "--mixed", ids[0], "--")
}

func (g *Executor) abortRebaseEdit(ctx context.Context, repo domain.Repository) error {
	ctx = canonicalHistory(ctx)
	entries, paths, err := g.editAbortIndexEntries(ctx, repo)
	if err != nil {
		return err
	}
	_, original, err := g.verifyCheckout(ctx, repo)
	if err != nil {
		return err
	}
	if err := g.verifyRebase(ctx, repo); err != nil {
		return err
	}
	if len(entries) == 0 {
		return g.runRebase(ctx, repo.Root, "--abort")
	}
	added := make(map[string]bool, len(paths))
	for _, path := range paths {
		added[rebasePathKey(path)] = true
	}
	for _, entry := range nulFields(original) {
		_, path, _ := strings.Cut(entry, "\t")
		if added[rebasePathKey(path)] {
			return ErrStaleIndex
		}
	}
	// Git protects untracked files during Abort even when their contents
	// match the stopped commit. Restore just those proven Index entries.
	input := strings.Join(entries, "\x00") + "\x00"
	_, err = g.runInput(ctx, repo.Root, input, "update-index", "-z", "--index-info")
	if err == nil {
		err = g.runRebase(ctx, repo.Root, "--abort")
	}
	if err == nil {
		return nil
	}
	// Cancel may arrive after the Index update. Undo it only while the
	// same native stop, HEAD and exact staged entries still exist.
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if cleanupErr := g.restoreEditAbortIndex(cleanup, repo, original, entries, paths); cleanupErr != nil {
		return errors.Join(err, fmt.Errorf("could not restore the Index after Abort: %w", cleanupErr))
	}
	return err
}

func (g *Executor) restoreEditAbortIndex(ctx context.Context, repo domain.Repository, original string, entries, paths []string) error {
	state, err := g.rebaseState(ctx, repo.Root)
	if err != nil || state != repo.Rebase {
		return err
	}
	current := domain.Repository{Root: repo.Root}
	index, err := g.readCheckout(ctx, &current)
	if err != nil || current.Head != repo.Head || current.CurrentBranch != repo.CurrentBranch || index == original {
		return err
	}
	expected := append(nulFields(original), entries...)
	slices.Sort(expected)
	actual := nulFields(index)
	slices.Sort(actual)
	if !slices.Equal(expected, actual) {
		return ErrStaleIndex
	}
	input := strings.Join(paths, "\x00") + "\x00"
	_, err = g.runInput(ctx, repo.Root, input, "update-index", "--force-remove", "-z", "--stdin")
	return err
}

func (g *Executor) editAbortIndexEntries(ctx context.Context, repo domain.Repository) ([]string, []string, error) {
	guard, err := g.checkoutPathGuard(ctx, repo.Root)
	if err != nil || guard == nil {
		return nil, nil, err
	}
	targets, err := g.read(ctx, repo.Root, "ls-tree", "-rz", "--name-only", repo.Rebase.Original)
	if err != nil {
		return nil, nil, err
	}
	var entries, paths []string
	for _, path := range nulFields(targets) {
		if blocked := guard(path); blocked != nil {
			entry := g.editAbortIndexEntry(ctx, repo, path)
			if entry == "" {
				return nil, nil, blocked
			}
			entries = append(entries, entry)
			paths = append(paths, path)
		}
	}
	return entries, paths, nil
}

func (g *Executor) editAbortIndexEntry(ctx context.Context, repo domain.Repository, path string) string {
	if !validGitPath(path) {
		return ""
	}
	for parent := filepath.Dir(filepath.FromSlash(path)); parent != "."; parent = filepath.Dir(parent) {
		info, err := os.Lstat(filepath.Join(repo.Root, parent))
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return ""
		}
	}
	filePath := filepath.Join(repo.Root, filepath.FromSlash(path))
	info, err := os.Lstat(filePath)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	entry, err := g.read(ctx, repo.Root, "--literal-pathspecs", "ls-tree", "-z", repo.Rebase.EditHead, "--", path)
	fields, name, _ := strings.Cut(strings.TrimSuffix(entry, "\x00"), "\t")
	parts := strings.Fields(fields)
	if err != nil || name != path || len(parts) != 3 || parts[1] != "blob" || !validObjectID(parts[2]) ||
		(parts[0] != "100644" && parts[0] != "100755") {
		return ""
	}
	if runtime.GOOS != "windows" && (info.Mode()&0100 != 0) != (parts[0] == "100755") {
		return ""
	}
	actual, err := g.read(ctx, repo.Root, "hash-object", "--no-filters", "--", path)
	if err != nil {
		return ""
	}
	if strings.TrimSpace(actual) != parts[2] {
		// Also accept the exact checkout representation (for example CRLF).
		if info.Size() > maxPreviewBytes {
			return ""
		}
		expected, err := g.runInputWithEnvLimit(ctx, repo.Root, "", nil, maxPreviewBytes+1, "cat-file", "--filters", "--path="+path, parts[2])
		if err != nil || int64(len(expected.stdout)) != info.Size() {
			return ""
		}
		file, err := os.Open(filePath)
		if err != nil {
			return ""
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, info.Size()+1))
		if err != nil || string(data) != expected.stdout {
			return ""
		}
	}
	return parts[0] + " " + parts[2] + " 0\t" + path
}
