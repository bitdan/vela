package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"vela/internal/application"
	"vela/internal/domain"
)

type readRequest struct {
	cancel          context.CancelFunc
	projectPreview  *projectPreviewOpen
	projectFileOpen *projectFileNavigation
}

func stopRead(request **readRequest) {
	if *request != nil {
		(*request).cancel()
		*request = nil
	}
}

func (a *Workspace) readFileSource(ctx context.Context, root, source string, file domain.File, done func(domain.File, error)) {
	if a.ReadRepositoryFile == nil {
		done(file, errors.New("file reader is unavailable"))
		return
	}
	a.ReadRepositoryFile(ctx, root, source, file, done)
}

func (a *Workspace) chooseRepository() {
	if a.pickingRepository {
		return
	}
	a.pickingRepository = true
	a.PickRepositoryDirectory(func(directory string, err error) {
		a.pickingRepository = false
		if err != nil {
			a.record("Could not choose repository · " + err.Error())
		} else if directory != "" {
			a.loadRepository(directory, false)
		}
	})
}

func (a *Workspace) loadRepository(directory string, refresh bool) {
	a.refPicker = nil
	a.shelfGroupDialog = nil
	a.clearInlineBlame()
	a.stopAnnotationRead()
	a.stopAnnotationHover()
	a.closeLineCommitDetails()
	a.closeIdleHunkDialog()
	a.closeSquashPreview()
	if s := a.repositoryOperation; s != nil {
		stopRead(&s.shelfHunkRead)
	}
	a.stopBackgroundTasks()
	a.closeProjectFileDialog()
	a.closeBranchComparisonDialog()
	a.stopComparisonTabReads()
	a.stopHistoryComparison()
	a.closeRevisionBrowser()
	a.changelistDialog = nil
	a.closeProjectSearchDialog()
	a.fileTypeDialog = nil
	stopRead(&a.logRead)
	a.cancelLogFilterDataRead()
	a.stopSourceDecision()
	a.stopPatchExports()
	a.closeLineHistory()
	a.closeFileHistoryDialog()
	a.repositoryNavigation++
	stopRead(&a.sessionRestore)
	stopRead(&a.repositoryRead)
	stopRead(&a.repositoryFileRead)
	ctx, cancel := context.WithCancel(context.Background())
	request := &readRequest{cancel: cancel}
	a.repositoryRead = request
	writeAtStart := a.repositoryWrite
	a.status = "Loading repository…"
	a.ReadRepository(ctx, directory, func(repo domain.Repository, err error) {
		if a.repositoryRead != request {
			return
		}
		stopRead(&a.repositoryRead)
		if err != nil {
			a.record("Could not load repository · " + err.Error())
			return
		}
		// The reader returns Git's canonical root (including Windows long paths).
		for i := range a.savedRepositories {
			if a.savedRepositories[i].Root == directory {
				a.savedRepositories[i].Root = repo.Root
			}
		}
		if writeAtStart != "" && writeAtStart == repo.Root {
			for i, session := range a.Model.Sessions {
				if session.Repository.Root == repo.Root {
					a.Model.Switch(i)
					a.status = "Opened " + repo.Name
					return
				}
			}
		}
		a.Model.Switch(a.installRepository(repo))
		a.syncBackgroundRepository()
		a.loadPendingLogText()
		a.ensureLogFilterData()
		if refresh {
			a.status = "Refreshed " + repo.Name
		} else {
			a.status = "Opened " + repo.Name
		}
		a.restoreLoadedRepository()
	})
}

