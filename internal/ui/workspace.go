package ui

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vela/internal/application"
	"vela/internal/branding"
	"vela/internal/domain"
	velaruntime "vela/internal/runtime"
)

var projectIcon = func() *ui.Bitmap {
	icon, err := ui.DecodeBitmap([]byte(branding.IconPNG))
	if err != nil {
		panic(fmt.Errorf("decode embedded vela icon: %w", err))
	}
	return icon
}()

type tab struct {
	id, title, path, context, source string
	code                             *editor.State
	diff                             *editor.DiffState
	diffView                         *fileDiffViewState
	file                             domain.File
	pinned                           bool
	projectPreview                   bool
	projectPreviewVersion            uint64
	markdownRendered                 bool
	document                         *editorDocument
	comparison                       *branchComparisonDialog
}

type repoView struct {
	shelfGroups                                       application.ShelfGrouping
	logChosen                                         ui.Selection[string]
	historicalChosen                                  ui.Selection[string]
	historicalSelectionRevision                       string
	changelistFilter                                  string
	pendingTabs                                       []application.TabSnapshot
	pendingActiveTab                                  string
	tabs                                              []tab
	closed                                            []tab
	split                                             *tab
	splitVertical, splitMoved                         bool
	splitSize                                         float32
	preview                                           *tab
	mergeDrafts                                       map[string]*mergeEditorState
	mergeActive                                       string
	console                                           []string
	consoleOpen                                       bool
	toolPage                                          string
	project                                           ui.OutlineState[string]
	projectTree                                       projectTreeData
	shelf                                             ui.ListState
	projectIndex, shelfIndex                          int
	projectReady, projectShowPaths, projectCompact    bool
	projectLocate                                     string
	projectNavigation                                 uint64
	projectFocus, projectPointerDown                  bool
	projectPointerDragged                             bool
	projectPointerItem                                string
	emptyEditorFocus                                  bool
	projectScratch                                    int
	shelfExpanded                                     map[int]bool
	shelfRename, shelfApply                           *commandTarget
	shelfName                                         string
	hideDeletedShelf                                  bool
	children                                          [][]int
	graphRows                                         []graphRow
	graphWidth                                        float32
	logScroll                                         bool
	logBranches                                       []string
	logUsers                                          []domain.CommitLogUser
	logPaths                                          []string
	logHistoryPath                                    string
	logDate                                           logDateRange
	datePicker                                        logDatePicker
	logSearchFocus, logHideRoot                       bool
	logFilterMenu                                     *logFilterMenuState
	logFilterEditor                                   *logFilterEditorState
	logPathChooser                                    *logPathChooserState
	logFavorites                                      map[string]bool
	recentCheckouts                                   []string
	logRecentBranches                                 [][]string
	logRecentUsers                                    [][]domain.CommitLogUser
	logRecentPaths                                    [][]string
	logFilterData                                     domain.CommitLogFilterData
	logFilterDataLoaded                               bool
	logFilterDataMessage                              string
	logFilterDataRead                                 *readRequest
	logTopo, logFirstParent, logNoMerges              bool
	logView                                           logViewOptions
	logFilePaths                                      []string
	logFirstParentRows                                []bool
	hideChangesToParents                              bool
	logExcludeRef                                     string
	historyGroup                                      commandID
	historyHideDetails, historyPreview                bool
	detailsBranches                                   commitBranchDetails
	logRefs                                           []string
	active                                            int
	working, staged, branches, branchResults, files   folderOutline
	log                                               ui.ListState
	commitSource                                      string
	commitGroup                                       commandID
	showIgnored, locateSelected                       bool
	workingChosen, stagedChosen                       ui.Selection[string]
	workingIndex, stagedIndex, branchIndex, fileIndex int
	logQuery, branchQuery                             string
	logText                                           mainLogTextSearch
	branchSearchFocus                                 bool
	branchResultIndex                                 int
	branchSelection, branchResultSelection            branchTreeSelection
	filteredLog                                       []int
	lastQuery                                         string
	logError                                          string
}

