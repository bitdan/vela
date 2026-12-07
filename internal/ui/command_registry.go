package ui

import (
	"github.com/egoist/mygo/ui/editor"
	"vela/internal/domain"
)

type commandID string

const (
	cancelGitTask      commandID = "workspace.cancel-git-task"
	selectRepo         commandID = "workspace.select-repository"
	selectBranch       commandID = "mock.inspect-branch"
	selectCommit       commandID = "mock.inspect-commit"
	showSearch         commandID = "workspace.search-everywhere"
	showSearchActions  commandID = "workspace.search-actions"
	goToFile           commandID = "workspace.go-to-file"
	showRecentFiles    commandID = "workspace.recent-files"
	focusProject       commandID = "workspace.focus-project"
	toggleMainMenu     commandID = "workspace.toggle-main-menu"
	toggleBranches     commandID = "workspace.toggle-branches"
	toggleDetails      commandID = "workspace.toggle-details"
	restoreLayout      commandID = "workspace.restore-default-layout"
	showLoading        commandID = "mock.history-loading"
	showError          commandID = "mock.history-error"
	retryHistory       commandID = "mock.history-retry"
	switchRepo         commandID = "workspace.switch-repository"
	toggleGit          commandID = "workspace.toggle-git"
	toggleCommit       commandID = "workspace.toggle-commit"
	toggleTheme        commandID = "workspace.toggle-theme"
	closeTab           commandID = "editor.close-tab"
	openDiff           commandID = "editor.open-diff"
	openCode           commandID = "editor.open-code"
	fetch              commandID = "git.fetch"
	pull               commandID = "git.pull"
	push               commandID = "git.push"
	stageChanges       commandID = "git.stage-changes"
	unstageChanges     commandID = "git.unstage-changes"
	commitMock         commandID = "mock.commit-preview"
	commitRepository   commandID = "git.commit"
	commitAndPush      commandID = "git.commit-and-push"
	continueMerge      commandID = "git.continue-merge"
	abortMerge         commandID = "git.abort-merge"
	continueRebase     commandID = "git.continue-rebase"
	skipRebase         commandID = "git.skip-rebase"
	abortRebase        commandID = "git.abort-rebase"
	continueSequence   commandID = "git.continue-sequence"
	skipSequence       commandID = "git.skip-sequence"
	abortSequence      commandID = "git.abort-sequence"
	acceptCurrent      commandID = "git.accept-current"
	acceptIncoming     commandID = "git.accept-incoming"
	markResolved       commandID = "git.mark-resolved"
	openMergeEditor    commandID = "merge.open-editor"
	previousConflict   commandID = "merge.previous-conflict"
	nextConflict       commandID = "merge.next-conflict"
	applyCurrentBlock  commandID = "merge.apply-current-block"
	applyIncomingBlock commandID = "merge.apply-incoming-block"
	saveMergeResult    commandID = "merge.save-result"
	closeMergeEditor   commandID = "merge.close-editor"

	toggleProjectFolder  commandID = "project.toggle-folder"
	toggleProjectCompact commandID = "project.toggle-compact-middle-packages"
)

type commandTarget struct {
	taskID            uint64
	shelfID, shelfOID string
	remote            domain.Remote
	index             int
	tabID             string
	preview           bool
	source            string
	refOID            string
	comparisonSource  string
	branchPair        branchPair
	file              domain.File
	editorState       *editor.State
	annotation        *editorAnnotation
	focusEditor       bool
	projectFileOpen   *projectFileNavigation

	projectMoveDirectory string
}

