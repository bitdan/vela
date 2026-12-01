package ui

import (
	"path"
	"path/filepath"

	"vela/internal/domain"
)

const (
	copyProjectAbsolutePath commandID = "project.copy-absolute-path"
	copyProjectRelativePath commandID = "project.copy-relative-path"
	copyProjectFileName     commandID = "project.copy-file-name"
)

func projectPathText(id commandID, target commandTarget, repo domain.Repository) (value, disabledReason string) {
	name := target.file.Path
	if target.source != "project" || name == "" {
		return "", "Select a Project file or directory"
	}
	switch id {
	case copyProjectAbsolutePath:
		if !filepath.IsAbs(repo.Root) {
			return "", "Open a local repository to copy an absolute path"
		}
		return filepath.Join(repo.Root, filepath.FromSlash(name)), ""
	case copyProjectFileName:
		if name == "." {
			return repo.Name, ""
		}
		return path.Base(name), ""
	default:
		if name == "." {
			return "", "Select a file or directory below the repository root"
		}
		return name, ""
	}
}
