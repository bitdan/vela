package gitcli

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"vela/internal/application"
	"vela/internal/domain"
)

const (
	maxLogFilterCommits = 100000
	maxLogFilterUsers   = 1000
	maxLogFilterPaths   = 10000
)

// ReadCommitLogFilters queries candidates from all commits in the same frozen
// snapshot used by ReadCommitLog. It never derives candidates from a page.
func (g *Executor) ReadCommitLogFilters(ctx context.Context, root string, snapshot domain.CommitLogSnapshot) (domain.CommitLogFilterData, error) {
	var data domain.CommitLogFilterData
	if err := application.ValidateCommitLogFilters(snapshot); err != nil {
		return data, err
	}
	for _, tip := range snapshot.Tips {
		if !validObjectID(tip) {
			return data, errors.New("commit log requires fixed commit OIDs")
		}
	}
	if snapshot.ExcludeTip != "" && !validObjectID(snapshot.ExcludeTip) {
		return data, errors.New("commit log requires a fixed exclusion OID")
	}
	if err := ctx.Err(); err != nil {
		return data, err
	}
	if len(snapshot.Tips) == 0 {
		return data, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	currentUser, err := g.readCurrentLogUser(ctx, root)
	if err != nil {
		return data, err
	}
	data.CurrentUser = currentUser
	common, err := g.read(ctx, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return data, err
	}
	common = strings.TrimSuffix(common, "\n")
	if err := checkLogBoundary(common, snapshot.Boundary); err != nil {
		return data, err
	}
	args := []string{"log", "--stdin", "--topo-order", "--no-decorate", "--no-color", "--encoding=UTF-8",
		"--format=tformat:%x00%H%x00%P%x00%an%x00%ae%x00%at%x00%ct%x00%s%x00%b", "--name-status", "-z", "--root", "--diff-merges=first-parent", "--no-ext-diff", "--no-textconv", "-M", "--no-notes", "--no-show-signature", "--no-use-mailmap"}
	out, err := g.runInputWithEnvLimit(ctx, root, logRevisionInput(snapshot), []string{"GIT_NO_REPLACE_OBJECTS=1"}, 16<<20, append(args, "--")...)
	if err != nil {
		return data, err
	}
	if err := checkLogBoundary(common, snapshot.Boundary); err != nil {
		return data, err
	}
	commits, err := parseHistory(out.stdout, nil)
	if err != nil {
		return data, err
	}
	if len(commits) > maxLogFilterCommits {
		return data, errors.New("filter candidates exceed the 100,000-commit limit; refresh with a narrower repository snapshot")
	}
	users := make(map[domain.CommitLogUser]bool)
	paths := make(map[string]bool)
	for _, commit := range commits {
		if commit.Author != "" {
			users[domain.CommitLogUser{Name: commit.Author, Email: commit.AuthorEmail}] = true
		}
		for _, file := range commit.Files {
			paths[file.Path] = true
			if file.OldPath != "" {
				paths[file.OldPath] = true
			}
		}
	}
	if len(users) > maxLogFilterUsers || len(paths) > maxLogFilterPaths {
		return data, errors.New("filter candidates exceed the 1,000-user or 10,000-path limit")
	}
	for user := range users {
		data.Users = append(data.Users, user)
	}
	slices.SortFunc(data.Users, func(left, right domain.CommitLogUser) int {
		if byName := strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)); byName != 0 {
			return byName
		}
		return strings.Compare(left.Email, right.Email)
	})
	for name := range paths {
		data.Paths = append(data.Paths, name)
	}
	slices.Sort(data.Paths)
	return data, nil
}

func (g *Executor) readCurrentLogUser(ctx context.Context, root string) (domain.CommitLogUser, error) {
	var user domain.CommitLogUser
	for _, setting := range []struct {
		name   string
		target *string
	}{{"user.name", &user.Name}, {"user.email", &user.Email}} {
		out, err := g.run(ctx, root, "config", "--get", setting.name)
		if err != nil && (out.exitCode != 1 || ctx.Err() != nil) {
			return user, err
		}
		if err == nil {
			*setting.target = strings.TrimSuffix(strings.TrimSuffix(out.stdout, "\n"), "\r")
		}
	}
	if user.Name == "" {
		return domain.CommitLogUser{}, nil
	}
	return user, nil
}
