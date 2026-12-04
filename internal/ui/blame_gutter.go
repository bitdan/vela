package ui

import (
	"math"
	"slices"
	"sort"
	"strconv"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type blameGutterRow struct {
	text string
	age  int
}

type blameGutter struct {
	rows       []blameGutterRow
	menu       func(*ui.Menu)
	open       func(int)
	hover      func(int)
	tooltipFor func(int) string
}

// annotateEditor keeps the annotation column beside the native line numbers.
// MyGo's gutter extension points are number clicks and colored marks, so the
// column uses ordinary UI elements positioned by the editor's laid-out lines.
func annotateEditor(c *ui.Context, p tokens, key string, st *editor.State, gutter *blameGutter) ui.Element {
	var view ui.Element
	ui.Row(c.Key("source-layout:" + key)).Direction(ui.LeftToRight).Grow(1).FillWidth().Children(func() {
		var column ui.Element
		if gutter != nil {
			column = ui.Box(c.Key("blame-gutter")).Width(blameGutterWidth).MaxWidthPercent(blameGutterMaxPercent).Shrink(0).FillHeight().Clip().
				Label("Git Blame annotations").Background(p.annotationGutter).ContextMenu(gutter.menu).HandleInput(func(ev ui.InputEvent) bool {
				if ev.Kind != ui.InputScroll || ev.DY == 0 {
					return false
				}
				before := st.ScrollY()
				st.SetScrollY(before + float64(ev.DY))
				return st.ScrollY() != before
			})
		}
		// Mount the editor before reading its geometry. The key and parent stay
		// stable when the annotation column opens or closes.
		view = editor.View(c.Key(key), st).Label("Source editor").Grow(1).MinWidth(0).FillHeight()
		if gutter == nil || len(gutter.rows) == 0 {
			return
		}
		positions := visibleBlameRows(st, len(gutter.rows))
		rowHeight := blameLabelHeight(st)
		column.Children(func() {
			for _, pos := range positions {
				row := gutter.rows[pos.line]
				if row.text == "" {
					continue
				}
				button := ui.ButtonBase(c.Key(pos.line)).Absolute().Top(pos.top).Left(0).FillWidth().Height(pos.height).
					Justify(ui.Start).AlignItems(ui.Start).Padding(0, blameGutterInset).Clip().KeepFocus().TabStop(false).
					Label("Blame line " + strconv.Itoa(pos.line+1)).Role(ui.RoleButton).Cursor(ui.CursorPointer).
					Background(p.annotationAges[row.age]).Tooltip(gutter.tooltipFor(pos.line))
				button.Children(func() {
					ui.Row(c).Grow(1).MinWidth(0).Height(min(rowHeight, pos.height)).AlignItems(ui.Center).Children(func() {
						ui.Text(c, row.text).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").
							FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
					})
				})
				button.OnClick(func() { gutter.open(pos.line) })
				if gutter.hover != nil {
					button.HandleInput(func(event ui.InputEvent) bool {
						if event.Kind == ui.InputPointerMove && event.Button == -1 {
							gutter.hover(pos.line)
						}
						return false
					})
				}
			}
		})
		// The editor measures wraps and can autoscroll as it paints. Rebuild
		// the native hit targets when that paint changes their geometry.
		invalidate := c.Services().Invalidate
		view.DrawOver(func(*ui.Painter, ui.Rect) {
			if !slices.Equal(positions, visibleBlameRows(st, len(gutter.rows))) {
				invalidate()
			}
		})
	})
	return view
}

// MyGo exposes the whole logical line's band through LineTop. Use the
// documented editor font and line-height defaults for its first visual row.
func blameLabelHeight(st *editor.State) float32 {
	size, lineHeight := st.Font.Size, st.LineHeight
	if size <= 0 {
		size = 13
	}
	if lineHeight <= 0 {
		lineHeight = 1.5
	}
	return float32(math.Ceil(float64(size * lineHeight)))
}

type blameRowPosition struct {
	line        int
	top, height float32
}

func visibleBlameRows(st *editor.State, count int) []blameRowPosition {
	count = min(count, st.Buffer.LineCount())
	scroll, viewport := st.ScrollY(), st.ViewportHeight()
	if viewport <= 0 {
		return nil
	}
	first := sort.Search(count, func(i int) bool { return st.LineTop(i+1) > scroll })
	var rows []blameRowPosition
	for line := first; line < count; {
		top, bottom := st.LineTop(line), st.LineTop(line+1)
		if top >= scroll+viewport {
			break
		}
		if bottom <= top {
			// Folded lines share a top and contribute no height.
			line += sort.Search(count-line, func(i int) bool { return st.LineTop(line+i+1) > top })
			continue
		}
		rows = append(rows, blameRowPosition{line: line, top: float32(top - scroll), height: float32(bottom - top)})
		line++
	}
	return rows
}
