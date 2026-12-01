package gitcli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"vela/internal/application"
	"vela/internal/domain"
)

func (g *Executor) reviewImportedPatchTarget(ctx context.Context, repo domain.Repository, doc domain.ImportedPatch, state importedPatchState, preview bool) (*domain.ImportedPatchThreeWayReview, error) {
	directErr := g.checkImportedPatch(ctx, repo.Root, doc)
	if directErr == nil {
		if doc.ThreeWay {
			return nil, application.ErrImportedPatchDirect
		}
		return nil, nil
	}
	var exit *exec.ExitError
	if !errors.As(directErr, &exit) || exit.ExitCode() != 1 || (!preview && !doc.ThreeWay) {
		return nil, directErr
	}
	review := &domain.ImportedPatchThreeWayReview{}
	if err := g.checkImportedPatchThreeWayEligibility(ctx, repo, doc, state.workingDiffers); err != nil {
		review.DisabledReason = err.Error()
		if doc.ThreeWay {
			return review, err
		}
	}
	if !doc.ThreeWay {
		return review, directErr
	}
	files, err := g.predictImportedPatchThreeWay(ctx, repo, doc, state.index, preview)
	review.Files = files
	return review, err
}

func (g *Executor) checkImportedPatchThreeWayEligibility(ctx context.Context, repo domain.Repository, doc domain.ImportedPatch, workingDiffers bool) error {
	ctx = canonicalHistory(ctx)
	bases, err := application.ImportedPatchThreeWayBases(doc, len(repo.Head))
	if err != nil {
		return err
	}
	if workingDiffers {
		return application.ErrImportedPatchDirtyTargets
	}
	out, err := g.run(ctx, repo.Root, append([]string{"--literal-pathspecs", "diff-index", "--cached", "--quiet", "--no-ext-diff", "--no-renames", repo.Head, "--"}, doc.Paths...)...)
	if out.exitCode == 1 {
		return application.ErrImportedPatchDirtyTargets
	}
	if err != nil {
		return err
	}
	checked := make(map[string]string)
	for i, oid := range bases {
		ending, ok := checked[oid]
		if !ok {
			blob, err := g.runInputWithEnvLimit(ctx, repo.Root, oid+"\n", nil, maxPreviewBytes+128, "cat-file", "--batch")
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				if errors.Is(err, errOutputLimit) {
					return errors.New("3-way base blob exceeds the 2 MiB preview limit")
				}
				return application.ErrImportedPatchBaseObjects
			}
			header, body, _ := strings.Cut(blob.stdout, "\n")
			fields := strings.Fields(header)
			if len(fields) != 3 || fields[0] != oid || fields[1] != "blob" {
				return application.ErrImportedPatchBaseObjects
			}
			content, ok := strings.CutSuffix(body, "\n")
			size, err := strconv.Atoi(fields[2])
			if !ok || err != nil || size != len(content) {
				return errors.New("invalid 3-way base blob response")
			}
			if size > maxPreviewBytes {
				return errors.New("3-way base blob exceeds the 2 MiB preview limit")
			}
			ending, err = application.UniformTextLineEnding(content)
			if err != nil {
				return fmt.Errorf("3-way base blob must be supported text: %w", err)
			}
			checked[oid] = ending
		}
		patchEnding, err := application.ImportedPatchLineEnding(doc.Files[i])
		if err != nil {
			return err
		}
		if ending != "" && patchEnding != "" && ending != patchEnding {
			return errors.New("3-way base and patch line endings differ")
		}
	}
	return g.checkImportedPatchMergeDrivers(ctx, repo.Root, doc.Paths)
}

func (g *Executor) checkImportedPatchMergeDrivers(ctx context.Context, root string, paths []string) error {
	// The three-way command selects Git's text driver. A driver configured
	// under one of these names could shadow the built-in or an attr sentinel.
	out, err := g.run(ctx, root, "config", "--name-only", "--get-regexp", `^merge\.(text|set|unspecified)\.driver$`)
	if err == nil {
		return errors.New("3-way patch import requires Git's built-in text merge driver")
	}
	if out.exitCode != 1 || ctx.Err() != nil {
		return err
	}
	args := append([]string{"--literal-pathspecs", "check-attr", "-z", "merge", "conflict-marker-size", "--"}, paths...)
	value, err := g.read(ctx, root, args...)
	if err != nil {
		return err
	}
	fields := nulFields(value)
	if len(fields) != 6*len(paths) {
		return errors.New("invalid three-way patch target attributes")
	}
	for i := 0; i < len(fields); i += 6 {
		switch fields[i+2] {
		case "unspecified", "set", "text":
		default:
			return errors.New("3-way patch import requires Git's built-in text merge driver")
		}
		if size, err := strconv.Atoi(fields[i+5]); err == nil && size > 1024 {
			return errors.New("the conflict marker size exceeds the merge editor limit")
		}
	}
	return nil
}

func importedPatchThreeWayArgs(doc domain.ImportedPatch) []string {
	args := []string{"-c", "merge.default=text", "-c", "merge.conflictStyle=merge"}
	return append(append(args, importedPatchArgs(doc)...), "--3way")
}

