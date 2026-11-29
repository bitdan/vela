package gitcli

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"vela/internal/domain"
)

const (
	remoteTransportConfigPattern  = `^remote\..*\.(url|pushurl|fetch|mirror)$`
	remoteManagementConfigPattern = `^(remote\..*|branch\..*)$`
)

var remoteTransportConfigKey = regexp.MustCompile(remoteTransportConfigPattern)

func (g *Executor) readRefConfig(ctx context.Context, repo *domain.Repository) (bool, error) {
	out, err := g.run(ctx, repo.Root, "config", "--null", "--show-scope", "--show-origin", "--get-regexp", `^(remote\..*|branch\..*|url\..*)$`)
	if err != nil && (out.exitCode != 1 || ctx.Err() != nil) {
		return false, err
	}
	var management, transport strings.Builder
	for records := out.stdout; records != ""; {
		_, afterScope, scopeOK := strings.Cut(records, "\x00")
		_, afterOrigin, originOK := strings.Cut(afterScope, "\x00")
		entry, remaining, entryOK := strings.Cut(afterOrigin, "\x00")
		if !scopeOK || !originOK || !entryOK {
			return false, errors.New("invalid Git ref configuration record")
		}
		record := records[:len(records)-len(remaining)]
		records = remaining
		key, _, _ := strings.Cut(entry, "\n")
		if strings.HasPrefix(key, "remote.") || strings.HasPrefix(key, "branch.") {
			management.WriteString(record)
		}
		if remoteTransportConfigKey.MatchString(key) {
			transport.WriteString(entry)
			transport.WriteByte(0)
		}
	}
	config := transport.String()
	repo.RemoteVersion = remoteConfigVersion(config)
	repo.RemoteManagementVersion = remoteConfigVersion(management.String())
	repo.Remotes = parseRemoteURLs(config)
	return out.stdout != "", nil
}

func remoteConfigVersion(config string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(config)))
}
