package gitcli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"vela/internal/domain"
)

func TestCommitLogPagesFreezeAllTipsAndReconnectMerge(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	f.git("checkout", "-b", "side")
	f.write("side.txt", "side\n")
	f.git("add", ".")
	f.git("commit", "-m", "side")
	f.git("checkout", "main")
	f.write("main.txt", "main\n")
	f.git("add", ".")
	f.git("commit", "-m", "main")
	f.git("merge", "--no-ff", "--no-edit", "side")
	f.git("tag", "-a", "annotated", "-m", "tag")
	f.git("-c", "advice.nestedTag=false", "tag", "-a", "nested", "annotated", "-m", "nested tag")
	r := f.read()
	head, index := r.Head, f.git("write-tree")
	first, err := f.g.ReadCommitLog(context.Background(), r.Root, r.LogSnapshot, 0, 2)
	if err != nil || len(first.Commits) != 2 || !first.HasMore {
		t.Fatalf("first page: %+v %v", first, err)
	}
	f.git("commit", "--allow-empty", "-m", "outside frozen query")
	f.git("tag", "-d", "annotated")
	f.git("branch", "-f", "side", "HEAD")
	second, err := f.g.ReadCommitLog(context.Background(), r.Root, r.LogSnapshot, 2, 2)
	if err != nil || len(second.Commits) != 2 || second.HasMore {
		t.Fatalf("second page: %+v %v", second, err)
	}
	all := append(first.Commits, second.Commits...)
	domain.ReconnectCommitLog(all)
	if all[0].Hash != head || len(all[0].Parents) != 2 || !strings.Contains(strings.Join(all[0].Refs, " "), "refs/tags/annotated") || !strings.Contains(strings.Join(all[0].Refs, " "), "refs/tags/nested") {
		t.Fatalf("snapshot or merge lost: %+v", all)
	}
	seen := map[string]bool{}
	for _, c := range all {
		if seen[c.Hash] || c.Subject == "outside frozen query" {
			t.Fatal("unstable history page")
		}
		seen[c.Hash] = true
	}
	if index != f.git("write-tree") {
		t.Fatal("read changed Index")
	}
}

