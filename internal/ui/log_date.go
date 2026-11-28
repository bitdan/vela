package ui

import (
	"time"

	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

const (
	logDateToday    = "Today"
	logDateDay      = "Last 24 hours"
	logDateWeek     = "Last 7 days"
	logDateTwoWeeks = "Last 14 days"
	logDateMonth    = "Last 30 days"
	logDateAll      = "All"
	logDateCustom   = "Custom"
)

type logDateRange struct {
	preset       string
	start, end   time.Time
	followLatest bool
}

type logDatePicker struct {
	open, editingEnd bool
	draft            logDateRange
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func logDatePreset(name string, latest time.Time) logDateRange {
	r := logDateRange{preset: name, start: startOfDay(latest), end: latest.Truncate(time.Minute)}
	switch name {
	case logDateDay:
		r.start = latest.Add(-24 * time.Hour).Truncate(time.Minute)
	case logDateWeek:
		r.start = latest.Add(-7 * 24 * time.Hour).Truncate(time.Minute)
	case logDateTwoWeeks:
		r.start = r.start.AddDate(0, 0, -13)
	case logDateMonth:
		r.start = r.start.AddDate(0, 0, -29)
	}
	return r
}

func (r logDateRange) endTime(latest time.Time) time.Time {
	if r.followLatest {
		return latest.Truncate(time.Minute)
	}
	return r.end
}

func (r logDateRange) includes(value, latest time.Time) bool {
	return r.preset == "" || (!value.IsZero() && !value.Before(r.start) && value.Before(r.endTime(latest).Add(time.Minute)))
}

func logTimestamp(commit domain.Commit, useCommitTime bool) time.Time {
	if useCommitTime || commit.AuthoredAt.IsZero() {
		return commit.Timestamp
	}
	return commit.AuthoredAt
}

func formatLogTimestamp(timestamp, latest time.Time) string {
	timestamp = timestamp.In(latest.Location())
	if !latest.IsZero() {
		day, today := startOfDay(timestamp), startOfDay(latest)
		switch {
		case day.Equal(today):
			return "Today " + timestamp.Format("15:04")
		case day.Equal(today.AddDate(0, 0, -1)):
			return "Yesterday " + timestamp.Format("15:04")
		}
	}
	return timestamp.Format("2006/1/2 15:04")
}

func logDateTooltip(latest time.Time) string {
	if latest.IsZero() {
		return "No commit time is available"
	}
	return "Date"
}

func (a *Workspace) logDateMenu(m *ui.Menu, button ui.Element, latest time.Time) {
	if m.Item("Select…").Disabled(latest.IsZero()).Chosen() {
		button.SetChanged().OnChange(func() { a.openLogDate(latest) })
	}
	for _, preset := range []string{logDateDay, logDateWeek} {
		if m.Item(preset).Disabled(latest.IsZero()).Chosen() {
			button.SetChanged().OnChange(func() {
				a.repo().logDate = logDatePreset(preset, latest)
				a.applyMainLogFilterSelection()
			})
		}
	}
}

func (a *Workspace) openLogDate(latest time.Time) {
	a.closeLogFilterPopups()
	r := a.repo()
	s := &r.datePicker
	s.open = true
	s.draft = r.logDate
	if s.draft.preset == "" {
		s.draft = logDatePreset(logDateAll, latest)
	}
	s.editingEnd = false
}

func (a *Workspace) logDateDialog(c *ui.Context, p tokens, latest time.Time) {
	r := a.repo()
	s := &r.datePicker
	ui.DialogBase(c, &s.open, func(_, panel ui.Element) {
		panel.Width(595).Column().Background(p.panel).Border(logSearchContentInset, p.theme.Border).
			Radius(logToolbarRadius).Label("Select Period").Children(func() {
			heading(c, p, "Select Period", "")
			ui.Column(c).FillWidth().Padding(inset).Gap(gap).Children(func() {
				ui.Row(c).FillWidth().Gap(gap).Children(func() {
					for _, name := range []string{logDateToday, logDateDay, logDateWeek, logDateTwoWeeks, logDateMonth, logDateAll} {
						chip := ui.Button(c.Key(name), name).Role(ui.RoleToggleButton).Checked(s.draft.preset == name)
						if s.draft.preset == name {
							chip.Background(p.settingsSelection)
						}
						chip.OnClick(func() { s.draft = logDatePreset(name, latest); s.editingEnd = false })
					}
				})
				divider(c, p)
				ui.Row(c).FillWidth().Gap(inset).Children(func() {
					ui.Column(c).Grow(1).Gap(gap).Children(func() {
						dateRangeEndpoint(c.Key("start"), p, s, false, latest)
						dateRangeEndpoint(c.Key("end"), p, s, true, latest)
						ui.Checkbox(c, &s.draft.followLatest, "End follows latest commit").OnChange(func() {
							s.draft.preset = logDateCustom
							if s.draft.followLatest {
								s.editingEnd = false
							}
						})
						invalid := s.draft.preset != logDateAll && s.draft.start.After(s.draft.endTime(latest))
						if invalid {
							ui.Text(c, "End must be on or after start.").FontSize(p.textSize(smallText)).TextColor(p.theme.Danger)
						}
						ui.Row(c).FillWidth().Gap(gap).Justify(ui.End).Children(func() {
							ui.Button(c, "Cancel").Label("Cancel date filter").OnClick(func() { s.open = false })
							ui.PrimaryButton(c, "Apply").Label("Apply date filter").Disabled(invalid).OnClick(func() {
								r.logDate = s.draft
								if r.logDate.preset == logDateAll {
									r.logDate = logDateRange{}
								}
								s.open = false
								a.applyMainLogFilterSelection()
							})
						})
					})
					date := &s.draft.start
					if s.editingEnd {
						date = &s.draft.end
					}
					ui.Calendar(c.Key(s.editingEnd), date).Width(294).Browse().Label("Commit date calendar").
						OnChange(func() { s.draft.preset = logDateCustom })
				})
			})
		})
	})
}

func dateRangeEndpoint(c *ui.Context, p tokens, s *logDatePicker, end bool, latest time.Time) {
	label, date, disabled := "Start", &s.draft.start, false
	if end {
		label, date, disabled = "End", &s.draft.end, s.draft.followLatest
	}
	shown := date
	if disabled {
		effective := s.draft.endTime(latest)
		shown = &effective
	}
	border := p.theme.Border
	if s.editingEnd == end {
		border = p.theme.Focus
	}
	ui.Column(c).FillWidth().Padding(gap).Gap(3).Border(1, border).Radius(5).Children(func() {
		ui.Text(c, label+" time").FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
		ui.Row(c).FillWidth().Gap(gap).AlignItems(ui.Center).Children(func() {
			ui.Button(c, shown.Format("2006/01/02")).Label(label + " date").Grow(1).Disabled(disabled).
				OnClick(func() { s.editingEnd = end })
			ui.TimeInput(c, shown).Label(label + " time").Disabled(disabled).OnChange(func() {
				s.draft.preset = logDateCustom
				s.editingEnd = end
			})
		})
	})
}
