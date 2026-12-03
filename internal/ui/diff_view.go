package ui

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type fileDiffViewState struct {
	hunks                     diffHunkCount
	pendingScroll, scrollFrom float64
}

func (r *repoView) replaceDiffTab(current *tab, replacement tab) {
	if r.splitMoved && r.split != nil && r.split.diff == current.diff {
		*r.split = replacement
	}
	*current = replacement
}

func (t *tab) diffScrollY() float64 {
	scroll := t.diff.ScrollY()
	if t.diffView.pendingScroll > 0 && scroll == t.diffView.scrollFrom {
		return t.diffView.pendingScroll
	}
	return scroll
}

func (t *tab) refreshDiffBuffers(old, next string) {
	diff := t.diff
	oldChanged, newChanged := diff.Old.String() != old, diff.New.String() != next
	if !oldChanged && !newChanged {
		return
	}
	t.diffView.pendingScroll = t.diffScrollY()
	t.diffView.scrollFrom = diff.ScrollY()
	// Replacing buffers drops the superseded MyGo job. Resetting just New
	// would let MyGo reconcile a whole-buffer edit with the old comparison.
	if oldChanged {
		buf := editor.NewBuffer(old)
		buf.SetLanguage(diff.Old.Language())
		diff.Old = buf
	}
	if newChanged {
		buf := editor.NewBuffer(next)
		buf.SetLanguage(diff.New.Language())
		diff.New = buf
	}
}

func (a *Workspace) fileDiffView(c *ui.Context, p tokens, entry *tab, preview bool) {
	key := entry.id
	if preview {
		key = "preview:" + key
	}
	controls := ui.Column(c.Key("diff-controls:" + key)).FillWidth().Shrink(0)
	diff, state := entry.diff, entry.diffView
	if state.pendingScroll > 0 && diff.ScrollY() != state.scrollFrom {
		// MyGo handles the wheel in the child editor without notifying
		// the input observer. Keep the position the user scrolled to.
		state.pendingScroll = 0
	}
	diff.Font, diff.TabSize = a.editorPreferences()
	// Reserve the toolbar's space first, then mount the viewer before any
	// model query. MyGo registers the buffers with the window on mount.
	view := editor.DiffView(c.Key(key), diff).Grow(1).FillWidth()
	wasComparing := !state.hunks.matches(diff) || state.hunks.comparing
	state.hunks.update(diff)
	if entry == a.repo().split && wasComparing && !state.hunks.comparing {
		// The first pane's Hunk buttons may already have read this state.
		c.Invalidate()
	}
	if state.pendingScroll > 0 {
		view.ObserveInput(func(event ui.InputEvent) {
			switch event.Kind {
			case ui.InputPointerDown, ui.InputKeyDown:
				state.pendingScroll = 0
			}
		})
		view.DrawOver(func(*ui.Painter, ui.Rect) {
			state.scrollFrom = diff.ScrollY()
			// Wait for MyGo to lay out the compared rows before it clamps
			// the saved offset to the available viewport.
			if scroll := state.pendingScroll; scroll > 0 && !state.hunks.comparing && diff.ViewportHeight() > 0 {
				state.pendingScroll = 0
				diff.SetScrollY(scroll)
				c.Invalidate()
			}
		})
	}
	controls.Children(func() { a.fileDiffToolbar(c, p, entry, preview) })
}