func (g *Executor) predictImportedPatchThreeWay(ctx context.Context, repo domain.Repository, doc domain.ImportedPatch, index string, classify bool) (map[string]domain.PatchMergeStatus, error) {
	ctx = canonicalHistory(ctx)
	tmp, err := os.MkdirTemp("", "vela-patch-three-way-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	objects := filepath.Join(tmp, "objects")
	if err := os.Mkdir(objects, 0700); err != nil {
		return nil, err
	}
	env := []string{
		"GIT_INDEX_FILE=" + filepath.Join(tmp, "index"),
		"GIT_OBJECT_DIRECTORY=" + objects,
		"GIT_ALTERNATE_OBJECT_DIRECTORIES=" + strconv.Quote(filepath.ToSlash(filepath.Join(repo.CommonDir, "objects"))),
	}
	if _, err := g.runInputWithEnv(ctx, repo.Root, index, env, "-c", "core.splitIndex=false", "-c", "core.hooksPath="+tmp, "update-index", "-z", "--index-info"); err != nil {
		return nil, err
	}
	// Even --check can create Git blobs. Keep its objects and the simulated
	// conflict stages private, and use --cached so neither call writes files.
	args := append([]string{"-c", "core.hooksPath=" + tmp, "-c", "core.splitIndex=false"}, importedPatchThreeWayArgs(doc)...)
	args = append(args, "--cached")
	check, checkErr := g.runInputWithEnv(ctx, repo.Root, doc.Text, env, append(args, "--check", "-")...)
	if checkErr != nil && (check.exitCode != 1 || ctx.Err() != nil) {
		return nil, fmt.Errorf("3-way patch check failed: %w: %s", checkErr, strings.TrimSpace(check.stderr))
	}
	out, applyErr := g.runInputWithEnv(ctx, repo.Root, doc.Text, env, append(args, "-")...)
	conflicts, err := g.importedPatchUnmerged(ctx, repo.Root, env, doc, out, applyErr)
	if err != nil {
		return nil, fmt.Errorf("3-way patch check failed: %w", err)
	}
	if checkErr != nil && len(conflicts) == 0 {
		return nil, fmt.Errorf("3-way patch check failed: %w: %s", checkErr, strings.TrimSpace(check.stderr))
	}
	if !classify {
		return nil, nil
	}
	results := make(map[string]domain.PatchMergeStatus, len(doc.Paths))
	for i, file := range doc.Files {
		path := doc.Paths[i]
		if conflicts[path] {
			results[path] = domain.PatchMergeConflict
			continue
		}
		var text strings.Builder
		text.WriteString(file.Header)
		for _, hunk := range file.Hunks {
			text.WriteString(hunk.Text)
		}
		single := doc
		single.Text = text.String()
		results[path] = domain.PatchMergeClean
		if g.checkImportedPatch(ctx, repo.Root, single) == nil {
			results[path] = domain.PatchAppliesDirectly
		}
	}
	return results, ctx.Err()
}

func (g *Executor) importedPatchUnmerged(ctx context.Context, root string, env []string, doc domain.ImportedPatch, out result, applyErr error) (map[string]bool, error) {
	if applyErr == nil {
		return nil, nil
	}
	if out.exitCode == 1 && ctx.Err() == nil {
		index, err := g.runInputWithEnv(ctx, root, "", env, "ls-files", "-u", "-z")
		if err != nil {
			return nil, errors.Join(applyErr, err)
		}
		conflicts := make(map[string]bool)
		for _, file := range conflictsFromIndex(index.stdout) {
			if file.Base == "" || file.Current == "" || file.Incoming == "" || !slices.Contains(doc.Paths, file.Path) {
				return nil, fmt.Errorf("unexpected unmerged index entry for %q: %w", file.Path, applyErr)
			}
			conflicts[file.Path] = true
		}
		if len(conflicts) > 0 {
			return conflicts, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", applyErr, strings.TrimSpace(out.stderr))
}

func (g *Executor) applyImportedPatchThreeWay(ctx context.Context, repo domain.Repository, doc domain.ImportedPatch) error {
	ctx = canonicalHistory(ctx)
	if err := g.checkImportedPatchMergeDrivers(ctx, repo.Root, doc.Paths); err != nil {
		return err
	}
	// --3way implies --index, which compares index stat data with the working
	// file and does not look at content. The caller has already verified the
	// content, so refresh stat data explicitly instead of relying on a side
	// effect of some earlier read. A real edit still differs and stays dirty.
	if _, err := g.runInput(ctx, repo.Root, "", "-c", "core.fsmonitor=false", "update-index", "-q", "--refresh"); err != nil {
		return err
	}
	out, applyErr := g.runInput(ctx, repo.Root, doc.Text, append(importedPatchThreeWayArgs(doc), "-")...)
	conflicts, err := g.importedPatchUnmerged(ctx, repo.Root, nil, doc, out, applyErr)
	if err != nil {
		return fmt.Errorf("patch application stopped; inspect refreshed files and index before retrying (changes may have been written): %w", err)
	}
	if len(conflicts) > 0 {
		return &domain.ImportedPatchConflicts{Clean: len(doc.Paths) - len(conflicts), Conflicted: len(conflicts)}
	}
	return nil
}
