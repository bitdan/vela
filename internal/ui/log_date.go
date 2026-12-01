package ui

import (
	"time"

	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

const (
	logDateDay    = "Last 24 hours"
	logDateWeek   = "Last 7 days"
	logDateCustom = "Custom"
)

type logDateRange struct {
	preset       string
	start, end   time.Time
	followLatest bool
}

type logDatePicker struct {
	open, after, before bool
	draft               logDateRange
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
	if r.preset == "" {
		return true
	}
	after, before := r.bounds(latest)
	return !value.IsZero() && (after.IsZero() || !value.Before(after)) && (before.IsZero() || value.Before(before))
}

func (r logDateRange) bounds(latest time.Time) (after, before time.Time) {
	before = r.endTime(latest)
	if !before.IsZero() {
		before = before.Add(time.Minute)
	}
	return r.start, before
}

func (r logDateRange) label(latest time.Time) string {
	if r.preset == "" {
		return ""
	}
	const layout = "Jan 2, 2006"
	end := r.endTime(latest)
	if end.IsZero() {
		return "Since " + r.start.Format(layout)
	}
	if r.start.IsZero() {
		return "Until " + end.Format(layout)
	}
	return r.start.Format(layout) + " – " + end.Format(layout)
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

func (a *Workspace) logDateActions(latest time.Time) []logFilterAction {
	if latest.IsZero() {
		return nil
	}
	actions := []logFilterAction{{label: "Select…", apply: func() { a.openLogDate(latest) }}}
	for _, preset := range []string{logDateDay, logDateWeek} {
		actions = append(actions, logFilterAction{label: preset, apply: func() {
			a.repo().logDate = logDatePreset(preset, latest)
			a.applyMainLogFilterSelection()
		}})
	}
	return actions
}

func (a *Workspace) openLogDate(latest time.Time) {
	a.closeLogFilterPopups()
	r := a.repo()
	s := logDatePicker{open: true, draft: r.logDate, after: !r.logDate.start.IsZero(), before: !r.logDate.endTime(latest).IsZero()}
	if !s.after {
		s.draft.start = startOfDay(latest)
	}
	if !s.before {
		s.draft.end = latest.Truncate(time.Minute)
	}
	r.datePicker = s
}

func (a *Workspace) logDateDialog(c *ui.Context, p tokens, latest time.Time) {
	r := a.repo()
	s := &r.datePicker
	invalid := s.after && s.before && s.draft.start.After(s.draft.endTime(latest))
	canApply := (s.after || s.before) && !invalid && !latest.IsZero()
	apply := func() {
		if !s.open || !canApply {
			return
		}
		if r.logDate != s.draft || !s.after || !s.before {
			s.draft.preset = logDateCustom
		}
		if !s.after {
			s.draft.start = time.Time{}
		}
		if !s.before {
			s.draft.end, s.draft.followLatest = time.Time{}, false
		}
		r.logDate = s.draft
		s.open = false
		a.applyMainLogFilterSelection()
	}
	ui.DialogBase(c, &s.open, func(_, panel ui.Element) {
		panel.Width(logDateDialogWidth).Column().Background(p.panel).Border(popupBorder, p.theme.Border).
			Radius(logToolbarRadius).Label("Select Period").Children(func() {
			heading(c, p, "Select Period", "")
			ui.Column(c).FillWidth().Padding(inset).Gap(gap).Children(func() {
				ui.Row(c).FillWidth().Gap(inset).AlignItems(ui.Start).Children(func() {
					ui.Column(c).Grow(1).Gap(gap).Children(func() {
						dateRangeEndpoint(c, "After", &s.after, &s.draft.start, false, true)
					})
					ui.Column(c).Grow(1).Gap(gap).Children(func() {
						end := &s.draft.end
						if s.draft.followLatest {
							effective := s.draft.endTime(latest)
							end = &effective
						}
						dateRangeEndpoint(c, "Before", &s.before, end, s.draft.followLatest, false)
						ui.Checkbox(c, &s.draft.followLatest, "End follows latest commit").Disabled(!s.before)
					})
				})
				if invalid {
					ui.Text(c, "End must be on or after start.").FontSize(p.textSize(smallText)).TextColor(p.theme.Danger)
				}
				ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
					ui.PrimaryButton(c, "OK").Size(filterDialogButtonWidth, controlHeight).Label("Apply date filter").Disabled(!canApply).OnClick(apply)
				})
				c.OnWindowShortcut(0, ui.KeyEnter, apply)
			})
		})
	})
}

func dateRangeEndpoint(c *ui.Context, label string, enabled *bool, date *time.Time, fixed, focus bool) {
	ui.Row(c).FillWidth().Gap(gap).AlignItems(ui.Center).Children(func() {
		check := ui.Checkbox(c, enabled, label).Grow(1)
		if focus {
			check.AutoFocus()
		}
		ui.DateInput(c, date).Width(logDateInputWidth).Height(controlHeight).Label(label + " date").Disabled(!*enabled || fixed)
	})
	ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
		ui.TimeInput(c, date).Width(logDateInputWidth).Height(controlHeight).Label(label + " time").Disabled(!*enabled || fixed)
	})
}
