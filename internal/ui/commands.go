package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

func (a *Workspace) disabledFor(id commandID, target commandTarget) string {
	repository := a.Model.Active().Repository
	if target.refOID != "" && comparisonRefOID(repository, target.source) != target.refOID {
		return "Reference changed. Reopen the selector to refresh it"
	}
	if id == toggleProjectFolder {
		if target.source != "project" || len(a.projectTree().children[target.file.Path]) == 0 {
			return "Select a Project folder with children"
		}
		return ""
	}
	if (id == compareCurrentBranch || id == missingBranchCommits) && isCurrentComparisonRef(repository, target.source) {
		return "Already on the selected branch"
	}
	if reason := a.stoppedRebaseCommandReason(id, target); reason != "" {
		return reason
	}
	if isLineHistoryCommand(id) {
		return a.lineHistoryDisabled(id, target)
	}
	if isShelfGroupCommand(id) {
		return a.shelfGroupDisabled(id, target)
	}
	if a.shelfGroupDialog != nil && id != selectRepo && id != cancelGitTask {
		return "Close the Shelf group dialog"
	}
	if isInlineBlameCommand(id) {
		return a.inlineDisabled(id)
	}
	if isSquashCommand(id) {
		return a.squashDisabled(id, target)
	}
	if isInteractiveRebaseCommand(id) {
		return a.interactiveRebaseDisabled(id, target)
	}
	if a.interactiveRebase != nil && id != selectRepo && id != cancelGitTask && id != copyHash {
		return "Finish or close Interactive Rebase first"
	}
	if a.squash != nil && id != selectRepo && id != cancelGitTask {
		return "Finish or close Squash first"
	}
	if isHunkLineCommand(id) {
		return a.hunkLineDisabled(id, target)
	}
	if id == keepDraftsClose || id == discardDraftsClose || id == cancelDraftClose {
		return a.draftCloseDisabled(id)
	}
	if isShelfSelectionCommand(id) {
		return a.shelfSelectionDisabled(id, target)
	}
	if id == configureSigning {
		return a.disabledFor(showSettings, target)
	}
	if id == showCommitOptions {
		return a.disabledFor(showSettings, target)
	}
	if id == commitMessageHistory {
		s := a.Model.Active()
		if a.repositoryWrite == s.Repository.Root && s.Repository.Root != "" {
			return "Wait for the current Git operation to finish"
		}
		if !slices.ContainsFunc(s.Repository.History, func(entry domain.Commit) bool { return strings.TrimSpace(commitHistoryMessage(entry)) != "" }) {
			return "No commit messages in loaded history"
		}
		return ""
	}
	if id == confirmCommitWarnings || id == cancelCommitWarnings {
		return a.commitWarningDisabled(id)
	}
	if reason, handled := a.taskDisabled(id, target); handled {
		return reason
	}
	if a.updateWriting != "" && a.updateWriting == a.Model.Active().Repository.Root && id != cancelGitTask && id != selectRepo {
		return "Wait for the branch update to finish"
	}
	if a.patchImport != nil && !isPatchImportCommand(id) && id != cancelGitTask && id != selectRepo {
		return "Finish or close the patch import first"
	}
	if isPatchImportCommand(id) {
		if reason := a.patchImportDisabled(id); reason != "" {
			return reason
		}
		if isPatchSelectionCommand(id) {
			return a.patchSelectionDisabled(id, target)
		}
		return ""
	}
	if a.projectReplaceWriting != "" && a.projectReplaceWriting == a.Model.Active().Repository.Root && id != cancelGitTask && id != selectRepo {
		return "Wait for the project replacement to finish"
	}
	if a.projectFileWriting != "" && a.projectFileWriting == a.Model.Active().Repository.Root && id != cancelGitTask && id != selectRepo {
		return "Wait for the project file operation to finish"
	}
	if isProjectFileCommand(id) {
		return a.projectFileDisabled(id, target)
	}
	if isBranchComparisonCommand(id) && (repository.Root != "" || !isBranchComparisonEntry(id) || isBranchPairEntry(id)) {
		return a.branchComparisonDisabled(id, target)
	}
	if id == compareBranch {
		return a.fileRefComparisonDisabled(target)
	}
	if id == openDemo || id == leaveDemo {
		if a.repositoryWrite != "" || a.repositoryOperation != nil || a.repositoryClone != nil || a.repositoryInit != nil {
			return "Finish the current repository operation"
		}
		return ""
	}
	if a.welcomeActive() && !welcomeCommandAllowed(id) {
		return "Open a repository or explicitly enter Demo Mode"
	}
	if id == selectRepo && !a.canSelectSession(target.index) {
		return "Choose a real repository or explicitly enter Demo Mode"
	}
	if isAdvancedHistoryCommand(id) {
		return a.advancedHistoryDisabled(id, target)
	}
	if a.Model.Active().Repository.Root != "" && isRealShelfCommand(id) {
		return a.realShelfDisabled(id, target)
	}
	if isChangelistCommand(id) {
		return a.changelistDisabled(id, target)
	}
	if isProjectSearchCommand(id) {
		return a.projectSearchDisabled(id)
	}
	if isEditorMetadataCommand(id) {
		return a.editorMetadataDisabled(id, target)
	}
	if id == loadMoreCommits || id == cancelLogLoading {
		return a.commitLogDisabled(id)
	}
	if id == saveCloseSource || id == discardCloseSource || id == confirmReloadSource {
		return a.sourceDecisionDisabled(id)
	}
	if id == reloadProjectFile && a.Model.Active().Repository.Root != "" {
		return a.sourceReloadDisabled(target)
	}
	if id == savePatchFile {
		return a.patchSaveDisabled()
	}
	if (id == copyPatch || id == createPatch) && a.Model.Active().Repository.Root != "" {
		return a.patchExportDisabled(id, target)
	}
	if id == loadMoreFileHistory || id == closeFileHistory || id == openFileHistoryRevision || id == openFileHistoryDiff {
		return a.fileHistoryDisabled(id)
	}
	if isHunkCommand(id) {
		return a.hunkDisabled(id, target)
	}
	if id == saveSourceFile {
		return a.sourceSaveDisabled(target)
	}
	if id == showBlame {
		if a.Model.Active().Repository.Root == "" || a.ReadRepositoryBlame == nil {
			return "Open a local Git repository"
		}
		if target.file.Path == "" || a.blameRevision(target) == "" {
			return "Select a committed file"
		}
		if target.file.Status == "?" {
			return "Untracked files have no committed Blame"
		}
		return ""
	}
	if id == cloneRepo {
		if a.CloneRepository == nil {
			return "Repository cloning is unavailable"
		}
		if a.repositoryWrite != "" || a.repositoryClone != nil || a.repositoryInit != nil || a.repositoryOperation != nil {
			return "Wait for the current repository operation"
		}
		return ""
	}
	if id == cancelGitTask {
		if (a.repositoryWriteCancel == nil || a.repositoryCancelRequested) && a.patchCopyRead == nil && a.background.refresh == nil && a.background.remote == nil && a.activeCancellableTask() == 0 {
			return "No cancellable Git task"
		}
		return ""
	}
	if id == openRecentRepository && (a.ReadRepository == nil || target.source == "") {
		return "Select an available repository"
	}
	switch id {
	case openMergeEditor, previousConflict, nextConflict, applyCurrentBlock, applyIncomingBlock, saveMergeResult, closeMergeEditor:
		return a.mergeEditorDisabled(id, target)
	}
	real := a.Model.Active().Repository.Root != ""
	if !real {
		switch id {
		case dropStash, removeWorktree, openWorktree, startBisect, bisectGood, bisectBad, bisectSkip, resetBisect, showBisectCandidate, createBisectWorktree:
			return "Open a local Git repository"
		}
	}
	if id == openLocalRepository && (a.ReadRepository == nil || a.PickRepositoryDirectory == nil || a.pickingRepository) {
		return "Directory picker is unavailable"
	}
	if id == fileHistory && (!real || target.file.Path == "") {
		return "Select a file in a local Git repository"
	}
	if id == fileHistory && (a.ReadRepositoryFileHistory == nil || a.blameRevision(target) == "" || a.repositoryWrite != "") {
		return "Connect the file history reader and select a committed file"
	}
	if real {
		if reason, handled := a.repositoryCommandDisabled(id, target); handled {
			return reason
		}
	}
	if _, ok := deferredCommands[id]; ok {
		if id == updateBranch && (strings.HasPrefix(target.source, "origin/") || strings.HasPrefix(target.source, "refs/tags/")) {
			return "Select a local tracking branch"
		}
		return "Available in a later Git phase"
	}
	switch id {
	case unshelve, restoreShelf, renameShelf, deleteShelf:
		return a.shelfDisabled(id, target)
	case previewProjectFile:
		return a.projectPreviewDisabled(target)
	case copyProjectAbsolutePath, copyProjectRelativePath, copyProjectFileName:
		_, reason := projectPathText(id, target, repository)
		return reason
	case previewDiff, openDiff, openCode, compareLocal, compareBefore, openRevision, copyPath, openRightSplit, previewFileCommit, locateChange:
		if target.file.Path == "" {
			return "Select a file"
		}
	case stageChanges:
		if target.file.Status == "I" {
			return "Ignored mock files cannot be staged"
		}
	case branchDiff, compareCurrentBranch, missingBranchCommits:
		if _, ok := branchTip(a.Model.Active().Repository.History, target.source); !ok {
			return "No mock revision for this branch"
		}
	case historyToRevision:
		if target.file.Path == "" {
			return "Select a historical file"
		}
	case fetch, pull, push:
		return "Available when Git operations are enabled"
	case commitMock:
		if strings.TrimSpace(a.Model.Active().Message) == "" {
			return "Enter a commit message"
		}
		if len(a.Model.Active().Repository.Staged) == 0 {
			return "No staged changes"
		}
	case closeTab, closeOthers, closeAllTabs, closeUnmodified, closeLeft, closeRight, closeReadOnly,
		pinTab, keepProjectPreview, reopenTab, splitRight, splitDown, moveRight, moveDown:
		return a.tabDisabled(id, target)
	}
	return ""
}

