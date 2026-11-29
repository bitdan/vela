package gitcli

import (
	"context"
	"errors"
	"strings"
	"sync"

	"vela/internal/domain"
)

const refListingFormat = "%(refname)%00%(objectname)%00%(*objectname)%00%(symref)%00%(objecttype)%00%(*objecttype)"
const refUpstreamFormat = refListingFormat + "%00%(upstream:remotename)%00%(upstream:remoteref)"

type refListing struct {
	withUpstreams    string
	withoutUpstreams string
}

func (g *Executor) readRefListing(ctx context.Context, root string, includeUpstreams bool) (refListing, error) {
	if !includeUpstreams {
		output, err := g.read(ctx, root, "for-each-ref", "--sort=refname", "--format="+refListingFormat, "refs/heads", "refs/remotes", "refs/tags")
		return refListing{withoutUpstreams: output}, err
	}

	var listing refListing
	var localErr, otherErr error
	var requests sync.WaitGroup
	requests.Go(func() {
		listing.withUpstreams, localErr = g.read(ctx, root, "for-each-ref", "--sort=refname", "--format="+refUpstreamFormat, "refs/heads")
	})
	listing.withoutUpstreams, otherErr = g.read(ctx, root, "for-each-ref", "--sort=refname", "--format="+refListingFormat, "refs/remotes", "refs/tags")
	requests.Wait()

	switch {
	case localErr == nil && otherErr == nil:
		return listing, nil
	case localErr == nil:
		return refListing{}, otherErr
	case otherErr == nil || otherErr == ctx.Err():
		return refListing{}, localErr
	default:
		return refListing{}, errors.Join(localErr, otherErr)
	}
}

func parseRefListing(repo *domain.Repository, listing refListing) {
	rowCount := strings.Count(listing.withUpstreams, "\n") + strings.Count(listing.withoutUpstreams, "\n")
	repo.Refs = make(map[string]string, rowCount)
	repo.RemoteBranches = make(map[string]bool)
	repo.Upstreams = make(map[string]domain.Upstream)
	repo.LogSnapshot.Refs = make(map[string][]string)
	appendRefRows(repo, listing.withUpstreams, 8, rowCount)
	appendRefRows(repo, listing.withoutUpstreams, 6, rowCount)
}

func appendRefRows(repo *domain.Repository, output string, columnCount, rowCount int) {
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
