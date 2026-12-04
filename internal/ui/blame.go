package ui

import (
	"strings"

	"vela/internal/domain"
)

func (a *Workspace) blameRevision(target commandTarget) string {
	source := target.source
	if _, right, ok := domain.ParseComparisonSource(source); ok {
		if right != "" {
			return right
		}
		return a.Model.Active().Repository.Head
	}
	switch source {
	case "", "project", "working", "staged", "editor":
		return a.Model.Active().Repository.Head
	}
	for _, prefix := range []string{"revision:", "local:", "before:"} {
		source = strings.TrimPrefix(source, prefix)
	}
	if fixedObjectID(source) {
		return source
	}
	return operationRef(a.Model.Active().Repository, source)
}

func fixedObjectID(source string) bool {
	return (len(source) == 40 || len(source) == 64) && strings.Trim(source, "0123456789abcdef") == ""
}
