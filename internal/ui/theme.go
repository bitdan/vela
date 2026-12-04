package ui

import native "github.com/egoist/mygo/ui"

const (
	windowWidth, windowHeight                                = 1440, 900
	toolbarHeight, statusHeight                              = 40, 25
	activityWidth, headerHeight, rowHeight                   = 46, 32, 24
	inset, gap, controlHeight                                = 10, 6, 28
	projectIconSize                                          = 20
	graphWidth, graphStart, graphStep, graphStroke, graphDot = 46, 8, 13, 1.3, 3.2
	smallText, normalText                                    = 12, 13
	emptyEditorText                                          = 16
	blameGutterWidth, blameGutterInset, blameAgeBands        = 146, 8, 5
	blameGutterMaxPercent                                    = 55
	logToolbarHeight, logActionSize, logToolbarGap           = 26, 22, 3
	logSearchMinWidth, logFilterPopupWidth                   = 150, 250
	logFilterValueWidth, logSearchContentInset               = 70, 1
	logToolbarIconSize, logToolbarRadius, logDividerHeight   = 15, 5, 16
	logSearchNarrowWidth, logSearchPadding                   = 96, 4
	logFilterSelectorWidth                                   = 300
	popupInset, popupRowInset, popupResizeGrip               = 4, 6, 10
	popupBorder, popupRowLimit                               = 1, 30
	popupSectionHeight, popupSeparatorHeight                 = 20, 8
	logBranchMenuWidth, logUserMenuWidth                     = 250, 200
	logFilterMenuMaxWidth                                    = 400
	logFilterEditorMinWidth, logFilterEditorWidth            = 200, 440
	logFilterEditorHeight, logCompletionRows                 = 90, 6
	logFilterEditorFooter                                    = 22
	logPathTreeWidth, logPathTreeHeight                      = 400, 300
	logDateDialogWidth, logDateInputWidth                    = 448, 128
	filterDialogButtonWidth                                  = 72
	fileRefPickerWidth, fileRefPickerHeight                  = 350, 400
	projectTransferDialogWidth, projectTransferTreeHeight    = 560, 220
	branchPopupWidth, branchPopupHeight                      = 375, 312
	refPopupHeaderInset, refPopupHeaderTop                   = 10, 8
	logAuthorWidth, logDateWidth, logHashWidth, logRefWidth  = 84, 112, 64, 110
	commitPanelVerticalInset, commitMessageHeight            = 4, 66
	comparisonDirectionHeight, comparisonGraphWidth          = 20, 36
	comparisonPaneSplit                                      = 70
	rebaseDialogWidth, rebaseDialogHeight                    = 1000, 550
	rebaseDialogRowHeight, rebaseRewordHeight                = 22, 110
	rebaseDialogSplit, rebaseDetailsSplit                    = 50, 67
	rebaseDialogActionWidth, rebaseDialogHashWidth           = 58, 58
	patchDialogWidth, patchDialogHeight                      = 900, 700
	patchDialogTargetWidth, patchDialogStripWidth            = 140, 56
	patchMappingPopupWidth, patchDialogReviewSplit           = 360, 62
)

type tokens struct {
	treeRepository, treeModule    native.Color
	theme                         *native.Theme
	chrome, panel, editor, stripe native.Color
	graph                         [3]native.Color
	selectionLine, favorite       native.Color
	branchSearchMatch             native.Color
	settingsSelection             native.Color
	settingsControlTrack          native.Color
	settingsControlSelected       native.Color
	annotationGutter              native.Color
	annotationAges                [blameAgeBands]native.Color
}

func (p tokens) textSize(size float32) float32 {
	return size + p.theme.FontSize - normalText
}