type Workspace struct {
	interactiveRebase               *interactiveRebaseDialog
	squash                          *squashDialog
	PreviewRepositorySquash         func(context.Context, domain.Repository, []string, func(domain.SquashPreview, error))
	PreviewCommitRewrite            func(context.Context, domain.Repository, domain.RepositoryOperationKind, []string, func(domain.CommitRewritePreview, error))
	Tasks                           velaruntime.Tasks
	tasksOpen                       bool
	taskList                        ui.ListState
	taskSelected                    int
	taskSelection                   velaruntime.TaskID
	taskSplit                       float32
	updateWriting                   string
	UpdateRepository                func(context.Context, domain.Repository, domain.RepositoryOperation, func(domain.Repository, domain.UpdateResult, error, error))
	background                      backgroundState
	backgroundInFlight              int
	WatchRepository                 func(domain.Repository)
	RefreshRepository               func(context.Context, domain.Repository, func(domain.Repository, error))
	CheckRepositoryRemote           func(context.Context, domain.Repository, application.BackgroundRemotePolicy, func(application.BackgroundRemoteResult, error))
	branchComparison                *branchComparisonDialog
	refPicker                       *refPickerState
	refPickerOptions                refPickerOptions
	ReadRepositoryComparison        func(context.Context, domain.Repository, string, string, func(domain.RevisionComparison, error))
	ReadRepositoryBranchPair        func(context.Context, domain.Repository, string, string, bool, func(domain.RevisionComparison, error))
	ReadRepositoryComparisonCommits func(context.Context, string, domain.RevisionComparison, int, int, func(domain.CommitLogPage, error))
	ReadRepositoryComparisonChanges func(context.Context, string, domain.RevisionComparison, []string, func([]domain.ComparisonChangeGroup, error))
	lastRealRoot                    string
	Model                           *application.App
	Layout                          application.Layout
	repos                           []repoView
	status                          string
	pending                         func()
	search                          searchState
	shiftTaps                       shiftGesture
	searchFocus                     *editor.State
	focusedEditor                   *editor.State
	shortcutScope                   application.KeymapScope
	viewShortcutScope               application.KeymapScope
	chord                           shortcutChordState
	inlineBlame                     inlineBlameState
	lineCommitDetails               *lineCommitDetails
	annotationRead                  *editorAnnotation
	annotationHover                 *annotationHoverRead
	WatchEditorActivity             func(context.Context, func())
	confirmExit, exitApproved       bool
	exitDiscardDrafts               bool
	sessionSave                     *readRequest
	sessionSaveError                string
	SaveWorkspaceSession            func(context.Context, application.WorkspaceSnapshot, func(error))
	CloseWindow                     func()
	clipboard                       *string
	clipboardNotice                 string
	browserURL                      string
	remotes                         remoteDialogState
	settingsOpen                    bool
	settings                        settingsDraft
	systemDark                      bool
	mainMenuExpanded                bool
	repositoryInit                  *repositoryInitDialog
	repositoryClone                 *repositoryCloneDialog
	patchDialog                     *patchDialog
	fileHistory                     *fileHistoryDialog
	lineHistory                     *lineHistoryDialog
	ReadLineHistory                 func(context.Context, domain.Repository, domain.LineHistoryQuery, func(domain.LineHistoryPage, error))
	patchExport                     *patchExportDialog
	patchImport                     *patchImportDialog
	PickPatchSource                 func(func(string, error))
	PreviewImportedPatch            func(context.Context, domain.Repository, string, string, func(domain.ImportedPatch, error))
	ReviewImportedPatch             func(context.Context, domain.Repository, domain.ImportedPatch, func(domain.ImportedPatch, error))
	ApplyImportedPatch              func(context.Context, domain.Repository, domain.ImportedPatch, func(domain.Repository, error, error))
	patchCopyRead                   *readRequest
	sourceDecision                  *sourceFileDecision
	fileTypeDialog                  *fileTypeDialog
	projectSearch                   *projectSearchDialog
	projectFile                     *projectFileDialog
	projectClipboard                *projectFileClipboard
	projectFileWriting              string
	projectReplaceWriting           string
	ReplaceProjectFiles             func(context.Context, domain.Repository, application.ProjectReplaceInput, func(domain.Repository, application.ProjectReplaceResult, error, error))
	InspectProjectPath              func(context.Context, domain.Repository, string, func(domain.ProjectPathSnapshot, error))
	ManageProjectFiles              func(context.Context, domain.Repository, domain.ProjectFileOperation, func(domain.Repository, string, error, error))
	OpenProjectFolder               func(string, string, func(error))
	shelfGroupDialog                *shelfGroupDialog
	changelistDialog                *changelistDialog
	revisionBrowser                 *revisionBrowserDialog
	ReadRepositoryRevisionTree      func(context.Context, string, string, string, func(domain.RevisionTree, error))
	ReadRepositoryRevisionChanges   func(context.Context, string, string, int, func([]domain.File, error))
	SearchProjectFiles              func(context.Context, application.ProjectSearchInput, func(application.ProjectSearchResult, error))
	sourceRefreshes                 map[string]*readRequest
	CloneRepository                 func(context.Context, string, string, func(string, error))
	repositoryNavigation            uint64
	InitializeRepository            func(context.Context, string, string, func(string, error))
	PickRepositoryDirectory         func(func(string, error))
	ReadRepository                  func(context.Context, string, func(domain.Repository, error))
	ReadRepositoryLog               func(context.Context, string, domain.CommitLogSnapshot, int, int, func(domain.CommitLogPage, error))
	ReadRepositoryLogFilters        func(context.Context, string, domain.CommitLogSnapshot, func(domain.CommitLogFilterData, error))
	ReadRepositoryFile              func(context.Context, string, string, domain.File, func(domain.File, error))
	ReadRepositoryBlame             func(context.Context, string, string, string, func(domain.BlameDocument, error))
	ReadEditorAnnotations           func(context.Context, application.EditorAnnotationQuery, func(application.EditorAnnotations, error))
	ReadAnnotationCommit            func(context.Context, string, string, func(domain.Commit, error))
	ReadRepositoryPatch             func(context.Context, domain.Repository, string, string, func(domain.PatchDocument, error))
	ReadRepositoryFileHistory       func(context.Context, string, string, string, int, int, func(domain.FileHistoryPage, error))
	ReadRepositoryChangesPatch      func(context.Context, domain.Repository, string, []domain.File, func(domain.PatchExport, error))
	PickPatchDestination            func(func(string, error))
	WritePatchFile                  func(context.Context, domain.Repository, string, string, func(domain.Repository, error, error))
	SaveRepositoryFile              func(context.Context, domain.Repository, domain.File, string, func(domain.Repository, domain.File, error, error))
	ReadMergeDocument               func(context.Context, domain.Repository, string, func(domain.MergeDocument, error))
	repositoryRead                  *readRequest
	logRead                         *readRequest
	repositoryFileRead              *readRequest
	pickingRepository               bool
	repositoryWrite                 string
	repositoryWriteCancel           context.CancelFunc
	repositoryCancelRequested       bool
	indexConfirmation               *indexChange
	commitConfirmation              *commitChange
	emptyChangelists                *emptyChangelistConfirmation
	UpdateRepositoryIndex           func(context.Context, domain.Repository, bool, []domain.File, func(domain.Repository, error, error))
	CommitRepository                func(context.Context, domain.Repository, string, bool, func(domain.Repository, error, error))
	OperateRepository               func(context.Context, domain.Repository, domain.RepositoryOperation, func(domain.Repository, error, error))
	repositoryOperation             *repositoryOperationDialog
	savedRepositories               []application.RepositorySnapshot
	restoreRoot                     string
	sessionRestore                  *readRequest
}