func TestCommitLogRejectsChangedAncestryAndIgnoresReplaceRefs(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	base := f.git("rev-parse", "HEAD")
	f.git("commit", "--allow-empty", "-m", "new tip")
	r := f.read()
	// Replacement refs must never silently change an existing history snapshot.
	f.git("replace", r.Head, base)
	page, err := f.g.ReadCommitLog(context.Background(), r.Root, r.LogSnapshot, 0, 500)
	if err != nil || len(page.Commits) != 2 || page.Commits[0].Subject != "new tip" {
		t.Fatalf("replacement changed frozen history: %+v %v", page, err)
	}
	f.git("replace", "-d", r.Head)
	// Deepening a shallow clone changes the reachable set even at fixed tips.
	if err := os.WriteFile(filepath.Join(r.CommonDir, "shallow"), []byte(r.Head+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.g.ReadCommitLog(context.Background(), r.Root, r.LogSnapshot, 0, 500); err == nil {
		t.Fatal("ancestry boundary change accepted")
	}
	if err := os.Remove(filepath.Join(r.CommonDir, "shallow")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.CommonDir, "info", "grafts"), []byte(r.Head+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.g.ReadCommitLog(context.Background(), r.Root, r.LogSnapshot, 0, 500); err == nil {
		t.Fatal("graft boundary change accepted")
	}
}

func TestCommitLogRejectsOversizedMetadataPage(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	r := f.read()
	cmd := exec.Command("git", "commit", "--allow-empty", "-F", "-")
	cmd.Dir, cmd.Env = f.root, repositoryEnvironment()
	cmd.Stdin = strings.NewReader("large message\n\n" + strings.Repeat("x", 17<<20) + "\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("large fixture: %s %v", out, err)
	}
	r.LogSnapshot.Tips = []string{f.git("rev-parse", "HEAD")}
	if _, err := f.g.ReadCommitLog(context.Background(), r.Root, r.LogSnapshot, 0, 1); !errors.Is(err, errOutputLimit) {
		t.Fatalf("expected output limit, got %v", err)
	}
}

func TestCommitLogPagesBeyondTenThousand(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	const total = 10023
	var input strings.Builder
	for i := 1; i <= total; i++ {
		fmt.Fprintf(&input, "commit refs/heads/long\nmark :%d\ncommitter Test <test@example.test> %d +0000\ndata %d\ncommit-%d\n", i, 1700000000+i, len(fmt.Sprintf("commit-%d", i)), i)
		if i == 1 {
			fmt.Fprintf(&input, "from %s\n", f.git("rev-parse", "HEAD"))
		}
		input.WriteString("\n")
	}
	cmd := exec.Command("git", "fast-import", "--quiet")
	cmd.Dir, cmd.Stdin = f.root, strings.NewReader(input.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %s %v", out, err)
	}
	r := f.read()
	if len(r.History) != 500 || !r.LogHasMore {
		t.Fatalf("initial read is not bounded: %d %t", len(r.History), r.LogHasMore)
	}
	seen := make(map[string]bool)
	for offset := 0; ; offset += 500 {
		page, err := f.g.ReadCommitLog(context.Background(), r.Root, r.LogSnapshot, offset, 500)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range page.Commits {
			if seen[c.Hash] {
				t.Fatal("duplicate commit across pages")
			}
			seen[c.Hash] = true
		}
		if !page.HasMore {
			break
		}
	}
	if len(seen) != total+1 {
		t.Fatalf("history truncated: got %d want %d", len(seen), total+1)
	}
}

func TestCommitLogPageRejectsInvalidQueryAndCancellation(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	r := f.read()
	for _, q := range []struct{ offset, limit int }{{-1, 1}, {0, 0}, {0, 501}} {
		if _, err := f.g.ReadCommitLog(context.Background(), r.Root, r.LogSnapshot, q.offset, q.limit); err == nil {
			t.Fatalf("invalid bounds accepted: %+v", q)
		}
	}
	if _, err := f.g.ReadCommitLog(context.Background(), r.Root, domain.CommitLogSnapshot{Tips: []string{"--all"}}, 0, 1); err == nil {
		t.Fatal("non-OID tip accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.g.ReadCommitLog(ctx, r.Root, r.LogSnapshot, 0, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel lost: %v", err)
	}
}

func TestCommitLogSearchFullMessageBeforePaging(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	f.write("含 空格.txt", "first\n")
	f.git("add", "--", "含 空格.txt")
	f.git("commit", "-m", "older subject", "-m", "中文 Needle.[x]\n--all is message text")
	older := f.git("rev-parse", "HEAD")
	f.git("commit", "--allow-empty", "-m", "other subject", "-m", "needleZx")
	other := f.git("rev-parse", "HEAD")
	var input strings.Builder
	fmt.Fprintf(&input, "commit refs/heads/main\ncommitter Test <test@example.test> 1800000000 +0000\ndata 6\nrecent\nfrom %s\n\n", other)
	for i := 1; i < 500; i++ {
		fmt.Fprintf(&input, "commit refs/heads/main\ncommitter Test <test@example.test> %d +0000\ndata 6\nrecent\n\n", 1800000000+i)
	}
	cmd := exec.Command("git", "fast-import", "--quiet")
	cmd.Dir, cmd.Stdin = f.root, strings.NewReader(input.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %s %v", out, err)
	}
	f.write("含 空格.txt", "worktree edit\n")
	r := f.read()
	index, status := f.git("write-tree"), f.git("status", "--porcelain=v1")
	if len(r.History) != 500 || !r.LogHasMore || r.History[499].Hash == older {
		t.Fatal("fixture did not place the target beyond the first page")
	}
	for _, tc := range []struct {
		name       string
		filter     domain.CommitLogTextFilter
		offset     int
		want       string
		more, fail bool
	}{
		{name: "body literal", filter: domain.CommitLogTextFilter{Text: "needle.[x]"}, want: older},
		{name: "case", filter: domain.CommitLogTextFilter{Text: "needle.[x]", MatchCase: true}},
		{name: "regex lookahead", filter: domain.CommitLogTextFilter{Text: "[Nn]eedle.*x", Regex: true}, want: other, more: true},
		{name: "filtered offset", filter: domain.CommitLogTextFilter{Text: "[Nn]eedle.*x", Regex: true}, offset: 1, want: older},
		{name: "flag as text", filter: domain.CommitLogTextFilter{Text: "--all"}, want: older},
		{name: "hash", filter: domain.CommitLogTextFilter{Text: older[:12]}, want: older},
		{name: "invalid regex", filter: domain.CommitLogTextFilter{Text: "[", Regex: true}, fail: true},
		{name: "NUL", filter: domain.CommitLogTextFilter{Text: "a\x00b"}, fail: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshot := r.LogSnapshot
			snapshot.Text = tc.filter
			page, err := f.g.ReadCommitLog(context.Background(), r.Root, snapshot, tc.offset, 1)
			if tc.fail {
				if err == nil {
					t.Fatal("invalid search succeeded")
				}
				return
			}
			count := 0
			if tc.want != "" {
				count = 1
			}
			if err != nil || len(page.Commits) != count || page.HasMore != tc.more || tc.want != "" && page.Commits[0].Hash != tc.want {
				t.Fatalf("search: %+v %v (want %s)", page, err, tc.want)
			}
		})
	}
	if f.git("rev-parse", "HEAD") != r.Head || f.git("write-tree") != index || f.git("status", "--porcelain=v1") != status {
		t.Fatal("search changed HEAD, Index or worktree")
	}
	if data, err := os.ReadFile(filepath.Join(r.Root, "含 空格.txt")); err != nil || string(data) != "worktree edit\n" {
		t.Fatalf("search changed worktree bytes: %q %v", data, err)
	}
}

func TestCommitLogSearchKeepsFrozenBranchScope(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	f.git("checkout", "-b", "side")
	f.write("topic.txt", "topic\n")
	f.git("add", "--", "topic.txt")
	f.git("commit", "-m", "topic", "-m", "shared needle")
	side := f.git("rev-parse", "HEAD")
	f.git("checkout", "main")
	f.git("commit", "--allow-empty", "-m", "main", "-m", "shared needle")
	main := f.git("rev-parse", "HEAD")
	f.git("merge", "--no-ff", "--no-edit", "side")
	// Git can store this path even on Windows, where it cannot be checked out.
	importInput := fmt.Sprintf("commit refs/heads/unusual\ncommitter Test <test@example.test> 1800000000 +0000\ndata 11\nline marker\nfrom %s\nM 100644 inline \"with\\nnewline.txt\"\ndata 4\ntext\n\n", f.git("rev-parse", "HEAD"))
	cmd := exec.Command("git", "-c", "core.protectNTFS=false", "fast-import", "--quiet")
	cmd.Dir, cmd.Stdin = f.root, strings.NewReader(importInput)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %s %v", out, err)
	}
	r := f.read()
	f.git("commit", "--allow-empty", "-m", "outside snapshot", "-m", "shared needle")
	head, index, status := f.git("rev-parse", "HEAD"), f.git("write-tree"), f.git("status", "--porcelain=v1")
	snapshot := r.LogSnapshot
	snapshot.Tips = []string{r.Head}
	snapshot.FirstParent = true
	snapshot.Text.Text = "shared needle"
	page, err := f.g.ReadCommitLog(context.Background(), r.Root, snapshot, 0, 500)
	if err != nil || len(page.Commits) != 1 || page.Commits[0].Hash != main || page.HasMore {
		t.Fatalf("first-parent search escaped the frozen walk: %+v %v", page, err)
	}
	snapshot.Text = domain.CommitLogTextFilter{Text: side[:12], HashOnly: true}
	page, err = f.g.ReadCommitLog(context.Background(), r.Root, snapshot, 0, 500)
	if err != nil || len(page.Commits) != 0 {
		t.Fatalf("hash search escaped first parent: %+v %v", page, err)
	}
	snapshot.FirstParent = false
	snapshot.ExcludeTip = side
	page, err = f.g.ReadCommitLog(context.Background(), r.Root, snapshot, 0, 500)
	if err != nil || len(page.Commits) != 0 {
		t.Fatalf("hash search escaped range exclusion: %+v %v", page, err)
	}
	snapshot.ExcludeTip = ""
	snapshot.Text.Text = head
	page, err = f.g.ReadCommitLog(context.Background(), r.Root, snapshot, 0, 500)
	if err != nil || len(page.Commits) != 0 {
		t.Fatalf("hash search followed a moved ref: %+v %v", page, err)
	}
	snapshot = r.LogSnapshot
	snapshot.Text.Text = "line marker"
	page, err = f.g.ReadCommitLog(context.Background(), r.Root, snapshot, 0, 500)
	if err != nil || len(page.Commits) != 1 || len(page.Commits[0].Files) != 1 || page.Commits[0].Files[0].Path != "with\nnewline.txt" {
		t.Fatalf("search lost the NUL-delimited path: %+v %v", page, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.g.ReadCommitLog(ctx, r.Root, snapshot, 0, 500); !errors.Is(err, context.Canceled) {
		t.Fatalf("search cancellation was lost: %v", err)
	}
	if f.git("rev-parse", "HEAD") != head || f.git("write-tree") != index || f.git("status", "--porcelain=v1") != status {
		t.Fatal("search changed HEAD, Index or worktree")
	}
}

func TestCommitLogStructuredFiltersAndCandidates(t *testing.T) {
	t.Parallel()
	f := newWorkflow(t)
	if err := os.MkdirAll(filepath.Join(f.root, "dir"), 0755); err != nil {
		t.Fatal(err)
	}
	commitAt := func(name, email, timestamp, message string) string {
		t.Helper()
		cmd := exec.Command("git", "-c", "user.name="+name, "-c", "user.email="+email, "commit", "-m", message)
		cmd.Dir = f.root
		cmd.Env = append(repositoryEnvironment(), "GIT_AUTHOR_DATE="+timestamp, "GIT_COMMITTER_DATE="+timestamp)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("commit fixture: %s %v", out, err)
		}
		return f.git("rev-parse", "HEAD")
	}
	f.write("dir/literal[1] 空格.txt", "alice\n")
	f.git("add", "--", "dir/literal[1] 空格.txt")
	aliceTime := "2040-01-02T00:00:00Z"
	alice := commitAt("Alice [One]", "alice+one@example.test", aliceTime, "literal [needle]")
	f.write("dir/other.txt", "bob\n")
	f.git("add", "--", "dir/other.txt")
	bobTime := "2040-01-03T00:00:00Z"
	bob := commitAt("Bob", "bob@example.test", bobTime, "other")
	f.write("root.txt", "alice two\n")
	f.git("add", "--", "root.txt")
	commitAt("Alice [One]", "alice+one@example.test", "2040-01-04T00:00:00Z", "outside path")
	r := f.read()
	head, index, status := r.Head, f.git("write-tree"), f.git("status", "--porcelain=v1")
	aliceUser := domain.CommitLogUser{Name: "Alice [One]", Email: "alice+one@example.test"}
	bobUser := domain.CommitLogUser{Name: "Bob", Email: "bob@example.test"}

	snapshot := r.LogSnapshot
	snapshot.Paths = []string{"dir"}
	page, err := f.g.ReadCommitLog(context.Background(), r.Root, snapshot, 0, 500)
	if err != nil || len(page.Commits) != 2 || page.Commits[0].Hash != bob || page.Commits[1].Hash != alice {
		t.Fatalf("path-only filter: %+v %v", page, err)
	}
	snapshot.Paths = []string{"dir/literal[1] 空格.txt"}
	page, err = f.g.ReadCommitLog(context.Background(), r.Root, snapshot, 0, 500)
	if err != nil || len(page.Commits) != 1 || page.Commits[0].Hash != alice {
		t.Fatalf("literal path-only filter: %+v %v", page, err)
	}
	snapshot.Paths = nil
	snapshot.Authors = []domain.CommitLogUser{aliceUser, bobUser}
	page, err = f.g.ReadCommitLog(context.Background(), r.Root, snapshot, 0, 500)
	if err != nil || len(page.Commits) != 3 {
		t.Fatalf("multiple exact authors: %+v %v", page, err)
	}
	snapshot.Paths = []string{"dir/literal[1] 空格.txt"}
	snapshot.Text = domain.CommitLogTextFilter{Text: "literal [needle]"}
	page, err = f.g.ReadCommitLog(context.Background(), r.Root, snapshot, 0, 500)
	if err != nil || len(page.Commits) != 1 || page.Commits[0].Hash != alice {
		t.Fatalf("combined literal author/text/path filter: %+v %v", page, err)
	}
	snapshot.Text = domain.CommitLogTextFilter{}
	snapshot.Paths = []string{"dir"}
	after, _ := time.Parse(time.RFC3339, aliceTime)
	before, _ := time.Parse(time.RFC3339, bobTime)
	snapshot.After, snapshot.Before = after, before
	page, err = f.g.ReadCommitLog(context.Background(), r.Root, snapshot, 0, 500)
	if err != nil || len(page.Commits) != 1 || page.Commits[0].Hash != alice {
		t.Fatalf("inclusive start and exclusive end: %+v %v", page, err)
	}
	snapshot.Before = before.Add(time.Second)
	page, err = f.g.ReadCommitLog(context.Background(), r.Root, snapshot, 0, 500)
	if err != nil || len(page.Commits) != 2 || page.Commits[0].Hash != bob || page.Commits[1].Hash != alice {
		t.Fatalf("date/path/authors did not combine before paging: %+v %v", page, err)
	}
	snapshot.Text = domain.CommitLogTextFilter{Text: alice[:12], HashOnly: true}
	snapshot.Paths = []string{"root.txt"}
	page, err = f.g.ReadCommitLog(context.Background(), r.Root, snapshot, 0, 500)
	if err != nil || len(page.Commits) != 0 {
		t.Fatalf("hash fast path bypassed structured filters: %+v %v", page, err)
	}

	data, err := f.g.ReadCommitLogFilters(context.Background(), r.Root, r.LogSnapshot)
	if err != nil || data.CurrentUser != (domain.CommitLogUser{Name: "Vela Test", Email: "vela@example.test"}) ||
		!slices.Contains(data.Users, aliceUser) || !slices.Contains(data.Users, bobUser) ||
		!slices.Contains(data.Paths, "dir/literal[1] 空格.txt") || !slices.Contains(data.Paths, "root.txt") {
		t.Fatalf("repository candidates: %+v %v", data, err)
	}
	invalid := r.LogSnapshot
	invalid.Paths = []string{"../outside"}
	if _, err := f.g.ReadCommitLog(context.Background(), r.Root, invalid, 0, 1); err == nil {
		t.Fatal("adapter accepted an unsafe path")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.g.ReadCommitLogFilters(ctx, r.Root, r.LogSnapshot); !errors.Is(err, context.Canceled) {
		t.Fatalf("candidate cancellation = %v", err)
	}
	if f.git("rev-parse", "HEAD") != head || f.git("write-tree") != index || f.git("status", "--porcelain=v1") != status {
		t.Fatal("structured filters changed HEAD, Index or worktree")
	}
	if data, err := os.ReadFile(filepath.Join(r.Root, "dir", "literal[1] 空格.txt")); err != nil || string(data) != "alice\n" {
		t.Fatalf("structured filters changed worktree bytes: %q %v", data, err)
	}
}
