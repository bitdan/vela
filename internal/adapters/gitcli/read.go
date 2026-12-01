package gitcli

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"vela/internal/domain"
)

func (g *Executor) ReadRepository(ctx context.Context, directory string) (domain.Repository, error) {
	return g.readRepository(ctx, directory, nil, nil)
}

func (g *Executor) RefreshRepository(ctx context.Context, previous domain.Repository) (domain.Repository, error) {
	return g.readRepository(ctx, previous.Root, &previous, previous.ProjectDestinations)
}

// ReadProjectFileResult refreshes the repository after a Project action. If the
// write succeeded, destination is the exact path to recover from disk when
// Git's listing does not show it.
func (g *Executor) ReadProjectFileResult(ctx context.Context, previous domain.Repository, destination string) (domain.Repository, string, error) {
	destinations := previous.ProjectDestinations
	if destination != "" {
		destination = projectDestinationSpelling(previous.Root, destination)
		destinations = append([]string{destination}, destinations...)
	}
	repo, err := g.readRepository(ctx, previous.Root, nil, destinations)
	return repo, destination, err
}

func (g *Executor) readRepository(ctx context.Context, directory string, previous *domain.Repository, projectDestinations []string) (domain.Repository, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var repo domain.Repository
	root, gitDir, commonDir, err := g.readRepositoryPaths(ctx, directory)
	if err != nil {
		return repo, err
	}
	repo.Root, repo.GitDir, repo.CommonDir = root, gitDir, commonDir
	repo.Name = filepath.Base(repo.Root)
	if err := g.readHead(ctx, &repo); err != nil {
		return repo, err
	}
	files, err := g.readRepositoryFiles(ctx, repo.Root)
	if err != nil {
		return repo, err
	}
	repo.IndexVersion = indexVersion(files.index)
	repo.Bisect, err = g.readBisect(ctx, repo.Root, gitDir)
	if err != nil {
		return repo, err
	}
	repo.Worktrees, repo.WorktreesVersion, err = g.readWorktrees(ctx, repo.Root)
	if err != nil {
		return repo, err
	}
	repo.MergeHeads, err = mergeHeadsAt(gitDir)
	if err != nil {
		return repo, err
	}
	repo.Rebase, err = rebaseAt(gitDir)
	if err != nil {
		return repo, err
	}
	repo.Sequencer, err = sequencerAt(gitDir)
	if err != nil {
		return repo, err
	}
	repo.Conflicts = conflictsFromIndex(files.index)
	repo.Stashes, repo.StashVersion, err = g.readStashes(ctx, repo.Root)
	if err != nil {
		return repo, err
	}
	repo.Shelf, err = g.readShelves(ctx, repo)
	if err != nil {
		return repo, err
	}
	repo.WorktreeVersion, err = g.worktreeVersionWithFiles(ctx, repo.Root, files)
	if err == errWorktreeChangedDuringHash {
		// Only a repository read can publish this version. A fresh write
		// check produces a hex digest or rejects another concurrent edit.
		repo.WorktreeVersion = "racy:" + rand.Text()
	} else if err != nil {
		return repo, err
	}
	repo.Staged, repo.Working, err = g.readStatus(ctx, repo.Root)
	if err != nil {
		return repo, err
	}
	directories, err := g.read(ctx, repo.Root, "ls-files", "-z", "--others", "--directory", "--exclude-standard")
	if err != nil {
		return repo, err
	}
	for _, directory := range nulFields(directories) {
		if strings.HasSuffix(directory, "/") {
			repo.ProjectDirectories = append(repo.ProjectDirectories, strings.TrimSuffix(directory, "/"))
		}
	}
	if len(repo.Conflicts) > 0 {
		workingPaths := filesByPath(repo.Working)
		for _, conflict := range repo.Conflicts {
			if _, found := workingPaths[conflict.Path]; !found {
				repo.Working = append(repo.Working, domain.File{Path: conflict.Path, Status: "U"})
			}
		}
	}
	repo.Project = files.project(repo.Staged, repo.Working)
	if len(projectDestinations) > 0 && repo.Root == directory {
		if err := readProjectDestinations(ctx, &repo, projectDestinations); err != nil {
			return repo, err
		}
	}
	includeUpstreams, err := g.readRefConfig(ctx, &repo)
	if err != nil {
		return repo, err
	}
	listing, err := g.readRefListing(ctx, repo.Root, includeUpstreams)
	if err != nil {
		return repo, err
	}
	parseRefListing(&repo, listing)
	if repo.Head != "" {
		repo.LogSnapshot.Tips = append(repo.LogSnapshot.Tips, repo.Head)
		header, err := g.read(ctx, repo.Root, "show", "-s", "--format=format:%P%x00%B", "--encoding=UTF-8",
			"--no-notes", "--no-show-signature", repo.Head, "--")
		if err != nil {
			return repo, err
		}
		parents, message, _ := strings.Cut(header, "\x00")
		repo.HeadMessage, repo.HeadIsRoot = message, parents == ""
		if repo.CurrentBranch == "Detached HEAD" {
			repo.LogSnapshot.Refs[repo.Head] = append(repo.LogSnapshot.Refs[repo.Head], repo.CurrentBranch)
		}
	}
	slices.Sort(repo.LogSnapshot.Tips)
	repo.LogSnapshot.Tips = slices.Compact(repo.LogSnapshot.Tips)
	repo.LogSnapshot.Boundary, err = commitLogBoundary(repo.CommonDir)
	if err != nil {
		return repo, err
	}
	if previous != nil && previous.Root == repo.Root && previous.Head == repo.Head && previous.CurrentBranch == repo.CurrentBranch && reflect.DeepEqual(previous.LogSnapshot, repo.LogSnapshot) {
		repo.History, repo.LogHasMore = previous.History, previous.LogHasMore
		return repo, nil
	}
	page, err := g.ReadCommitLog(ctx, repo.Root, repo.LogSnapshot, 0, commitLogPageSize)
	repo.History, repo.LogHasMore = page.Commits, page.HasMore
	return repo, err
}