func design(dark bool) tokens {
	t := native.LightTheme()
	p := tokens{theme: t, chrome: native.Hex("#eef0f3"), panel: native.Hex("#f7f8fa"),
		editor: native.Hex("#ffffff"), stripe: native.Hex("#edf0f5"),
		graph: [3]native.Color{native.Hex("#277d8b"), native.Hex("#7653bc"), native.Hex("#33825d")}}
	if dark {
		t = native.DarkTheme()
		p = tokens{theme: t, chrome: native.Hex("#2b2d31"), panel: native.Hex("#25262a"),
			editor: native.Hex("#1e1f22"), stripe: native.Hex("#292b31"),
			graph: [3]native.Color{native.Hex("#59b9c5"), native.Hex("#af90e8"), native.Hex("#73bc98")}}
		t.Text, t.TextMuted, t.Border = native.Hex("#e1e4eb"), native.Hex("#a5adba"), native.Hex("#3c4049")
		t.Surface, t.Accent = native.Hex("#32353d"), native.Hex("#41454D")
		t.SurfaceHover, t.SurfacePressed = native.Hex("#35383E"), native.Hex("#454951")
		t.InactiveAccent, t.Selection, t.Focus = native.Hex("#383B42"), native.Hex("#404956"), native.Hex("#849AB7")
		p.settingsSelection = native.Hex("#3C4A63")
		p.settingsControlTrack, p.settingsControlSelected = native.Hex("#35383E"), native.Hex("#4A505A")
		p.treeRepository, p.treeModule = native.Hex("#69AC83"), native.Hex("#87A8FF")
		p.selectionLine, p.favorite = native.Hex("#888E9A"), native.Hex("#F2B84B")
		p.branchSearchMatch = native.Hex("#665022")
		p.annotationGutter = native.Hex("#24262c")
		p.annotationAges = [blameAgeBands]native.Color{
			native.Hex("#2a2d36"), native.Hex("#2c3340"), native.Hex("#2f3a4c"), native.Hex("#30405a"), native.Hex("#33486b"),
		}
	} else {
		t.Text, t.TextMuted, t.Border = native.Hex("#242831"), native.Hex("#535d6d"), native.Hex("#d6dae1")
		t.Surface, t.Accent = native.Hex("#ffffff"), native.Hex("#DCDEE2")
		t.SurfaceHover, t.SurfacePressed = native.Hex("#EBEDF0"), native.Hex("#DCDEE2")
		t.InactiveAccent, t.Selection, t.Focus = native.Hex("#E6E8EB"), native.Hex("#E3EAF6"), native.Hex("#7E97BA")
		p.settingsSelection = native.Hex("#D3DFF8")
		p.settingsControlTrack, p.settingsControlSelected = native.Hex("#E2E5E9"), t.Surface
		p.treeRepository, p.treeModule = native.Hex("#82BA94"), native.Hex("#3568D4")
		p.selectionLine, p.favorite = native.Hex("#A8AFBE"), native.Hex("#C48412")
		p.branchSearchMatch = native.Hex("#FBE4A0")
		p.annotationGutter = native.Hex("#f3f5f9")
		p.annotationAges = [blameAgeBands]native.Color{
			native.Hex("#e9edf6"), native.Hex("#e3eaf7"), native.Hex("#dce6f8"), native.Hex("#d4e2f9"), native.Hex("#cbdcf9"),
		}
	}
	t.AccentText = t.Text
	t.AccentHover, t.AccentPressed = t.SurfaceHover, t.SurfacePressed
	t.Background, t.Radius, t.Spacing, t.FontSize = p.editor, 4, 3, normalText
	return p
}

func divider(c *native.Context, p tokens) {
	native.Box(c).FillWidth().Height(1).Background(p.theme.Border)
}

func heading(c *native.Context, p tokens, title, detail string) {
	native.Row(c).FillWidth().Height(headerHeight).Padding(0, inset).Gap(gap).AlignItems(native.Center).Background(p.chrome).Children(func() {
		native.Text(c, title).Bold().Grow(1)
		if detail != "" {
			native.Text(c, detail).FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
		}
	})
	divider(c, p)
}
