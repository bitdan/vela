package application

import (
	"slices"

	"vela/internal/domain"
)

func RebaseEditDirty(repo domain.Repository) bool {
	return len(repo.Staged) != 0 || len(repo.Conflicts) != 0 || slices.ContainsFunc(repo.Working, func(file domain.File) bool {
		return file.Status != "?" && file.Status != "!"
	})
}