func (g *Executor) readRepositoryPaths(ctx context.Context, directory string) (root, gitDir, commonDir string, err error) {
	paths, err := g.read(ctx, directory, "rev-parse", "--show-toplevel", "--absolute-git-dir", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", "", "", err
	}
	fields := strings.Split(strings.TrimSuffix(paths, "\n"), "\n")
	if len(fields) == 3 && fields[0] != "" && fields[1] != "" && fields[2] != "" {
		return filepath.Clean(fields[0]), fields[1], filepath.Clean(fields[2]), nil
	}
	root, err = g.read(ctx, directory, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", "", err
	}
	root = filepath.Clean(strings.TrimSuffix(root, "\n"))
	gitDir, err = g.gitDirectory(ctx, root)
	if err != nil {
		return "", "", "", err
	}
	commonDir, err = g.read(ctx, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", "", "", err
	}
	return root, gitDir, filepath.Clean(strings.TrimSuffix(commonDir, "\n")), nil
}

func (g *Executor) readStatus(ctx context.Context, root string) (staged, working []domain.File, err error) {
	value, err := g.read(ctx, root, "-c", "core.fsmonitor=false", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignore-submodules=all", "--renames")
	if err != nil {
		return nil, nil, err
	}
	return parseStatus(value)
}

func (g *Executor) read(ctx context.Context, directory string, args ...string) (string, error) {
	out, err := g.run(ctx, directory, args...)
	if err != nil && ctx.Err() == nil && out.exitCode >= 0 {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(out.stderr))
	}
	return out.stdout, err
}

func nulFields(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(value, "\x00"), "\x00")
}

func parseStatus(value string) (staged, working []domain.File, err error) {
	rows := nulFields(value)
	for i := 0; i < len(rows); i++ {
		row := rows[i]
		if len(row) < 4 || row[2] != ' ' {
			return nil, nil, errors.New("invalid Git status record")
		}
		file := domain.File{Path: row[3:]}
		x, y := row[0], row[1]
		if strings.ContainsAny(row[:2], "RC") {
			i++
			if i == len(rows) {
				return nil, nil, errors.New("missing original path in Git status")
			}
			file.OldPath = rows[i]
		}
		if row[:2] == "??" {
			file.Status = "?"
			working = append(working, file)
			continue
		}
		if x == 'U' || y == 'U' || row[:2] == "AA" || row[:2] == "DD" {
			file.Status = "U"
			working = append(working, file)
			continue
		}
		if x != ' ' {
			stagedFile := file
			stagedFile.Status = string(x)
			staged = append(staged, stagedFile)
		}
		if y != ' ' {
			if y != 'R' && y != 'C' {
				file.OldPath = ""
			}
			file.Status = string(y)
			working = append(working, file)
		}
	}
	return staged, working, nil
}
