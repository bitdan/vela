package gitcli

import (
	"context"
	"strings"

	"vela/internal/domain"
)

func (g *Executor) readRefListing(ctx context.Context, root string, includeUpstreams bool) (string, error) {
	format := "%(refname)%00%(objectname)%00%(*objectname)%00%(symref)%00%(objecttype)%00%(*objecttype)"
	if includeUpstreams {
		format += "%00%(upstream:remotename)%00%(upstream:remoteref)"
	}
	return g.read(ctx, root, "for-each-ref", "--sort=refname", "--format="+format, "refs/heads", "refs/remotes", "refs/tags")
}

func parseRefListing(repo *domain.Repository, output string, includeUpstreams bool) {
	columnCount := 6
	if includeUpstreams {
		columnCount = 8
	}
	rowCount := strings.Count(output, "\n")
	repo.Refs = make(map[string]string, rowCount)
	repo.RemoteBranches = make(map[string]bool)
	repo.Upstreams = make(map[string]domain.Upstream)
	repo.LogSnapshot.Refs = make(map[string][]string)
	for row := range strings.SplitSeq(output, "\n") {
		fields, ok := splitRefRow(row, columnCount)
		if !ok {
			continue
		}
		fullName, hash, peeled, symref := fields[0], fields[1], fields[2], fields[3]
		if symref != "" {
			if strings.HasPrefix(fullName, "refs/remotes/") {
				if repo.RemoteSymrefs == nil {
					repo.RemoteSymrefs = make(map[string]string)
				}
				repo.RemoteSymrefs[fullName] = symref
			}
			continue
		}
		repo.Refs[fullName] = hash
		name := fullName
		switch {
		case strings.HasPrefix(fullName, "refs/heads/"):
			name = strings.TrimPrefix(fullName, "refs/heads/")
			if branch, ok := strings.CutPrefix(fields[7], "refs/heads/"); fields[6] != "" && ok {
				repo.Upstreams[name] = domain.Upstream{Remote: fields[6], Branch: branch}
			}
		case strings.HasPrefix(fullName, "refs/remotes/"):
			name = strings.TrimPrefix(fullName, "refs/remotes/")
			if repo.Refs["refs/heads/"+name] != "" {
				name = fullName
			}
			repo.RemoteBranches[name] = true
		}
		if peeled != "" {
			hash = peeled
		}
		if repo.Branches == nil {
			repo.Branches = make([]string, 0, rowCount)
		}
		repo.Branches = append(repo.Branches, name)
		repo.LogSnapshot.Refs[hash] = append(repo.LogSnapshot.Refs[hash], name)
		if fields[4] == "commit" || fields[5] == "commit" {
			if repo.LogSnapshot.Tips == nil {
				repo.LogSnapshot.Tips = make([]string, 0, rowCount+1)
			}
			repo.LogSnapshot.Tips = append(repo.LogSnapshot.Tips, hash)
		}
	}
}

func splitRefRow(row string, columnCount int) (fields [8]string, ok bool) {
	for index := range columnCount - 1 {
		fields[index], row, ok = strings.Cut(row, "\x00")
		if !ok {
			return fields, false
		}
	}
	fields[columnCount-1] = row
	return fields, !strings.Contains(row, "\x00")
}