func (a *Workspace) installRepository(repo domain.Repository) int {
	if a.Model.Active().Repository.Root == repo.Root {
		stopRead(&a.logRead)
		stopRead(&a.repo().logFilterDataRead)
	}
	index := slices.IndexFunc(a.Model.Sessions, func(s application.Session) bool { return s.Repository.Root == repo.Root })
	view := newRepoView(repo, a.Layout)
	session := application.Session{Repository: repo, Branch: repo.CurrentBranch}
	if index < 0 {
		index = len(a.repos)
		a.Model.Sessions = append(a.Model.Sessions, session)
		a.repos = append(a.repos, view)
	} else {
		previous, oldView := a.Model.Sessions[index], a.repos[index]
		session.Message = previous.Message
		session.Changelists = application.CloneChangelists(previous.Changelists)
		session.Amend = previous.Amend && previous.Repository.Head == repo.Head
		view.tabs, view.closed, view.active = oldView.tabs, oldView.closed, oldView.active
		view.pendingTabs = oldView.pendingTabs
		view.pendingActiveTab = oldView.pendingActiveTab
		view.mergeDrafts, view.mergeActive = oldView.mergeDrafts, oldView.mergeActive
		view.split, view.splitMoved, view.splitSize, view.splitVertical = oldView.split, oldView.splitMoved, oldView.splitSize, oldView.splitVertical
		view.toolPage, view.console, view.consoleOpen = oldView.toolPage, oldView.console, oldView.consoleOpen
		view.project, view.projectReady, view.projectShowPaths = oldView.project, oldView.projectReady, oldView.projectShowPaths
		view.projectCompact = oldView.projectCompact
		view.projectIndex, view.projectNavigation = oldView.projectIndex, oldView.projectNavigation
		view.reconcileProjectCompaction(oldView.projectTree.compact)
		view.commitGroup, view.historyGroup = oldView.commitGroup, oldView.historyGroup
		view.changelistFilter = oldView.changelistFilter
		view.historyHideDetails, view.historyPreview = oldView.historyHideDetails, oldView.historyPreview
		view.logQuery, view.logBranches, view.logUsers, view.logPaths = oldView.logQuery, oldView.logBranches, oldView.logUsers, oldView.logPaths
		view.logFavorites, view.logRecentBranches, view.logRecentUsers, view.logRecentPaths = oldView.logFavorites, oldView.logRecentBranches, oldView.logRecentUsers, oldView.logRecentPaths
		view.recentCheckouts = refPickerRecentCheckouts(oldView.recentCheckouts, previous.Repository, repo)
		view.logText.filter, view.logText.recent, view.logText.selected = oldView.logText.filter, oldView.logText.recent, oldView.logText.selected
		view.logText.appliedDraft = oldView.logText.appliedDraft
		view.logText.pending = mainLogQueryActive(repo.Root, &view)
		view.logHistoryPath, view.logDate = oldView.logHistoryPath, oldView.logDate
		view.logNoMerges, view.logFirstParent, view.logTopo = oldView.logNoMerges, oldView.logFirstParent, oldView.logTopo
		view.logExcludeRef, view.logView, view.logHideRoot = oldView.logExcludeRef, oldView.logView, oldView.logHideRoot
		if previous.Commit >= 0 && previous.Commit < len(previous.Repository.History) {
			hash := previous.Repository.History[previous.Commit].Hash
			if selected := slices.IndexFunc(repo.History, func(c domain.Commit) bool { return c.Hash == hash }); selected >= 0 {
				session.Commit = selected
			}
		}
		a.Model.Sessions[index], a.repos[index] = session, view
	}
	a.Model.Sessions[index].Changelists.Normalize(repo)
	if a.Model.Active().Repository.Root == repo.Root {
		a.syncBackgroundRepository()
	}
	return index
}

