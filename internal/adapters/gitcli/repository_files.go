package gitcli

import (
	"context"
	"errors"
	"strings"

	"vela/internal/domain"
)

type repositoryFiles struct {
	index   string
	paths   string
	deleted map[string]bool
}

func (g *Executor) readRepositoryFiles(ctx context.Context, root string) (repositoryFiles, error) {
	value, err := g.read(ctx, root, "ls-files", "-t", "--stage", "--cached", "--others", "--deleted", "--exclude-standard", "-z")
	if err != nil {
		return repositoryFiles{}, err
	}
	return parseRepositoryFiles(value)
}

func parseRepositoryFiles(value string) (repositoryFiles, error) {
	var files repositoryFiles
	if value == "" {
		return files, nil
	}
	var index, paths strings.Builder
	var lastTrackedPath string
	for record := range strings.SplitSeq(strings.TrimSuffix(value, "\x00"), "\x00") {
		if len(record) < 3 || record[1] != ' ' {
			return repositoryFiles{}, errors.New("invalid Git file listing")
		}
		entry := record[2:]
		switch record[0] {
		case '?':
			paths.WriteString(entry)
			paths.WriteByte(0)
		case 'H', 'S', 'M', 'R':
			_, path, ok := strings.Cut(entry, "\t")
			if !ok || path == "" {
				return repositoryFiles{}, errors.New("invalid Git index entry")
			}
			if record[0] == 'R' {
				if files.deleted == nil {
					files.deleted = make(map[string]bool)
				}
				files.deleted[path] = true
				continue
			}
			index.WriteString(entry)
			index.WriteByte(0)
			if path != lastTrackedPath {
				paths.WriteString(path)
				paths.WriteByte(0)
				lastTrackedPath = path
			}
		default:
			return repositoryFiles{}, errors.New("invalid Git file listing tag")
		}
	}
	files.index, files.paths = index.String(), paths.String()
	return files, nil
}

func (files repositoryFiles) project(staged, working []domain.File) []domain.File {
	statuses := make(map[string]string, len(staged)+len(working))
	for _, file := range staged {
		statuses[file.Path] = file.Status
	}
	for _, file := range working {
		statuses[file.Path] = file.Status
	}
	var project []domain.File
	for path := range strings.SplitSeq(strings.TrimSuffix(files.paths, "\x00"), "\x00") {
		if path != "" && !files.deleted[path] {
			project = append(project, domain.File{Path: path, Status: statuses[path]})
		}
	}
	return project
}
