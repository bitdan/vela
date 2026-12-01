package ui

import "github.com/egoist/mygo/ui"

type popupSize struct {
	width, height float32
}

func (size popupSize) constrained(c *ui.Context, defaultWidth, defaultHeight float32) (float32, float32) {
	width, height := size.width, size.height
	if width == 0 {
		width, height = defaultWidth, defaultHeight
	}
	windowWidth, windowHeight := c.Size()
	return min(width, windowWidth-2*inset), min(height, windowHeight-2*inset)
}

func (size *popupSize) grip(c *ui.Context, width, height, minWidth, minHeight float32) {
	grip := ui.Box(c).Absolute().Right(0).Bottom(0).Size(popupResizeGrip, popupResizeGrip).Cursor(ui.CursorResizeNWSE).
		Label("Resize popup")
	if dx, dy, dragging := grip.Dragged(); dragging && (dx != 0 || dy != 0) {
		windowWidth, windowHeight := c.Size()
		size.width = min(max(width+dx, minWidth), windowWidth-2*inset)
		size.height = min(max(height+dy, minHeight), windowHeight-2*inset)
	}
}
