package ui

import (
	"path"
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"
)

const toggleMarkdownPreview commandID = "editor.toggle-markdown-live-preview"

// Bound the synchronous presentation work independently of the source editor.
const markdownPreviewMaxBytes = 64 * 1024

type markdownEditorProjection struct {
	buffer       *editor.Buffer
	version      uint64
	replacements []markdownReplacement
	headings     []markdownHeading
}

type markdownHeading struct {
	line, level int
}

type markdownReplacement struct {
	editor.Range
	line int
	text string
	task string
}

var markdownListMarker = regexp.MustCompile(`^(?:[-+*]|[0-9]{1,9}[.)])[ \t]+`)

func isMarkdownPath(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".md", ".markdown", ".mkd":
		return true
	}
	return false
}

func markdownPreviewDisabled(entry *tab) string {
	if !isMarkdownPath(entry.path) {
		return "Open a Markdown document"
	}
	if language := entry.code.Buffer.Language(); language == nil || language.Name != "Markdown" {
		return "Select the Markdown file type"
	}
	if entry.code.Buffer.Len() > markdownPreviewMaxBytes {
		return "Live preview supports Markdown documents up to 64 KiB"
	}
	return ""
}

func (entry *tab) prepareMarkdownEditor() {
	doc, state := entry.document, entry.code
	if doc.markdownSource || markdownPreviewDisabled(entry) != "" {
		if entry.markdownRendered {
			state.SetReplacements(nil)
			state.SetLineStyles(nil)
			entry.markdownRendered = false
		}
		return
	}
	buffer := state.Buffer
	version := buffer.Version()
	if doc.markdown.buffer != buffer || doc.markdown.version != version {
		doc.markdown = projectMarkdown(buffer, version)
	}
	selections := state.Selections()
	visibleSource := make([]bool, buffer.LineCount())
	for _, selection := range selections {
		for line, last := buffer.Pos(selection.Start()).Line, buffer.Pos(selection.End()).Line; line <= last; line++ {
			visibleSource[line] = true
		}
	}
	var replacements []editor.Replacement
	for _, mark := range doc.markdown.replacements {
		if !visibleSource[mark.line] {
			replacements = append(replacements, mark.replacement(state))
		}
	}
	var styles []editor.LineStyle
	fontSize := state.Font.Size
	if fontSize <= 0 {
		fontSize = normalText
	}
	for _, heading := range doc.markdown.headings {
		size := fontSize * (2.1 - 0.16*float32(heading.level-1))
		styles = append(styles, editor.LineStyle{Line: heading.line, Font: ui.Font{Size: size, Weight: 700}})
	}
	state.SetReplacements(replacements)
	state.SetLineStyles(styles)
	entry.markdownRendered = true
}

func projectMarkdown(buffer *editor.Buffer, version uint64) markdownEditorProjection {
	source := buffer.String()
	document := parser.Parse(source)
	projection := markdownEditorProjection{buffer: buffer, version: version}
	add := func(start, end int, text, task string) {
		if start < 0 || start >= end || end > len(source) || strings.Contains(source[start:end], "\n") {
			return
		}
		projection.replacements = append(projection.replacements, markdownReplacement{
			Range: editor.Range{Start: start, End: end}, line: buffer.Pos(start).Line, text: text, task: task,
		})
	}
	for index := 1; index < document.Len(); index++ {
		block := document.Block(index)
		switch block.Kind {
		case parser.Heading:
			line := buffer.Pos(block.Start).Line
			projection.headings = append(projection.headings, markdownHeading{line: line, level: block.Level})
			marker := strings.Repeat("#", block.Level)
			if tail, ok := strings.CutPrefix(source[block.Start:block.End], marker); ok && len(tail) > 0 && (tail[0] == ' ' || tail[0] == '\t') {
				content := strings.TrimLeft(tail, " \t")
				add(block.Start, block.End-len(content), "", "")
			}
		case parser.Item:
			tail, _, _ := strings.Cut(source[block.Start:], "\n")
			marker := markdownListMarker.FindString(tail)
			if marker == "" {
				continue
			}
			taskOffset := block.Start + len(marker)
			tail = tail[len(marker):]
			if block.Task != parser.NoTask && len(tail) >= 3 && tail[0] == '[' && tail[2] == ']' {
				add(block.Start, taskOffset+3, "", tail[:3])
			} else if !document.Block(block.Parent).Ordered {
				add(block.Start, block.Start+1, "•", "")
			}
		}
		inlines := document.Inlines(index)
		for i, inline := range inlines {
			start, end := inline.Start, inline.End
			if start < 0 || start >= end || end > len(source) || strings.Contains(source[start:end], "\n") {
				continue
			}
			switch inline.Kind {
			case parser.Code, parser.Emphasis, parser.Strong:
				size := 1
				switch inline.Kind {
				case parser.Strong:
					size = 2
				case parser.Code:
					size = len(source[start:end]) - len(strings.TrimLeft(source[start:end], "`"))
				}
				if size > 0 && end-start > 2*size && source[start:start+size] == source[end-size:end] {
					add(start, start+size, "", "")
					add(end-size, end, "", "")
				}
			case parser.Link:
				if inline.Auto || inline.Next <= i+1 || source[start] != '[' {
					continue
				}
				labelEnd := inlines[inline.Next-1].End
				if labelEnd > start && labelEnd < end && source[labelEnd] == ']' {
					add(start, start+1, "", "")
					add(labelEnd, end, "", "")
				}
			}
		}
	}
	return projection
}

func (mark markdownReplacement) replacement(state *editor.State) editor.Replacement {
	replacement := editor.Replacement{Start: mark.Start, End: mark.End, Text: mark.text}
	if mark.task == "" {
		return replacement
	}
	checked := mark.task != "[ ]"
	label, glyph, next := "Mark Markdown task complete", "☐", "x"
	if checked {
		label, glyph, next = "Mark Markdown task incomplete", "☑", " "
	}
	if state.ReadOnly {
		replacement.Text = glyph
		return replacement
	}
	replacement.Label = label
	replacement.Interactive = true
	replacement.Content = func(c *ui.Context, element ui.Element, current editor.Replacement) {
		element.Children(func() {
			button := ui.ButtonBase(c).Fill().Center().KeepFocus().Label(label).Cursor(ui.CursorPointer)
			button.Children(func() { ui.Text(c, glyph) })
			button.OnClick(func() {
				if !state.ReadOnly && state.Buffer.Slice(current.End-3, current.End) == mark.task {
					state.Buffer.Edit(editor.Edit{Start: current.End - 2, End: current.End - 1, Text: next})
				}
			})
		})
	}
	return replacement
}
