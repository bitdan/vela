package gitcli

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"vela/internal/application"
	"vela/internal/domain"
)

const commitLogPageSize = 500

// ReadCommitLog walks only the frozen OIDs, so ref changes do not shift offsets.
// Output and page size are bounded independently; an oversized page fails without
// changing the snapshot or silently dropping commit/file metadata.
func (g *Executor) ReadCommitLog(ctx context.Context, root string, snapshot domain.CommitLogSnapshot, offset, limit int) (domain.CommitLogPage, error) {
	var page domain.CommitLogPage
	if offset < 0 || limit < 1 || limit > commitLogPageSize {
		return page, errors.New("invalid commit log page bounds")
	}
	for _, tip := range snapshot.Tips {
		if !validObjectID(tip) {
			return page, errors.New("commit log requires fixed commit OIDs")
		}
	}
	if snapshot.ExcludeTip != "" && !validObjectID(snapshot.ExcludeTip) {
		return page, errors.New("commit log requires a fixed exclusion OID")
	}
	if strings.ContainsRune(snapshot.Text.Text, 0) {
		return page, errors.New("commit log search contains a NUL character")
	}
	if err := application.ValidateCommitLogFilters(snapshot); err != nil {
		return page, err
	}
	if err := ctx.Err(); err != nil {
		return page, err
	}
	if len(snapshot.Tips) == 0 {
		return page, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	common, err := g.read(ctx, root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return page, err
	}
	common = strings.TrimSuffix(common, "\n")
	if err := checkLogBoundary(common, snapshot.Boundary); err != nil {
		return page, err
	}
	input := logRevisionInput(snapshot)
	args := []string{"log", "--stdin", "--topo-order", "--no-decorate", "--no-color", "-n", strconv.Itoa(limit + 1), "--skip=" + strconv.Itoa(offset), "--encoding=UTF-8",
		"--format=tformat:%x00%H%x00%P%x00%an%x00%ae%x00%at%x00%ct%x00%s%x00%b", "--name-status", "-z", "--root", "--diff-merges=first-parent", "--no-ext-diff", "--no-textconv", "-M", "--no-notes", "--no-show-signature"}
	if len(snapshot.Paths) != 0 {
		args = append([]string{"--literal-pathspecs"}, args...)
		args = append(args, "--full-history", "--simplify-merges")
	}
	if snapshot.FirstParent {
		args = append(args, "--first-parent")
	}
	if !snapshot.After.IsZero() {
		// Git's --after excludes a commit at the exact second. Log endpoints
		// are minute-based and include their start.
		args = append(args, "--after="+snapshot.After.Add(-time.Second).Format(time.RFC3339))
	}
	if !snapshot.Before.IsZero() {
		// Git includes a commit at the exact --before second; Before is the
		// exclusive end used by the Log range editor.
		args = append(args, "--before="+snapshot.Before.Add(-time.Second).Format(time.RFC3339))
	}
	for _, author := range snapshot.Authors {
		identity := author.Name + " <" + author.Email + ">"
		args = append(args, "--author=^"+regexp.QuoteMeta(identity)+"$")
	}
	if len(snapshot.Authors) != 0 {
		args = append(args, "--extended-regexp", "--no-use-mailmap")
	}
	selectedHash := ""
	if filter := snapshot.Text; filter.Text != "" {
		hash, err := g.findLogHash(ctx, root, snapshot)
		if err != nil {
			return page, err
		}
		switch {
		case hash != "":
			selectedHash = hash
			input = hash + "\n"
			args = append(args, "--no-walk=unsorted")
		case filter.HashOnly:
			return page, checkLogBoundary(common, snapshot.Boundary)
		default:
			text := filter.Text
			if !filter.Regex && len(snapshot.Authors) != 0 {
				text = regexp.QuoteMeta(text)
			}
			args = append(args, "--grep="+text)
			if (filter.Regex || len(snapshot.Authors) != 0) && len(snapshot.Authors) == 0 {
				args = append(args, "--extended-regexp")
			} else if len(snapshot.Authors) == 0 {
				args = append(args, "--fixed-strings")
			}
			if !filter.MatchCase {
				args = append(args, "--regexp-ignore-case")
			}
		}
	}
	out, err := g.runInputWithEnvLimit(ctx, root, input, []string{"GIT_NO_REPLACE_OBJECTS=1"}, 16<<20, append(append(args, "--"), snapshot.Paths...)...)
	if err != nil {
		return page, err
	}
	if err := checkLogBoundary(common, snapshot.Boundary); err != nil {
		return page, err
	}
	commits, err := parseHistory(out.stdout, snapshot.Refs)
	if err != nil {
		return page, err
	}
	if selectedHash != "" && len(snapshot.Paths) != 0 {
		// --no-walk shows the selected commit without applying path limiting.
		// The returned name-status records are Git's own fixed-commit diff, so
		// apply the literal path scopes before constructing the one-item page.
		commits = slices.DeleteFunc(commits, func(commit domain.Commit) bool {
			return !slices.ContainsFunc(commit.Files, func(file domain.File) bool {
				return logPathMatches(snapshot.Paths, file.Path) || file.OldPath != "" && logPathMatches(snapshot.Paths, file.OldPath)
			})
		})
	}
	page.HasMore = len(commits) > limit
	if page.HasMore {
		commits = commits[:limit]
		// Drop any edge to the lookahead record, which is not loaded yet.
		domain.ReconnectCommitLog(commits)
	}
	page.Commits = commits
	return page, nil
}

func logPathMatches(scopes []string, name string) bool {
	return slices.ContainsFunc(scopes, func(scope string) bool {
		return name == scope || strings.HasPrefix(name, scope+"/")
	})
}

func logRevisionInput(snapshot domain.CommitLogSnapshot) string {
	input := strings.Join(snapshot.Tips, "\n") + "\n"
	if snapshot.ExcludeTip != "" {
		input += "^" + snapshot.ExcludeTip + "\n"
	}
	return input
}

// An unambiguous hexadecimal prefix may select a commit. Never pass the
// user's text to a revision parser and never follow a live ref outside the walk.
func (g *Executor) findLogHash(ctx context.Context, root string, snapshot domain.CommitLogSnapshot) (string, error) {
	filter := snapshot.Text
	prefix := strings.ToLower(filter.Text)
	if filter.Regex && !filter.HashOnly || len(prefix) < 4 || len(prefix) > 64 || strings.Trim(prefix, "0123456789abcdef") != "" {
		return "", nil
	}
	env := []string{"GIT_NO_REPLACE_OBJECTS=1"}
	out, err := g.runInputWithEnvLimit(ctx, root, "", env, 1<<20, "rev-parse", "--disambiguate="+prefix)
	if err != nil {
		return "", err
	}
	candidates := strings.Fields(out.stdout)
	if len(candidates) != 1 || !validObjectID(candidates[0]) {
		return "", nil
	}
	hash := candidates[0]
	kind, err := g.runInputWithEnvLimit(ctx, root, "", env, 1024, "cat-file", "-t", hash)
	if err != nil || strings.TrimSpace(kind.stdout) != "commit" {
		return "", err
	}
	ancestor := func(tip string) (bool, error) {
		out, err := g.runInputWithEnvLimit(ctx, root, "", env, 1024, "merge-base", "--is-ancestor", hash, tip)
		if err != nil && ctx.Err() == nil && out.exitCode == 1 {
			return false, nil
		}
		return err == nil, err
	}
	if snapshot.ExcludeTip != "" {
		if excluded, err := ancestor(snapshot.ExcludeTip); err != nil || excluded {
			return "", err
		}
	}
	if snapshot.FirstParent {
		out, err := g.runInputWithEnvLimit(ctx, root, logRevisionInput(snapshot), env, 16<<20, "rev-list", "--first-parent", "--stdin")
		if err != nil || !slices.Contains(strings.Fields(out.stdout), hash) {
			return "", err
		}
		return hash, nil
	}
	for _, tip := range snapshot.Tips {
		if reachable, err := ancestor(tip); reachable || err != nil {
			if err != nil {
				return "", err
			}
			return hash, nil
		}
	}
	return "", nil
}

func checkLogBoundary(common, expected string) error {
	current, err := commitLogBoundary(common)
	if err != nil {
		return err
	}
	if current != expected {
		return errors.New("repository ancestry changed; refresh the Log before loading more commits")
	}
	return nil
}

// Shallow boundaries and legacy grafts can change ancestry without moving tips.
// Check their bytes before and after the query rather than accepting shifted pages.
func commitLogBoundary(common string) (string, error) {
	h := sha256.New()
	for _, name := range []string{"shallow", "info/grafts"} {
		data, err := os.ReadFile(filepath.Join(common, name))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("read commit log ancestry boundary: %w", err)
		}
		fmt.Fprintf(h, "%s:%d:", name, len(data))
		h.Write(data)
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