func New(model *application.App, layout application.Layout) *Workspace {
	a := &Workspace{Model: model, Layout: layout, repos: make([]repoView, len(model.Sessions)), status: "Ready", taskSelected: -1, taskSplit: 52}
	for i := range a.repos {
		a.repos[i] = newRepoView(model.Sessions[i].Repository, layout)
	}
	if files := model.Active().Repository.Working; len(files) > 0 && model.Active().Repository.Root == "" {
		model.Active().Working = files[0].Path
		a.repo().workingIndex = 0
		a.openDiff("working", files[0])
	}
	return a
}

func newRepoView(repo domain.Repository, layout application.Layout) repoView {
	r := &repoView{}
	r.workingIndex, r.stagedIndex, r.fileIndex = -1, -1, -1
	r.branchIndex = -1
	r.branchResultIndex = -1
	r.detailsBranches.index = -1
	r.projectIndex, r.shelfIndex = -1, -1
	r.projectCompact = true
	r.shelfExpanded = make(map[int]bool)
	applyLogSettings(r, layout.VersionControl.Log)
	r.logTopo = repo.Root != ""
	if repo.Root != "" {
		r.projectTree = buildProjectTree(repo.Project, repo.ProjectDirectories...)
	}
	r.rebuildCommitLog(repo)
	return *r
}

