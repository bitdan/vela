package gitcli

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"vela/internal/domain"
)

func TestReadRepositoryRefListing(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "no-global-config"))
	ctx := context.Background()
	fixture := newWorkflow(t)
	const path = "文件 name.txt"
	const branch = "主题/review+%#@,(!)"
	const remoteRef = "refs/remotes/origin/" + branch
	const remoteHead = "refs/remotes/origin/HEAD"
	const commitTag = "refs/tags/发布+%#@,(!)"
	const blobTag = "refs/tags/file-blob"
	head := fixture.git("rev-parse", "HEAD")
	taggedCommit := fixture.git("commit-tree", "HEAD^{tree}", "-m", "separate root")
	blob := fixture.git("rev-parse", "HEAD:"+path)
	fixture.git("branch", branch)
	fixture.git("branch", "origin/"+branch)
	fixture.git("update-ref", remoteRef, head)
	fixture.git("symbolic-ref", remoteHead, remoteRef)
	fixture.git("tag", "-a", strings.TrimPrefix(commitTag, "refs/tags/"), "-m", "commit tag", taggedCommit)
	fixture.git("tag", "-a", strings.TrimPrefix(blobTag, "refs/tags/"), "-m", "blob tag", blob)
	fixture.write(path, "staged\n")
	fixture.git("add", "--", path)
	fixture.write(path, "working\n")
	index := fixture.git("ls-files", "--stage")
	status := fixture.git("status", "--porcelain=v2")

	before := fixture.read()
	wantRefs := map[string]string{
		"refs/heads/main":             head,
		"refs/heads/" + branch:        head,
		"refs/heads/origin/" + branch: head,
		remoteRef:                     head,
		commitTag:                     fixture.git("rev-parse", commitTag),
		blobTag:                       fixture.git("rev-parse", blobTag),
	}
	wantBranches := []string{"main", "origin/" + branch, branch, remoteRef, blobTag, commitTag}
	wantTips := []string{head, taggedCommit}
	slices.Sort(wantTips)
	if !maps.Equal(before.Refs, wantRefs) || !slices.Equal(before.Branches, wantBranches) {
		t.Fatalf("wrong refs or display names: %v %v", before.Refs, before.Branches)
	}
	if !maps.Equal(before.RemoteBranches, map[string]bool{remoteRef: true}) ||
		!maps.Equal(before.RemoteSymrefs, map[string]string{remoteHead: remoteRef}) ||
		len(before.Upstreams) != 0 {
		t.Fatalf("wrong remote refs, symrefs, or upstreams: %v %v %v", before.RemoteBranches, before.RemoteSymrefs, before.Upstreams)
	}
	if !slices.Equal(before.LogSnapshot.Tips, wantTips) ||
		!slices.Equal(before.LogSnapshot.Refs[taggedCommit], []string{commitTag}) ||
		!slices.Equal(before.LogSnapshot.Refs[blob], []string{blobTag}) {
		t.Fatalf("wrong peeled tag refs or log tips: %+v", before.LogSnapshot)
	}

	fixture.git("remote", "add", "origin", "https://example.test/project.git")
	fixture.git("config", "remote.origin.fetch", "+refs/heads/source/*:refs/remotes/origin/主题/*")
	fixture.git("config", "branch."+branch+".remote", "origin")
	upstreamBranch := "source/" + strings.TrimPrefix(branch, "主题/")
	fixture.git("config", "branch."+branch+".merge", "refs/heads/"+upstreamBranch)
	after, err := fixture.g.RefreshRepository(ctx, before)
	if err != nil {
		t.Fatal(err)
	}
	wantUpstreams := map[string]domain.Upstream{branch: {Remote: "origin", Branch: upstreamBranch}}
	if !maps.Equal(after.Upstreams, wantUpstreams) || !maps.Equal(after.Refs, wantRefs) ||
		!slices.Equal(after.Branches, wantBranches) || !slices.Equal(after.LogSnapshot.Tips, wantTips) {
		t.Fatalf("refresh changed refs or lost custom upstream: %v %v %v", after.Upstreams, after.Refs, after.Branches)
	}
	if before.Head != head || after.Head != head || before.IndexVersion != after.IndexVersion ||
		before.WorktreeVersion != after.WorktreeVersion || fixture.git("rev-parse", "HEAD") != head ||
		fixture.git("ls-files", "--stage") != index || fixture.git("status", "--porcelain=v2") != status {
		t.Fatal("ref reads changed HEAD, index, or worktree")
	}
}

