package ui

import "github.com/egoist/mygo/ui"

func logToolbarRow(c *ui.Context) ui.Element {
	return ui.Row(c).FillWidth().Height(logToolbarHeight).Gap(logToolbarGap).AlignItems(ui.Center)
}

func commitIcon(c *ui.Context, id commandID, label string) ui.Element {
	return ui.ButtonBase(c.Key(string(id))).Size(logActionSize, logActionSize).Center().Radius(logToolbarRadius).
		Label(label).Children(func() { ui.Icon(c, commitIcons[id]).Size(logToolbarIconSize, logToolbarIconSize) })
}

func (a *Workspace) toolbarCommandButton(c *ui.Context, id, icon commandID, label, tip string, target commandTarget) ui.Element {
	reason := a.disabledFor(id, target)
	if reason != "" {
		tip += " — " + reason
	}
	return commitIcon(c, icon, label).Tooltip(tip).Disabled(reason != "").OnClick(func() { a.run(id, target) })
}

func compactToolbarTextButton(c *ui.Context, label, text string) ui.Element {
	return flatToolButtonBase(c, label).Height(logActionSize).Children(func() {
		ui.Text(c, text).SingleLine()
	})
}