// rebuildCommitLog updates derived history data without replacing the list's
// scroll/focus state, selections or editor buffers when another page arrives.
func (r *repoView) rebuildCommitLog(repo domain.Repository) {
	history := repo.History
	r.children = logChildren(history)
	r.graphRows = buildGraph(history)
	r.graphWidth = logGraphWidth(history)
	r.logFirstParentRows = firstParentRows(history, repo.CurrentBranch)
	r.logRefs, r.logFilePaths = nil, nil
	r.filteredLog, r.lastQuery = nil, ""
	paths := make(map[string]bool)
	refs := make(map[string]bool)
	for _, commit := range history {
		for _, file := range commit.Files {
			if !paths[file.Path] {
				paths[file.Path] = true
				r.logFilePaths = append(r.logFilePaths, file.Path)
			}
		}
		for _, ref := range commit.Refs {
			if !refs[ref] {
				refs[ref] = true
				r.logRefs = append(r.logRefs, ref)
			}
		}
	}
}

func (a *Workspace) repo() *repoView { return &a.repos[a.Model.Index] }

func (a *Workspace) View(c *ui.Context) {
	a.focusedEditor = nil
	a.viewShortcutScope = application.KeymapGlobal
	systemTheme := c.Theme()
	a.systemDark = systemTheme.Dark
	p := design(a.darkTheme())
	p.theme.Font = preferredFont(a.Layout.Appearance.Font, systemTheme.Font)
	if size := a.Layout.Appearance.FontSize; size > 0 {
		p.theme.FontSize = float32(min(max(size, 11), 18))
	}
	scale := a.Layout.Appearance.Scale
	if scale == 0 {
		scale = 100
	}
	c.SetZoom(float32(min(max(scale, 80), 125)) / 100)
	c.SetTheme(p.theme)
	c.SetMenuPresentation(ui.PopoverMenus)
	if !c.WindowActive() {
		a.shiftTaps = shiftGesture{}
	}
	window := ui.Column(c).Fill().Background(p.editor).TabStop(false).AutoFocus().
		ObserveInput(a.observeSearchShortcut).Children(func() {
		a.toolbar(c, p)
		divider(c, p)
		ui.Row(c).FillWidth().Grow(1).Children(func() {
			if a.welcomeActive() {
				if a.tasksOpen && !a.Layout.HideGit {
					ui.SplitVerticalPercent(c, &a.Layout.Top, func() { a.welcomeView(c, p) }, func() { a.git(c, p) }).SplitReset(58).Fill()
				} else {
					a.welcomeView(c, p)
				}
				return
			}
			a.activity(c, p)
			ui.Box(c).Width(1).FillHeight().Background(p.theme.Border)
			if a.Layout.HideGit {
				a.upper(c, p)
				return
			}
			ui.SplitVerticalPercent(c, &a.Layout.Top, func() {
				a.upper(c, p)
			}, func() {
				a.git(c, p)
			}).SplitReset(58).Fill()
		})
		divider(c, p)
		a.statusBar(c, p)
	})
	if a.Layout.HideGit || a.tasksOpen || a.repo().consoleOpen {
		a.repo().logText.compactOpen = false
		a.observeLogTextFocus(window, false)
	}
	if a.pending != nil {
		action := a.pending
		a.pending = nil
		action()
	}
	a.fileRefPicker(c, p)
	if a.clipboard != nil {
		value := *a.clipboard
		notice := a.clipboardNotice
		a.clipboardNotice = ""
		if notice == "" {
			notice = "Copied " + value
		}
		a.clipboard = nil
		c.WriteClipboardThen(value, func(err error) {
			if err != nil {
				a.record("Could not copy to clipboard")
				return
			}
			a.record(notice)
		})
	}
	if a.browserURL != "" {
		link := a.browserURL
		a.browserURL = ""
		c.OpenURLThen(link, func(err error) {
			if err != nil {
				a.record("Could not open repository in browser")
			}
		})
	}
	if a.settingsOpen {
		a.settingsDialog(c, p)
	}
	if a.remotes.open {
		a.remotesDialog(c, p)
	}
	if a.repositoryInit != nil {
		a.repositoryInitView(c, p)
	}
	if a.repositoryClone != nil {
		a.repositoryCloneView(c, p)
	}
	if a.patchDialog != nil {
		a.patchDialogView(c, p)
	}
	if a.shelfGroupDialog != nil {
		a.shelfGroupView(c, p)
	}
	if a.squash != nil {
		a.squashView(c, p)
	}
	if a.interactiveRebase != nil {
		a.interactiveRebaseView(c, p)
	}
	if a.lineCommitDetails != nil {
		a.lineCommitDetailsView(c, p)
	}
	if a.lineHistory != nil {
		a.lineHistoryView(c, p)
	}
	if a.fileHistory != nil {
		a.fileHistoryView(c, p)
	}
	if a.revisionBrowser != nil {
		a.revisionBrowserView(c, p)
	}
	if a.branchComparison != nil {
		a.branchComparisonView(c, p)
	}
	if a.patchExport != nil {
		a.patchExportView(c, p)
	}
	if a.patchImport != nil {
		a.patchImportView(c, p)
	}
	if a.sourceDecision != nil {
		a.sourceDecisionView(c, p)
	}
	if a.fileTypeDialog != nil {
		a.fileTypeView(c, p)
	}
	if a.projectSearch != nil {
		a.projectSearchView(c, p)
	}
	if a.projectFile != nil {
		a.projectFileView(c, p)
	}
	if a.changelistDialog != nil {
		a.changelistView(c, p)
	}
	if a.emptyChangelists != nil {
		a.confirmEmptyChangelists(c)
	}
	if a.indexConfirmation != nil {
		a.confirmIndexChange(c)
	}
	if a.commitConfirmation != nil {
		a.confirmAmend(c)
	}
	if a.repositoryOperation != nil {
		a.repositoryOperationView(c, p)
	}
	if a.search.open {
		a.searchDialog(c, p)
	} else if !a.settingsOpen && !a.remotes.open && a.repositoryInit == nil &&
		(a.repo().preview != nil || a.repositoryFileRead != nil) && a.chord.first.Key == "" && c.Shortcut(0, ui.KeyEscape) {
		a.run(closePreview, commandTarget{})
	}
	if a.confirmExit {
		if a.canKeepSessionDrafts() || a.sessionSave != nil || a.sessionSaveError != "" {
			a.exitDraftDialog(c, p)
		} else {
			title, message := "Discard mock edits?", "Edited mock files are kept in memory for this session."
			if a.hasUnsavedMergeDrafts() || a.hasUnsavedRealFiles() {
				title, message = "Discard unsaved edits?", "Unsaved editor changes and merge drafts will be lost."
			}
			if ui.AlertDialog(c, &a.confirmExit, title, message, "Cancel", "Discard and Close") == 1 {
				a.exitApproved = true
				a.exitDiscardDrafts = true
				if a.CloseWindow != nil {
					a.CloseWindow()
				}
			}
		}
	}
	a.dispatchWorkspaceShortcuts(c)
}

func (a *Workspace) upper(c *ui.Context, p tokens) {
	if a.Layout.HideCommit {
		a.editor(c, p)
		return
	}
	ui.SplitPercent(c, &a.Layout.Commit, func() {
		a.changeTools(c, p)
	}, func() {
		a.editor(c, p)
	}).SplitReset(26).Fill()
}