func TestReadRepositoryRefListingMatchesFullQuery(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "no-global-config"))
	fixture := newWorkflow(t)
	const branch = "主题/review+%#@,(!)"
	const remoteRef = "refs/remotes/origin/" + branch
	const remoteHead = "refs/remotes/origin/HEAD"
	head := fixture.git("rev-parse", "HEAD")
	taggedCommit := fixture.git("commit-tree", "HEAD^{tree}", "-m", "tagged root")
	blob := fixture.git("rev-parse", "HEAD:文件 name.txt")
	fixture.git("remote", "add", "origin", "https://example.test/project.git")
	fixture.git("update-ref", remoteRef, head)
	fixture.git("symbolic-ref", remoteHead, remoteRef)
	fixture.git("branch", "--track", branch, remoteRef)
	fixture.git("branch", "origin/"+branch)
	fixture.git("tag", "-a", "发布+%#@,(!)", "-m", "commit tag", taggedCommit)
	fixture.git("tag", "-a", "file-blob", "-m", "blob tag", blob)

	got := fixture.read()
	const fullFormat = "%(refname)%00%(objectname)%00%(*objectname)%00%(symref)%00%(objecttype)%00%(*objecttype)%00%(upstream:remotename)%00%(upstream:remoteref)"
	full, err := fixture.g.read(t.Context(), fixture.root, "for-each-ref", "--sort=refname", "--format="+fullFormat, "refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		t.Fatal(err)
	}
	var want domain.Repository
	parseRefListing(&want, refListing{withUpstreams: full})
	want.LogSnapshot.Tips = append(want.LogSnapshot.Tips, head)
	slices.Sort(want.LogSnapshot.Tips)
	want.LogSnapshot.Tips = slices.Compact(want.LogSnapshot.Tips)
	if want.Upstreams[branch] != (domain.Upstream{Remote: "origin", Branch: branch}) ||
		want.RemoteSymrefs[remoteHead] != remoteRef || len(want.LogSnapshot.Tips) != 2 {
		t.Fatalf("full query did not exercise upstreams, symrefs and annotated tips: %+v", want)
	}
	for _, field := range []struct {
		name      string
		got, want any
	}{
		{"Refs", got.Refs, want.Refs},
		{"Branches", got.Branches, want.Branches},
		{"RemoteBranches", got.RemoteBranches, want.RemoteBranches},
		{"Upstreams", got.Upstreams, want.Upstreams},
		{"RemoteSymrefs", got.RemoteSymrefs, want.RemoteSymrefs},
		{"LogSnapshot.Refs", got.LogSnapshot.Refs, want.LogSnapshot.Refs},
		{"LogSnapshot.Tips", got.LogSnapshot.Tips, want.LogSnapshot.Tips},
	} {
		if !reflect.DeepEqual(field.got, field.want) {
			t.Errorf("%s differs from full query: got %#v, want %#v", field.name, field.got, field.want)
		}
	}

	t.Run("Canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		listing, err := fixture.g.readRefListing(ctx, fixture.root, true)
		if !errors.Is(err, context.Canceled) || listing != (refListing{}) {
			t.Fatalf("canceled ref listing returned %+v, %v", listing, err)
		}
	})
}

func TestReadRepositoryRefConfigVersionsMatchGit(t *testing.T) {
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	global := filepath.Join(t.TempDir(), "global")
	if err := os.WriteFile(global, []byte(`[remote "Upper.远端"]
	url = https://example.test/first.git
	mirror
[url "https://example.test/"]
	insteadOf = shortcut:
`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	fixture := newWorkflow(t)
	include := filepath.Join(t.TempDir(), "included")
	if err := os.WriteFile(include, []byte(`[remote "Upper.远端"]
	url = https://example.test/second.git
	pushurl = https://example.test/push.git
	fetch = +refs/heads/*:refs/remotes/Upper.远端/*
	prune = true
	note = "first\nsecond"
[branch "main"]
	remote = Upper.远端
	merge = refs/heads/main
`), 0600); err != nil {
		t.Fatal(err)
	}
	fixture.git("config", "include.path", filepath.ToSlash(include))
	repo := fixture.read()
	ctx := context.Background()
	_, transportVersion, err := fixture.g.readRemoteConfig(ctx, repo.Root)
	if err != nil {
		t.Fatal(err)
	}
	managementVersion, err := fixture.g.remoteManagementVersion(ctx, repo.Root)
	if err != nil {
		t.Fatal(err)
	}
	if repo.RemoteVersion != transportVersion || repo.RemoteManagementVersion != managementVersion {
		t.Fatal("batched config fingerprints differ from Git write-time checks")
	}
	if len(repo.Remotes) != 1 || repo.Remotes[0].Name != "Upper.远端" ||
		!slices.Equal(repo.Remotes[0].FetchURLs, []string{"https://example.test/first.git", "https://example.test/second.git"}) ||
		!slices.Equal(repo.Remotes[0].PushURLs, []string{"https://example.test/push.git"}) {
		t.Fatalf("remote URL order or source data changed: %+v", repo.Remotes)
	}
	if repo.Upstreams["main"] != (domain.Upstream{Remote: "Upper.远端", Branch: "main"}) {
		t.Fatalf("included upstream lost: %v", repo.Upstreams)
	}
}