var commands = map[commandID]string{
	previewProjectFile: "Preview Project File", keepProjectPreview: "Keep Tab Open",
	commandProjectCopyTo: "Copy…", commandProjectMoveTo: "Move…",
	newShelfGroup: "New Shelf Group…", renameShelfGroup: "Rename Shelf Group…", deleteShelfGroup: "Delete Shelf Group…", moveShelfGroup: "Move Shelf to Group", filterShelfGroup: "Filter Shelf Group", applyShelfGroup: "Apply Shelf Group", cancelShelfGroup: "Cancel Shelf Group",
	showBlame: "Annotate with Git Blame", closeAnnotations: "Close Annotations", annotationDetails: "Show Annotation Commit Details",
	toggleInlineBlame: "Show Git Blame Inline", inlineCommitDetails: "Line Commit Details", closeInlineDetails: "Close Line Commit Details",
	closeLineHistory: "Close Line History", moreLineHistory: "Load More Line History", selectLineHistory: "Inspect Line History Commit", nextLineHistoryHunk: "Next Range Hunk", previousLineHistoryHunk: "Previous Range Hunk",
	confirmHistoryRewrite: "Apply History Rewrite", cancelHistoryRewrite: "Cancel History Rewrite", refreshHistoryRewrite: "Preview History Rewrite",
	squashCommit: "Squash Selected Commits…", confirmSquash: "Squash Commits", cancelSquash: "Cancel Squash", refreshSquash: "Preview Squash",
	rebaseFrom:     "Interactively Rebase Selected Commits…",
	clearHunkLines: "Clear Changed Lines", selectAllHunkLines: "Select All Changed Lines",
	toggleHunkLineMode: "Choose Individual Changed Lines", toggleHunkLine: "Toggle Changed Git Line", applyHunkSelection: "Apply Git Hunk Selection",
	keepDraftsClose: "Keep Drafts and Close", discardDraftsClose: "Discard and Close", cancelDraftClose: "Cancel",
	previewShelfHunks: "Choose Shelf Hunks", toggleShelfHunk: "Toggle Shelf Hunk", wholeShelfFile: "Restore Whole Shelved File",
	applyComparisonFilters: "Apply Comparison Filters", clearComparisonFilters: "Clear Comparison Filters",
	compareBranches: "Compare Branches", showBranchFilesDiff: "Show Files Diff",
	toggleShelfFile: "Toggle Unshelve File", selectShelfAll: "Select All Unshelve Files", clearShelfSelection: "Clear Unshelve File Selection",
	toggleImportedFile: "Toggle Imported Patch File", toggleImportedHunk: "Toggle Imported Patch Hunk", selectImportedAll: "Select All Imported Hunks", clearImportedSelection: "Clear Imported Hunk Selection", toggleImportedReverse: "Reverse Imported Patch", toggleImportedThreeWay: "Apply with 3-way merge",
	browseImportedPatch: "Browse…", toggleImportedDiff: "Show Imported Patch Diff", resolveImportedPatchConflicts: "Resolve in Changes",
	configureSigning:     "Configure GPG Key…",
	commitMessageHistory: "Commit Message History", showCommitOptions: "Show Commit Options",
	confirmCommitWarnings: "Commit Anyway", cancelCommitWarnings: "Cancel Commit Warnings",
	showTasks: "Task Center", cancelSelectedTask: "Cancel Selected Task", clearTaskHistory: "Clear Completed Tasks",
	importPatch: "Import Patch…", previewImportedPatch: "Preview Imported Patch", applyImportedPatch: "Apply Imported Patch",
	replaceInProject: "Replace in Files…", applyProjectReplace: "Replace Previewed Matches",
	closeBranchComparison: "Close Branch Comparison", reloadBranchComparison: "Reload Branch Comparison", loadMoreComparisonCommits: "Load More Missing Commits", cancelBranchComparison: "Cancel Branch Comparison", openComparisonEntry: "Open Branch Comparison Diff", browseComparisonCommit: "Browse Missing Commit", selectComparisonCommit: "Select Comparison Commit", comparisonParent: "Compare Commit Parent",
	openDemo: "Open Demo Workspace", leaveDemo: "Leave Demo Workspace",
	checkoutRevision: "Checkout Revision", showRepositoryRevision: "Show Repository at Revision",
	getRevision: "Get from Revision", cherryPickChanges: "Cherry-Pick Selected Changes", revertChanges: "Revert Selected Changes",
	openRevisionEntry: "Open Historical Entry", restoreRevisionEntry: "Restore Historical File", revisionParent: "Parent Historical Directory", reloadRevisionTree: "Reload Historical Directory", closeRevisionTree: "Close Historical Repository",
	purgeShelf: "Delete Shelf Permanently…", previewShelfIndex: "Show Shelved Index Diff",
	newChangelist: "New Changelist…", editChangelist: "Edit Changelist…", moveChangelist: "Move to Another Changelist…", setActiveChangelist: "Set Active Changelist", removeChangelist: "Remove Changelist…", applyChangelist: "Apply Changelist", cancelChangelist: "Cancel Changelist", filterChangelist: "Filter Working Changelist",
	findInProject: "Find in Files…", startProjectSearch: "Find Project Text", cancelProjectSearch: "Cancel Project Search", openProjectSearchResult: "Open Search Result", closeProjectSearch: "Close Find in Files",
	toggleBookmark: "Toggle Line Bookmark", nextBookmark: "Next Bookmark", previousBookmark: "Previous Bookmark", clearBookmarks: "Clear Bookmarks", goBookmark: "Go to Bookmark",
	fileType: "Override File Type", applyFileType: "Apply File Type", cancelFileType: "Cancel File Type",
	toggleMarkdownPreview: "Toggle Markdown Live Preview",
	loadMoreCommits:       "Load More Commits", cancelLogLoading: "Cancel Log Loading",
	saveCloseSource: "Save and Close Source", discardCloseSource: "Discard and Close Source", confirmReloadSource: "Reload Source File",
	savePatchFile:       "Save Patch File",
	loadMoreFileHistory: "Load More File History", closeFileHistory: "Close File History", openFileHistoryRevision: "Open Historical Version", openFileHistoryDiff: "Show Historical Diff",
	stageHunk: "Stage Hunk…", unstageHunk: "Unstage Hunk…", discardHunk: "Discard Hunk…",
	restoreLayout:        "Restore Default Layout",
	createBisectWorktree: "Create Candidate Worktree…",
	startBisect:          "Start Bisect…", bisectGood: "Mark Good", bisectBad: "Mark Bad", bisectSkip: "Skip Candidate", resetBisect: "End Bisect…", showBisectCandidate: "Show Candidate in Log",
	dropStash: "Drop Stash…", removeWorktree: "Remove Worktree…", openWorktree: "Open Worktree",
	selectBranch: "Inspect Branch", selectCommit: "Inspect Commit",
	focusLogText: "Focus Log Text Filter", goToLogRef: "Go To Hash/Branch/Tag",
	focusBranchSearch: "Search Branches",
	showSearch:        "Search Everywhere", showSearchActions: "Search Actions", toggleBranches: "Toggle Branches", toggleDetails: "Toggle Commit Details",
	goToFile: "Go to File", showRecentFiles: "Recent Files", focusProject: "Project Navigation",
	toggleProjectFolder:  "Toggle Project Folder",
	toggleProjectCompact: "Compact Middle Packages",
	toggleMainMenu:       "Main menu",
	expandBranchFolders:  "Expand Branch Folders", collapseBranchFolders: "Collapse Branch Folders",
	showLoading: "Show mock loading", showError: "Show mock error", retryHistory: "Retry history",
	switchRepo: "Switch repository", toggleGit: "Toggle Git", toggleCommit: "Toggle Commit",
	toggleTheme: "Switch theme", closeTab: "Close active tab", openDiff: "Show Diff in a New Tab",
	openCode: "Open in Editor", fetch: "Fetch", pull: "Pull", push: "Push", commitMock: "Preview Commit", commitRepository: "Commit",
	commitAndPush: "Commit and Push…", stageChanges: "Stage Changes", unstageChanges: "Unstage Changes",
	continueMerge: "Continue Merge", abortMerge: "Abort Merge", acceptCurrent: "Accept Current", acceptIncoming: "Accept Incoming", markResolved: "Mark Resolved",
	continueRebase: "Continue Rebase", skipRebase: "Skip Commit", abortRebase: "Abort Rebase",
	splitRebaseCommit:        "Split Commit",
	confirmInteractiveRebase: "Start Rebasing", cancelInteractiveRebase: "Cancel Rebase", refreshInteractiveRebase: "Refresh Rebase Preview",
	moveRebaseUp: "Move Rebase Commit Up", moveRebaseDown: "Move Rebase Commit Down", resetRebasePlan: "Reset Rebase Plan",
	rebasePick: "Pick", rebaseEdit: "Stop to Edit", rebaseReword: "Reword", rebaseSquash: "Squash", rebaseFixup: "Fixup", rebaseDrop: "Drop",
	continueSequence: "Continue Operation", skipSequence: "Skip Current Commit", abortSequence: "Abort Operation",
	openMergeEditor: "Resolve in Merge Editor", previousConflict: "Previous Conflict", nextConflict: "Next Conflict",
	applyCurrentBlock: "Apply Current Block", applyIncomingBlock: "Apply Incoming Block", saveMergeResult: "Apply Changes",
	closeMergeEditor: "Close Merge Editor",
}
