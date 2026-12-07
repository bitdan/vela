package ui

import (
	"context"
	"slices"
	"strings"
	"testing"

	native "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vela/internal/application"
	"vela/internal/domain"
)

func TestMarkdownEditorProjectsParsedSyntax(t *testing.T) {
	text := "# 项目说明\n\n**粗体**、*斜体*和 `git status`，[链接](docs/note.md)。\n\n+ 要点\n- [ ] Todo\n\n~~~md\n# 原样 **显示**\n- [ ] code\n~~~\n\n\\*escaped\\*\n"
	buffer := editor.NewBuffer(text)
	projection := projectMarkdown(buffer, buffer.Version())
	if !slices.Equal(projection.headings, []markdownHeading{{line: 0, level: 1}}) {
		t.Fatalf("wrong headings: %+v", projection.headings)
	}
	var got []string
	for _, mark := range projection.replacements {
		got = append(got, text[mark.Start:mark.End])
	}
	want := []string{"# ", "**", "**", "*", "*", "`", "`", "[", "](docs/note.md)", "+", "- [ ]"}
	if !slices.Equal(got, want) {
		t.Fatalf("markers = %q, want %q", got, want)
	}
}

func TestMarkdownEditorLivePreview(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			layout := application.DefaultLayout()
			layout.Dark = theme == "dark"
			app := New(application.New(), layout)
			repo := sessionRepository(t.TempDir())
			app.Model.Switch(app.installRepository(repo))
			var saved string
			app.SaveRepositoryFile = func(_ context.Context, r domain.Repository, f domain.File, text string, done func(domain.Repository, domain.File, error, error)) {
				saved, f.New, f.DiskVersion = text, text, "saved"
				done(r, f, nil, nil)
			}
			source := "# Release notes\r\n\r\n**Highlights** and *details* for this release.\r\n\r\n- [ ] Check Windows build\r\n- [x] Review the diff\r\n- See [the guide](docs/guide.md).\r\n\r\n## Build command\r\n\r\n```pwsh\r\ngo build ./cmd/vela\r\n```\r\n"
			file := domain.File{Path: "notes.md", New: source, DiskVersion: "initial"}
			app.openCode("project", file)
			entry := app.activeDocument()
			state := entry.code
			state.GoTo(editor.Pos{Line: 1})
			tester := native.NewTester(app.View, 1440, 900)
			if !entry.markdownRendered || len(state.LineStyles()) != 2 || state.Buffer.Modified() {
				t.Fatal("preview was not rendered for a clean Markdown file")
			}
			exportSessionScreenshot(t, tester, "markdown-live-"+theme)
			state.GoTo(editor.Pos{Line: 2})
			tester.Frame()
			for _, replacement := range state.Replacements() {
				if state.Buffer.Pos(replacement.Start).Line == 2 {
					t.Fatal("caret line did not show source delimiters")
				}
			}
			if err := tester.Click("Mark Markdown task complete"); err != nil {
				t.Fatal(err)
			}
			if !state.Buffer.Modified() || !strings.Contains(state.Buffer.String(), "- [x] Check Windows build") || saved != "" {
				t.Fatal("task toggle did not make a single unsaved edit")
			}
			if err := tester.RightClick("Source editor"); err != nil {
				t.Fatal(err)
			}
			if err := tester.ChooseMenuItem("Markdown Live Preview"); err != nil {
				t.Fatal(err)
			}
			if entry.markdownRendered || len(state.Replacements()) != 0 || len(state.LineStyles()) != 0 || state != entry.code {
				t.Fatal("source mode replaced the editor or retained its projections")
			}
			exportSessionScreenshot(t, tester, "markdown-source-"+theme)
			tester.Key(native.Ctrl, native.KeyZ)
			if content := bufferDiskText(state.Buffer); content != source {
				t.Fatalf("undo changed Markdown source: %q", content)
			}
			tester.Key(native.Ctrl|native.Shift, native.KeyP)
			tester.Type("Toggle Markdown Live Preview")
			tester.Key(0, native.KeyEnter)
			if !entry.markdownRendered {
				t.Fatal("Actions did not restore live preview")
			}
			state.GoTo(editor.Pos{Line: 1})
			tester.Frame()
			if err := tester.Click("Mark Markdown task complete"); err != nil {
				t.Fatal(err)
			}
			tester.Key(native.Ctrl, native.KeyS)
			if want := strings.Replace(source, "- [ ] Check Windows build", "- [x] Check Windows build", 1); saved != want {
				t.Fatalf("Ctrl+S submitted %q, want %q", saved, want)
			}
			app.openCode("revision:fixed", file)
			tester.Frame()
			if history := app.activeDocument(); !history.code.ReadOnly || !history.markdownRendered {
				t.Fatal("historical Markdown should render in a read-only editor")
			}
			if _, clickable := tester.Find("Mark Markdown task complete"); clickable {
				t.Fatal("historical Markdown exposed a writable task")
			}
			app.openCode("project", domain.File{Path: "large.md", New: strings.Repeat("a", markdownPreviewMaxBytes+1)})
			tester.Frame()
			if app.activeDocument().markdownRendered || app.disabledFor(toggleMarkdownPreview, commandTarget{tabID: app.activeDocument().id}) == "" {
				t.Fatal("large Markdown did not fall back to source mode")
			}
		})
	}
}