func (a *Workspace) run(id commandID, target commandTarget) {
	if isLineHistoryCommand(id) {
		if a.disabledFor(id, target) == "" {
			a.runLineHistory(id, target)
		}
		return
	}
	if isShelfGroupCommand(id) {
		if a.disabledFor(id, target) == "" {
			a.runShelfGroup(id, target)
		}
		return
	}
	if isInlineBlameCommand(id) {
		if a.disabledFor(id, target) == "" {
			a.runInlineBlame(id)
		}
		return
	}
	if a.disabledFor(id, target) != "" {
		return
	}
	if target.refOID != "" {
		a.refPicker = nil
	}
	if isSquashCommand(id) {
		if rewriteEntryCommand(id) {
			a.openCommitRewrite(id, target)
		} else {
			a.runSquash(id)
		}
		return
	}
	if isInteractiveRebaseCommand(id) {
		a.runInteractiveRebase(id, target)
		return
	}
	if isHunkLineCommand(id) {
		a.runHunkLine(id, target)
		return
	}
	if id == keepDraftsClose || id == discardDraftsClose || id == cancelDraftClose {
		a.runDraftClose(id)
		return
	}
	if isShelfSelectionCommand(id) {
		a.runShelfSelection(id, target)
		return
	}
	if isPatchSelectionCommand(id) {
		a.runPatchSelection(id, target)
		return
	}
	if id == configureSigning {
		a.configureSigningSettings()
		return
	}
	if id == confirmCommitWarnings || id == cancelCommitWarnings {
		a.runCommitWarning(id)
		return
	}
	if a.taskCommand(id, target) {
		return
	}
	switch id {
	case importPatch:
		a.choosePatchSource()
		return
	case browseImportedPatch:
		a.browsePatchImport()
		return
	case toggleImportedDiff:
		if a.patchImport != nil {
			a.patchImport.showDiff = !a.patchImport.showDiff
		}
		return
	case resolveImportedPatchConflicts:
		a.resolvePatchImportConflicts()
		return
	case previewImportedPatch:
		a.previewPatchImport()
		return
	case applyImportedPatch:
		a.applyPatchImport()
		return
	}
	if isProjectFileCommand(id) {
		a.runProjectFile(id, target)
		return
	}
	if isBranchComparisonCommand(id) && (a.Model.Active().Repository.Root != "" || !isBranchComparisonEntry(id)) {
		a.runBranchComparison(id, target)
		return
	}
	if id == compareBranch {
		a.runFileRefComparison(target)
		return
	}
	if id == openDemo {
		a.enterDemo()
		return
	}
	if id == leaveDemo {
		a.exitDemo()
		return
	}
	if isAdvancedHistoryCommand(id) {
		a.runAdvancedHistory(id, target)
		return
	}
	if a.Model.Active().Repository.Root != "" && isRealShelfCommand(id) {
		a.runRealShelf(id, target)
		return
	}
	if isChangelistCommand(id) {
		a.runChangelist(id, target)
		return
	}
	if isProjectSearchCommand(id) {
		a.runProjectSearch(id)
		return
	}
	if isEditorMetadataCommand(id) {
		a.runEditorMetadata(id, target)
		return
	}
	switch id {
	case saveCloseSource, discardCloseSource, confirmReloadSource:
		a.runSourceDecision(id)
		return
	case loadMoreCommits:
		a.loadMoreCommits()
		return
	case cancelLogLoading:
		stopRead(&a.logRead)
		return
	case reloadProjectFile:
		a.requestSourceReload(target)
		return
	case openMergeEditor:
		if _, ok := findMergeConflict(a.Model.Active().Repository, target.file.Path); ok {
			a.Model.Active().Working = target.file.Path
			a.repo().commitSource = "working"
			a.repo().locateSelected = true
		}
		a.loadMergeEditor(target.file.Path)
		return
	case previousConflict, nextConflict, applyCurrentBlock, applyIncomingBlock, saveMergeResult, closeMergeEditor:
		a.runMergeEditor(id)
		return
	case previewProjectFile:
		a.openProjectTreePreview(target)
		return
	case openCode:
		if target.focusEditor && target.projectFileOpen == nil && a.activateProjectTreeFile(target, true) {
			return
		}
	}
	if a.Model.Active().Repository.Root != "" && a.runRepositoryCommand(id, target) {
		return
	}
	switch id {
	case savePatchFile:
		a.choosePatchDestination()
		return
	case loadMoreFileHistory, closeFileHistory, openFileHistoryRevision, openFileHistoryDiff:
		a.runFileHistory(id)
		return
	case saveSourceFile:
		a.saveSource(target)
		return
	case stageHunk, unstageHunk, discardHunk:
		a.openHunkDialog(id, target)
		return
	case cloneRepo:
		a.repositoryClone = &repositoryCloneDialog{open: true}
		return
	case cancelGitTask:
		if id := a.activeCancellableTask(); id != 0 {
			a.Tasks.Cancel(id)
			a.status = "Cancellation requested · waiting for operation and refresh"
			return
		}
		if a.repositoryWriteCancel == nil {
			if a.background.refresh != nil || a.background.remote != nil {
				a.stopBackgroundTasks()
				a.background.nextRemote = time.Now().Add(5 * time.Minute)
				a.background.message = "Background task cancellation requested"
				return
			}
			stopRead(&a.patchCopyRead)
			a.status = "Patch copy canceled"
			return
		}
		a.repositoryCancelRequested = true
		a.repositoryWriteCancel()
		a.status = "Cancellation requested · waiting for Git and refresh"
		return
	case openRecentRepository:
		a.loadRepository(target.source, false)
		return
	case newScratch:
		r := a.repo()
		r.projectScratch++
		a.openCode("scratch", domain.File{Path: fmt.Sprintf(".scratch/scratch-%d.txt", r.projectScratch)})
	case unshelve:
		a.repo().shelfApply = &target
	case renameShelf:
		a.repo().shelfRename = &target
		a.repo().shelfName = a.Model.Active().Repository.Shelf[target.index].Title
	case deleteShelf, restoreShelf:
		entry := &a.Model.Active().Repository.Shelf[target.index]
		entry.Deleted = id == deleteShelf
		a.repo().shelfIndex = -1
		a.record(commandLabel(id) + " · " + entry.Title)
	case clearConsole:
		a.repo().console = nil
	case expandHistorical, collapseHistorical:
		a.repo().files.resetOpen(id == expandHistorical)
	case expandBranchFolders, collapseBranchFolders:
		a.repo().branchOutline().resetOpen(id == expandBranchFolders)
	case showChangesToParents:
		a.repo().hideChangesToParents = !a.repo().hideChangesToParents
		*a.mainLogHistorical() = ""
		a.repo().fileIndex = -1
	case clearLogFilters:
		r := a.repo()
		r.logExcludeRef = ""
		r.logHideRoot = false
		r.logQuery, r.logHistoryPath = "", ""
		r.logBranches, r.logUsers, r.logPaths = nil, nil, nil
		r.logDate = logDateRange{}
		textChanged := r.logText.filter.Text != ""
		a.applyLogText(false)
		if !textChanged {
			a.restartLogTextQuery()
		}
	case groupDirectory, groupRepository, groupModule:
		a.repo().commitGroup = id
	case showIgnored:
		r := a.repo()
		r.showIgnored = !r.showIgnored
		s := a.Model.Active()
		if !r.showIgnored && s.Working == ".idea/workspace.xml" {
			s.Working = ""
			r.workingChosen.Remove(".idea/workspace.xml")
		}
	case locateChange:
		a.repo().locateSelected = true
	case expandChanges, collapseChanges:
		r := a.repo()
		r.working.resetOpen(id == expandChanges)
		r.staged.resetOpen(id == expandChanges)
	case previewDiff:
		entry := diffTab(target.source, target.file)
		a.repo().preview = &entry
	case closePreview:
		if a.repositoryFileRead != nil {
			a.status = "File preview canceled"
		}
		stopRead(&a.repositoryFileRead)
		r := a.repo()
		r.preview = nil
		r.emptyEditorFocus = len(r.tabs) == 0
	case previewFileCommit:
		a.record("Mock commit preview for " + target.file.Path)
	case refreshChanges:
		a.record("Refreshed mock changes")
	case openRightSplit:
		r := a.repo()
		previous := ""
		if len(r.tabs) != 0 {
			previous = r.tabs[r.active].id
		}
		if !a.activate(target.tabID) {
			a.run(openCode, target)
		} else {
			r.preview = nil
		}
		a.splitTab(r.tabs[r.active].id, false, false)
		a.activate(previous)
	case compareLocal, compareBefore:
		file := target.file
		file.Old = file.New
		if id == compareBefore {
			file.Old = target.file.Old
		}
		file.New = a.localFile(file).New
		a.run(previewDiff, commandTarget{source: "local vs " + target.source, file: file})
	case branchDiff:
		revision, _ := branchTip(a.Model.Active().Repository.History, target.source)
		if len(revision.Files) > 0 {
			a.run(compareLocal, commandTarget{source: displayBranch(target.source), file: revision.Files[0]})
		}
	case compareCurrentBranch:
		repo := a.Model.Active().Repository
		left, _ := branchTip(repo.History, target.source)
		right, ok := branchTip(repo.History, repo.CurrentBranch)
		if !ok || len(left.Files) == 0 {
			return
		}
		file := left.Files[0]
		file.Old = file.New
		file.New = ""
		if other, ok := matchFile(right.Files, file.Path); ok {
			file.New = other.New
		}
		a.run(previewDiff, commandTarget{source: displayBranch(target.source) + " vs " + repo.CurrentBranch, file: file})
	case missingBranchCommits, historyToRevision, fileHistory:
		a.run(clearLogFilters, commandTarget{})
		r := a.repo()
		if id != fileHistory {
			r.logBranches = []string{target.source}
		}
		if id == missingBranchCommits {
			r.logExcludeRef = a.Model.Active().Repository.CurrentBranch
		} else if a.Model.Active().Repository.Root != "" {
			r.logHistoryPath = target.file.Path
		} else {
			r.logPaths = []string{target.file.Path}
		}
		if a.Model.Active().Repository.Root != "" {
			a.restartLogTextQuery()
		}
		a.run(showLog, commandTarget{})
	case openRevision:
		a.openCode("revision:"+target.source, target.file)
	case copyProjectAbsolutePath, copyProjectRelativePath, copyProjectFileName:
		value, _ := projectPathText(id, target, a.Model.Active().Repository)
		a.queueClipboard(value, "")
	case copyPath, copyHash:
		value := target.file.Path
		if id == copyHash {
			value = target.source
		}
		a.queueClipboard(value, "")
	case goParent, goChild:
		if !a.searchingMainLog() {
			a.run(clearLogFilters, commandTarget{})
		}
		r := a.repo()
		a.run(selectCommit, target)
		r.logScroll = true
	case openShelf, openProject, showCommit:
		a.repo().toolPage = commandLabel(id)
		a.Layout.HideCommit = false
	case toggleConsole, showLog:
		a.tasksOpen = false
		a.repo().consoleOpen = id == toggleConsole
		a.Layout.HideGit = false
	case focusLogText, goToLogRef:
		a.run(showLog, commandTarget{})
		r := a.repo()
		if id == focusLogText {
			r.logSearchFocus = true
		} else {
			open := !r.logText.goToOpen
			r.logText.goToText, r.logText.goToError = "", ""
			a.closeLogFilterPopups()
			r.logText.goToOpen = open
		}
	case focusBranchSearch:
		a.run(showLog, commandTarget{})
		a.Layout.HideBranches = false
		a.repo().branchSearchFocus = true
	case showSettings:
		a.openSettings()
	case showCommitOptions:
		a.openSettings()
		a.settings.page = "Commit"
	case refreshLog:
		a.Model.Active().HistoryState = application.HistoryReady
		a.record("Refreshed mock history")
	case showSearch:
		a.openSearch(searchAll)
	case showSearchActions:
		a.openSearch(searchActions)
	case toggleMainMenu:
		a.mainMenuExpanded = !a.mainMenuExpanded
		if a.refPicker != nil && a.refPicker.file == "" {
			a.refPicker = nil
		}
	case manageRemotes:
		a.openRemotes()
	case initializeRepository:
		a.openRepositoryInit()
	case openLocalRepository:
		if a.ReadRepository != nil && a.PickRepositoryDirectory != nil {
			a.chooseRepository()
		}
	case openRemoteRepository:
		a.browserURL = target.source
	case copyRemoteRepository:
		a.queueClipboard(target.source, "")
	case goToFile:
		a.openSearch(searchFiles)
	case showRecentFiles:
		a.openSearch(searchRecent)
	case focusProject:
		a.run(openProject, commandTarget{})
		a.repo().projectFocus = true
	case toggleProjectFolder:
		open := &a.repo().project.Open
		if open.Has(target.file.Path) {
			open.Remove(target.file.Path)
		} else {
			open.Add(target.file.Path)
		}
	case toggleProjectCompact:
		a.repo().toggleProjectCompaction(a.projectTree())
	case toggleBranches:
		a.Layout.HideBranches = !a.Layout.HideBranches
	case toggleDetails:
		a.Layout.HideDetails = !a.Layout.HideDetails
	case restoreLayout:
		defaults := application.DefaultLayout()
		a.Layout.Top, a.Layout.Commit, a.Layout.Branches, a.Layout.Log, a.Layout.Files = defaults.Top, defaults.Commit, defaults.Branches, defaults.Log, defaults.Files
		a.Layout.HideCommit, a.Layout.HideGit, a.Layout.HideBranches, a.Layout.HideDetails = false, false, false, false
		a.repo().toolPage, a.repo().consoleOpen = "", false
		a.tasksOpen = false
		a.record("Default layout restored")
	case showLoading:
		a.Model.Active().HistoryState = application.HistoryLoading
	case showError:
		a.Model.Active().HistoryState = application.HistoryError
	case retryHistory:
		a.Model.Active().HistoryState = application.HistoryReady
	case switchRepo:
		for step := 1; step <= len(a.Model.Sessions); step++ {
			index := (a.Model.Index + step) % len(a.Model.Sessions)
			if a.canSelectSession(index) {
				a.run(selectRepo, commandTarget{index: index})
				break
			}
		}
	case selectRepo:
		if s := a.repositoryOperation; s != nil {
			stopRead(&s.shelfHunkRead)
		}
		a.selectRepository(target.index)
	case selectBranch:
		a.Model.Active().Branch = target.source
		a.status = "Selected branch " + target.source
	case selectCommit:
		a.selectMainLogCommit(target.index)
	case toggleGit:
		a.Layout.HideGit = !a.Layout.HideGit
	case toggleCommit:
		a.Layout.HideCommit = !a.Layout.HideCommit
	case toggleTheme:
		a.Layout.Dark = !a.darkTheme()
		a.Layout.Appearance.FollowSystem = false
	case closeTab:
		a.requestCloseSource(target)
	case closeOthers, closeAllTabs, closeUnmodified, closeLeft, closeRight, closeReadOnly:
		a.closeTabs(id, target)
	case pinTab:
		if target.preview {
			target.tabID = a.promotePreview()
		}
		r := a.repo()
		entry := &r.tabs[r.tabIndex(target.tabID)]
		entry.projectPreview = false
		entry.pinned = !entry.pinned
	case keepProjectPreview:
		a.keepProjectPreview(target)
	case reopenTab:
		a.reopenClosedTab()
	case splitRight, splitDown, moveRight, moveDown:
		if target.preview {
			target.tabID = a.promotePreview()
		}
		a.splitTab(target.tabID, id == splitDown || id == moveDown, id == moveRight || id == moveDown)
	case closeSplit:
		a.repo().split = nil
	case openBranches:
		a.Layout.HideBranches = false
		a.run(showLog, commandTarget{})
	case openDiff:
		a.openDiff(target.source, target.file)
	case openCode:
		if target.source != "working" && target.source != "staged" && target.source != "project" {
			if local, ok := matchFile(projectFiles(a.Model.Active().Repository), target.file.Path); ok {
				a.openCode("project", local)
				return
			}
		}
		a.openCode(target.source, target.file)
		if target.focusEditor {
			a.focusProjectTreeFileEditor()
		}
	case stageChanges, unstageChanges:
		a.moveChanges(id == stageChanges, target.file.Path, target.source != "editor")
	case commitMock:
		a.previewCommit()
	}
}

