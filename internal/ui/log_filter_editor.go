package ui

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"vela/internal/application"
	"vela/internal/domain"
)

type logFilterEditorState struct {
	kind           logFilterKind
	text, message  string
	size           popupSize
	completing     bool
	showAll        bool
	prefix         string
	suggestion     int
	completionList ui.ListState
	moveCaret      int
}

func (a *Workspace) openLogFilterEditor(kind logFilterKind) {
	a.closeLogFilterPopups()
	r := a.repo()
	var lines []string
	switch kind {
	case logBranchFilter:
		lines = r.logBranches
	case logUserFilter:
		for _, author := range r.logUsers {
			lines = append(lines, logUserLabel(author))
		}
	case logPathsFilter:
		lines = r.logPaths
	}
	r.logFilterEditor = &logFilterEditorState{
		kind: kind, text: strings.Join(lines, "\n"), moveCaret: -1,
	}
	if kind == logUserFilter {
		a.ensureLogFilterData()
	}
}

func (a *Workspace) branchEditorValues() (map[string]string, []string) {
	values := make(map[string]string)
	aliases := make(map[string][]string)
	for _, ref := range a.repositoryLogRefs() {
		values[ref] = ref
		name := logBranchName(ref)
		aliases[name] = append(aliases[name], ref)
	}
	for _, ref := range a.repo().logBranches {
		// Existing navigation may have installed a fixed commit rather than a branch.
		if fixedObjectID(ref) || logSnapshotRef(a.Model.Active().Repository.LogSnapshot, ref) != "" {
			values[ref] = ref
		}
	}
	choices := make([]string, 0, len(aliases)+1)
	if head := a.logHeadRef(); head != "" {
		values["HEAD"] = head
		choices = append(choices, "HEAD")
	}
	for alias, refs := range aliases {
		if len(refs) == 1 {
			values[alias] = refs[0]
			choices = append(choices, alias)
		} else {
			choices = append(choices, refs...)
		}
	}
	slices.SortFunc(choices, comparePopupRefNames)
	return values, choices
}

func (a *Workspace) userEditorValues() (map[string]domain.CommitLogUser, []string) {
	users := a.repositoryLogUsers()
	values := make(map[string]domain.CommitLogUser, len(users))
	byName := make(map[string][]domain.CommitLogUser, len(users))
	for _, user := range users {
		values[logUserLabel(user)] = user
		byName[user.Name] = append(byName[user.Name], user)
	}
	choices := make([]string, 0, len(users)+1)
	if me := a.currentLogUser(); me.Name != "" {
		values["me"] = me
		choices = append(choices, "me")
	}
	for _, user := range users {
		if user.Name != "me" && len(byName[user.Name]) == 1 {
			values[user.Name] = user
		}
		choices = append(choices, logUserLabel(user))
	}
	return values, slices.Compact(choices)
}

func parseLogEditorValues[T comparable](text string, candidates map[string]T) ([]T, error) {
	var values []T
	for line := range strings.SplitSeq(text, "\n") {
		// A full line can also be an exact name that contains a literal '|'.
		if value, ok := candidates[strings.TrimSpace(line)]; ok {
			if !slices.Contains(values, value) {
				values = append(values, value)
			}
			continue
		}
		for item := range strings.SplitSeq(line, "|") {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			value, ok := candidates[item]
			if !ok {
				return nil, fmt.Errorf("%q is unknown or ambiguous. Choose a value from completion", item)
			}
			if !slices.Contains(values, value) {
				values = append(values, value)
			}
		}
	}
	return values, nil
}

func (a *Workspace) applyLogFilterEditor(editor *logFilterEditorState, text string) {
	r := a.repo()
	if r.logFilterEditor != editor {
		return
	}
	var err error
	switch editor.kind {
	case logBranchFilter:
		candidates, _ := a.branchEditorValues()
		var refs []string
		refs, err = parseLogEditorValues(text, candidates)
		if err == nil {
			a.selectLogBranches(refs)
		}
	case logUserFilter:
		candidates, _ := a.userEditorValues()
		var users []domain.CommitLogUser
		users, err = parseLogEditorValues(text, candidates)
		if err == nil {
			err = application.ValidateCommitLogFilters(domain.CommitLogSnapshot{Authors: users})
		}
		if err == nil {
			a.selectLogUsers(users)
		}
	case logPathsFilter:
		paths := parseLogPathEditor(text)
		err = application.ValidateCommitLogFilters(domain.CommitLogSnapshot{Paths: paths})
		if err == nil {
			a.selectLogPaths(paths)
		}
	}
	if err != nil {
		editor.message = err.Error()
		return
	}
	r.logFilterEditor = nil
}

