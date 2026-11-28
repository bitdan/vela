package application

import (
	"errors"
	"strings"
	"unicode/utf8"

	"vela/internal/domain"
)

const (
	maxCommitLogFilterUsers = 100
	maxCommitLogFilterPaths = 1000
)

// ValidateCommitLogFilters validates the non-revision Log filters shared by
// the UI and adapter. Branch filters have already been resolved to fixed Tips.
func ValidateCommitLogFilters(snapshot domain.CommitLogSnapshot) error {
	if len(snapshot.Authors) > maxCommitLogFilterUsers {
		return errors.New("select at most 100 users")
	}
	for _, author := range snapshot.Authors {
		if author.Name == "" || len(author.Name) > 512 || len(author.Email) > 512 ||
			!utf8.ValidString(author.Name) || !utf8.ValidString(author.Email) ||
			strings.ContainsAny(author.Name, "\x00\r\n") || strings.ContainsAny(author.Email, "\x00\r\n") {
			return errors.New("users must have a valid Git name and email without NUL or newlines")
		}
	}
	if !snapshot.After.IsZero() && !snapshot.Before.IsZero() && !snapshot.Before.After(snapshot.After) {
		return errors.New("the date range end must follow its start")
	}
	if len(snapshot.Paths) > maxCommitLogFilterPaths {
		return errors.New("select at most 1000 paths")
	}
	for _, name := range snapshot.Paths {
		if len(name) > 4096 || !utf8.ValidString(name) || !ValidProjectSearchPath(name) {
			return errors.New("choose literal repository-relative files or directories without traversal")
		}
	}
	return nil
}
