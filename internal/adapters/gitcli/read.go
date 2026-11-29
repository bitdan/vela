package gitcli

import (
	"context"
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
	return g.readRepository(ctx, directory, nil)
}

func (g *Executor) RefreshRepository(ctx context.Context, previous domain.Repository) (domain.Repository, error) {
	return g.readRepository(ctx, previous.Root, &previous)
}

func (g *Executor) readRepository(ctx context.Context, directory string, previous *domain.Repository) (domain.Repository, error) {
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
	repo.WorktreeVersion, err = g.worktreeVersionWithPaths(ctx, repo.Root, files.paths)
	if err != nil {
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
	refOutput, err := g.read(ctx, repo.Root, "for-each-ref", "--sort=refname", "--format=%(refname)%00%(objectname)%00%(*objectname)%00%(symref)%00%(upstream:remotename)%00%(upstream:remoteref)%00%(objecttype)%00%(*objecttype)", "refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		return repo, err
	}
	refs := make(map[string][]string)
	repo.RemoteBranches = make(map[string]bool)
	repo.Refs = make(map[string]string)
	repo.Upstreams = make(map[string]domain.Upstream)
	for _, row := range strings.Split(strings.TrimSuffix(refOutput, "\n"), "\n") {
		fields := strings.Split(row, "\x00")
		if len(fields) == 8 && fields[3] != "" && strings.HasPrefix(fields[0], "refs/remotes/") {
			if repo.RemoteSymrefs == nil {
				repo.RemoteSymrefs = make(map[string]string)
			}
			repo.RemoteSymrefs[fields[0]] = fields[3]
		}
		if len(fields) != 8 || fields[3] != "" {
			continue
		}
		name, hash := fields[0], fields[1]
		repo.Refs[name] = hash
		switch {
		case strings.HasPrefix(name, "refs/heads/"):
			name = strings.TrimPrefix(name, "refs/heads/")
			if fields[4] != "" && strings.HasPrefix(fields[5], "refs/heads/") {
				repo.Upstreams[name] = domain.Upstream{Remote: fields[4], Branch: strings.TrimPrefix(fields[5], "refs/heads/")}
			}
		case strings.HasPrefix(name, "refs/remotes/"):
			name = strings.TrimPrefix(name, "refs/remotes/")
			if repo.Refs["refs/heads/"+name] != "" {
				name = fields[0]
			}
			repo.RemoteBranches[name] = true
		}
		if fields[2] != "" {
			hash = fields[2]
		}
		repo.Branches = append(repo.Branches, name)
		refs[hash] = append(refs[hash], name)
		if fields[6] == "commit" || fields[7] == "commit" {
			repo.LogSnapshot.Tips = append(repo.LogSnapshot.Tips, hash)
		}
	}
	remoteConfig, repoVersion, err := g.readRemoteConfig(ctx, repo.Root)
	if err != nil {
		return repo, err
	}
	repo.RemoteVersion = repoVersion
	repo.RemoteManagementVersion, err = g.remoteManagementVersion(ctx, repo.Root)
	if err != nil {
		return repo, err
	}
	repo.Remotes = parseRemoteURLs(remoteConfig)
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
			refs[repo.Head] = append(refs[repo.Head], repo.CurrentBranch)
		}
	}
	slices.Sort(repo.LogSnapshot.Tips)
	repo.LogSnapshot.Tips = slices.Compact(repo.LogSnapshot.Tips)
	repo.LogSnapshot.Refs = refs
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