func (a *Workspace) logFilterEditorPopover(c *ui.Context, p tokens, anchor ui.Element) {
	r, editor := a.repo(), a.repo().logFilterEditor
	open := true
	popover := ui.PopoverBase(c.Key(editor), anchor, &open, func(panel ui.Element) {
		width, height := editor.size.constrained(c, logFilterEditorWidth, logFilterEditorHeight)
		logFilterPopoverPanel(panel, p, width, editor.kind.title()+" filter editor").Gap(popupInset).Children(func() {
			label, separators := "Filter by "+strings.ToLower(editor.kind.title()), "| or new lines"
			if editor.kind == logPathsFilter {
				label, separators = "Filter by path", "new lines"
			}
			input := ui.TextAreaBase(c.Key(editor), &editor.text).Height(height-logFilterEditorFooter).FillWidth().Padding(popupInset, popupRowInset).
				Background(p.editor).Border(popupBorder, p.theme.Border).Label(label).AutoFocus().OnChange(func() {
				editor.completing, editor.showAll, editor.message = true, false, ""
			})
			if editor.moveCaret >= 0 {
				input.SetTextSelection(editor.moveCaret, editor.moveCaret)
				editor.moveCaret = -1
			}
			a.logEditorCompletion(c, p, editor, input, panel, width)
			ui.Text(c, "Select one or more values separated with "+separators+", use Ctrl+Enter to finish").
				FillWidth().Padding(0, popupInset).FontSize(p.textSize(smallText)).TextColor(p.theme.TextMuted)
			if editor.kind == logUserFilter {
				a.logFilterDataFeedback(c, p)
			}
			if editor.message != "" {
				ui.Text(c, editor.message).FillWidth().Padding(popupInset).TextColor(p.theme.Danger)
			}
			editor.size.grip(c, width, height, logFilterEditorMinWidth, logFilterEditorHeight)
		})
	})
	if !open && r.logFilterEditor == editor {
		r.logFilterEditor = nil
		if !popover.PressedOutside() {
			anchor.Focus()
		}
	}
}

func (a *Workspace) logEditorCompletion(c *ui.Context, p tokens, editor *logFilterEditorState, input, anchor ui.Element, width float32) {
	canComplete := editor.kind != logPathsFilter
	var matches []string
	var start, end int
	if canComplete && editor.completing && input.Focused() && !input.Composing() {
		_, caret := input.TextAnchorCaret()
		var prefix string
		start, end, prefix = logEditorPrefix(editor.text, caret)
		if prefix != editor.prefix {
			editor.prefix, editor.suggestion = prefix, 0
		}
		if prefix != "" || editor.showAll {
			var choices []string
			if editor.kind == logBranchFilter {
				_, choices = a.branchEditorValues()
			} else {
				_, choices = a.userEditorValues()
			}
			lower := strings.ToLower(prefix)
			for _, choice := range choices {
				if strings.HasPrefix(strings.ToLower(choice), lower) && choice != prefix {
					matches = append(matches, choice)
				}
			}
		}
	}
	if len(matches) != 0 {
		editor.suggestion = min(max(0, editor.suggestion), len(matches)-1)
		open := true
		ui.PopoverBase(c.Key("completion"), anchor, &open, func(panel ui.Element) {
			logFilterPopoverPanel(panel, p, width, editor.kind.title()+" completion").Children(func() {
				editor.completionList.Selected = &editor.suggestion
				editor.completionList.Key = func(i int) any { return matches[i] }
				ui.List(c, &editor.completionList, len(matches), func(i int) {
					ui.ButtonBase(c).Height(rowHeight).FillWidth().Padding(0, popupRowInset).Row().AlignItems(ui.Center).Justify(ui.Start).
						KeepFocus().TabStop(false).Label(matches[i]).OnClick(func() { editor.insertCompletion(editor.text, start, end, matches[i]) }).
						Children(func() { ui.Text(c, matches[i]).SingleLine().Ellipsis("…") })
				}).Height(float32(min(len(matches), logCompletionRows) * rowHeight)).FillWidth().Label("Completion choices")
			})
		})
		if !open {
			editor.completing = false
		}
	}
	input.OnTextKey(func(key ui.TextKey) bool {
		if key.Mods == ui.Cmd && key.Key == ui.KeyEnter {
			editor.completing = false
			a.applyLogFilterEditor(editor, key.Text())
			return true
		}
		if canComplete && key.Mods == ui.Ctrl && key.Key == ui.KeySpace {
			editor.completing, editor.showAll = true, true
			return true
		}
		if key.Mods != 0 || len(matches) == 0 || !editor.completing {
			return false
		}
		switch key.Key {
		case ui.KeyEnter, ui.KeyTab:
			editor.insertCompletion(key.Text(), start, end, matches[editor.suggestion])
			key.SetText(editor.text)
		case ui.KeyDown:
			editor.suggestion = min(editor.suggestion+1, len(matches)-1)
		case ui.KeyUp:
			editor.suggestion = max(editor.suggestion-1, 0)
		default:
			return false
		}
		editor.completionList.ScrollIntoView(editor.suggestion)
		return true
	})
}

// Return the rune offsets of the active value and its prefix before the caret.
func logEditorPrefix(text string, caret int) (start, end int, prefix string) {
	runes := []rune(text)
	separator := func(ch rune) bool { return ch == '|' || ch == '\n' || ch == '\r' }
	caret = min(max(caret, 0), len(runes))
	start, end = caret, caret
	for start > 0 && !separator(runes[start-1]) {
		start--
	}
	for start < caret && unicode.IsSpace(runes[start]) {
		start++
	}
	for end < len(runes) && !separator(runes[end]) {
		end++
	}
	return start, end, string(runes[start:caret])
}

func (editor *logFilterEditorState) insertCompletion(text string, start, end int, choice string) {
	runes := []rune(text)
	start, end = min(start, len(runes)), min(end, len(runes))
	editor.text = string(runes[:start]) + choice + string(runes[end:])
	editor.moveCaret = start + utf8.RuneCountInString(choice)
	editor.completing, editor.message = false, ""
}