func (a *Workspace) readFileForCommand(id commandID, target commandTarget) {
	a.cancelSessionNavigation()
	root := a.Model.Active().Repository.Root
	source := strings.TrimPrefix(target.source, "revision:")
	file := target.file
	if source == "shelf" || source == "shelf-file" {
		entry, ok := a.realShelfEntry(target)
		if !ok {
			a.record("Shelf changed; refresh before previewing")
			return
		}
		source = "shelf:" + entry.ID
	}
	switch id {
	case openCode, openRightSplit, previewProjectFile:
		if id == openRightSplit && target.tabID != "" && a.repo().tabIndex(target.tabID) >= 0 {
			a.splitTab(target.tabID, false, false)
			return
		}
		source = "project"
	case previewDiff, openDiff:
		if source == "project" {
			source, file = a.projectChange(file.Path)
		}
		if source == "working" && file.Status == "U" && a.Model.Active().Repository.ResolvingConflicts() {
			if id == previewDiff && a.ReadMergeDocument != nil {
				a.run(openMergeEditor, commandTarget{file: file})
				return
			}
			source = "merge-conflict"
		}
	case compareLocal:
		source = "local:" + source
	case compareBranch:
		source = "local:" + target.refOID
		file = domain.File{Path: file.Path}
	case compareBefore:
		source = "before:" + source
	}
	a.repo().mergeActive = ""
	stopRead(&a.repositoryFileRead)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	request := &readRequest{cancel: cancel, projectFileOpen: target.projectFileOpen}
	if id == previewProjectFile {
		request.projectPreview = &projectPreviewOpen{path: file.Path}
	}
	a.repositoryFileRead = request
	var comparison *branchComparisonDialog
	if target.tabID != "" {
		if owner := a.comparisonTarget(target); owner != nil && owner.isTreeComparison() {
			comparison = owner
			comparison.diffRequest = request
		}
	}
	if request.projectFileOpen == nil {
		a.status = "Loading " + file.Path + "…"
	}
	readSource := source
	if id == openRevision {
		readSource = "revision:" + source
	}
	a.readFileSource(ctx, root, readSource, file, func(resolved domain.File, err error) {
		currentComparison := comparison == nil || comparison.diffRequest == request
		if comparison != nil && currentComparison {
			comparison.diffRequest = nil
		}
		if a.repositoryFileRead != request || a.Model.Active().Repository.Root != root {
			return
		}
		if err == nil {
			err = ctx.Err()
		}
		stopRead(&a.repositoryFileRead)
		if request.projectFileOpen != nil && *request.projectFileOpen != a.currentProjectFileNavigation() {
			return
		}
		if comparison != nil {
			r := a.repo()
			if !currentComparison || !a.comparisonAlive(comparison) || !comparison.ready ||
				comparison.comparison.Source() != source || r.preview != nil || r.tabs[r.active].id != target.tabID {
				return
			}
		}
		if err != nil {
			if request.projectFileOpen != nil {
				a.record("Project file action completed · Could not open " + file.Path + " · " + err.Error())
				return
			}
			if id == compareBranch && errors.Is(err, application.ErrFileNotInRevision) {
				a.record(fileRefMissingMessage(target.source, file.Path))
				return
			}
			a.record("Could not read file · " + err.Error())
			return
		}
		if id == compareBranch && resolved.Path != file.Path {
			a.record("Could not compare file · Unexpected path in revision response")
			return
		}
		if id == openDiff || id == previewDiff || id == compareLocal || id == compareBefore || id == compareBranch {
			resolved.Old = strings.ReplaceAll(resolved.Old, "\r\n", "\n")
			resolved.New = strings.ReplaceAll(resolved.New, "\r\n", "\n")
		}
		switch id {
		case openCode:
			if request.projectFileOpen != nil {
				if _, present := a.projectTree().byPath[file.Path]; resolved.Path != file.Path || !present {
					a.record("Project file action completed · Could not open " + file.Path + " · Project file changed")
					return
				}
			}
			a.openCode("project", resolved)
			if target.focusEditor {
				a.focusProjectTreeFileEditor()
			}
		case previewProjectFile:
			if _, ok := a.projectTree().byPath[file.Path]; resolved.Path != file.Path || !ok {
				a.record("Could not preview file · Project file changed")
				return
			}
			if request.projectPreview.keep {
				a.openCode("project", resolved)
				a.focusProjectTreeFileEditor()
			} else {
				a.openProjectPreviewCode(resolved)
			}
		case openRevision:
			a.openCode("revision:"+source, resolved)
		case openRightSplit:
			previous := a.activeDocument()
			previousID := ""
			if previous != nil {
				previousID = previous.id
			}
			a.openCode("project", resolved)
			r := a.repo()
			a.splitTab(r.tabs[r.active].id, false, false)
			a.activate(previousID)
		case openDiff:
			a.openDiff(source, resolved)
		case compareBranch:
			a.openFileRefDiff(source, target.source, resolved)
			return
		default:
			entry := diffTab(source, resolved)
			r := a.repo()
			if r.preview != nil && r.preview.source == source {
				entry.diff.Layout = r.preview.diff.Layout
			}
			r.preview = &entry
		}
		a.status = fmt.Sprintf("Opened %s", resolved.Path)
	})
}

func (a *Workspace) projectChange(path string) (string, domain.File) {
	repo := a.Model.Active().Repository
	if file, ok := matchFile(repo.Working, path); ok {
		return "working", file
	}
	if file, ok := matchFile(repo.Staged, path); ok {
		return "staged", file
	}
	return "", domain.File{}
}