func (a *Workspace) previewCommit() {
	session := a.Model.Active()
	prefs := a.Layout.VersionControl.Commit
	if warning := prefs.Inspect(session.Message); warning != "" {
		a.record("Mock commit inspection: " + warning)
		return
	}
	if prefs.CheckTODO {
		for _, file := range session.Repository.Staged {
			if strings.Contains(file.New, "TODO") && !strings.Contains(file.Old, "TODO") {
				a.record("Mock commit inspection: TODO in " + file.Path)
				return
			}
		}
	}
	a.record("Mock commit preview ready • staged changes preserved")
	if prefs.ClearMessage {
		session.Message = ""
	}
}

func (a *Workspace) button(c *ui.Context, id commandID, label string) {
	reason := a.disabledFor(id, commandTarget{})
	tip := commandLabel(id)
	if reason != "" {
		tip = reason
	}
	accessLabel := commandLabel(id)
	if id == continueSequence || id == abortSequence {
		accessLabel = label
		tip = label
		if reason != "" {
			tip = reason
		}
	}
	ui.Button(c.Key(string(id)), label).Height(controlHeight).Label(accessLabel).Disabled(reason != "").Tooltip(tip).OnClick(func() {
		a.run(id, commandTarget{})
	})
}

func (a *Workspace) menu(m *ui.Menu, id commandID, target commandTarget) {
	a.menuNamed(m, id, target, commandLabel(id), "")
}

func (a *Workspace) record(message string) {
	a.status = message
	a.repo().addConsole(message)
}

func (r *repoView) addConsole(message string) {
	r.console = append(r.console, message)
	if len(r.console) > 50 {
		r.console = r.console[len(r.console)-50:]
	}
}

func (a *Workspace) localFile(f domain.File) domain.File {
	for _, file := range projectFiles(a.Model.Active().Repository) {
		if file.Path == f.Path {
			return file
		}
	}
	return f
}

func (a *Workspace) moveChanges(stage bool, path string, allowSelection bool) {
	r, s := a.repo(), a.Model.Active()
	chosen, index, selected := &r.stagedChosen, &r.stagedIndex, &s.Staged
	if stage {
		chosen, index, selected = &r.workingChosen, &r.workingIndex, &s.Working
	}
	useSelection := allowSelection && chosen.Has(path)
	count := s.MoveChanges(stage, func(candidate string) bool {
		if useSelection {
			return chosen.Has(candidate)
		}
		return candidate == path
	})
	chosen.Clear()
	*index, *selected = -1, ""
	verb := "unstaged"
	if stage {
		verb = "staged"
	}
	a.record(fmt.Sprintf("Mock %s %d file(s)", verb, count))
}
