package application

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"vela/internal/domain"
)

type EditorAnnotationQuery struct {
	Root, Revision, Path, Text string
}

const (
	MaxEditorAnnotationBytes = 2 << 20
	MaxEditorAnnotationLines = 20000
)

type EditorAnnotations struct {
	// Rows are indexed by the zero-based editor line. Empty entries have no attribution.
	Rows []domain.BlameLine
}

// ReadEditorAnnotations projects a fixed revision's blame onto an editor snapshot.
func ReadEditorAnnotations(ctx context.Context, q EditorAnnotationQuery, read func(context.Context, string, string, string) (domain.BlameDocument, error)) (EditorAnnotations, error) {
	if err := ctx.Err(); err != nil {
		return EditorAnnotations{}, err
	}
	if q.Root == "" || q.Path == "" || ValidateCommitRangeSelection([]string{q.Revision}, 1) != nil {
		return EditorAnnotations{}, errors.New("select a committed file and revision")
	}
	if err := validateEditorAnnotationText(q.Text); err != nil {
		return EditorAnnotations{}, err
	}
	doc, err := read(ctx, q.Root, q.Revision, q.Path)
	if err != nil {
		return EditorAnnotations{}, err
	}
	if err := ctx.Err(); err != nil {
		return EditorAnnotations{}, err
	}
	if doc.Path != q.Path || doc.Revision != q.Revision {
		return EditorAnnotations{}, errors.New("annotations refer to another file or revision")
	}
	if err := validateEditorAnnotationText(doc.Text); err != nil {
		return EditorAnnotations{}, err
	}
	base := annotationFileRows(strings.SplitAfter(doc.Text, "\n"))
	if len(doc.Lines) != len(base) {
		return EditorAnnotations{}, errors.New("annotation line count differs from the committed file")
	}
	for i, line := range doc.Lines {
		if line.Line != i+1 || line.OriginalLine < 1 || line.Commit == "" || line.Text != strings.TrimSuffix(base[i], "\n") {
			return EditorAnnotations{}, errors.New("annotation row differs from the committed file")
		}
		// Editor snapshots use LF. Keep the terminator in comparisons so final-newline edits are visible.
		if strings.HasSuffix(base[i], "\r\n") {
			base[i] = strings.TrimSuffix(base[i], "\r\n") + "\n"
		}
	}
	editorRows := strings.SplitAfter(strings.ReplaceAll(q.Text, "\r\n", "\n"), "\n")
	result := EditorAnnotations{Rows: make([]domain.BlameLine, len(editorRows))}
	projectEditorAnnotationRows(result.Rows, doc.Lines, base, annotationFileRows(editorRows))
	if err := ctx.Err(); err != nil {
		return EditorAnnotations{}, err
	}
	return result, nil
}

func validateEditorAnnotationText(text string) error {
	if len(text) > MaxEditorAnnotationBytes || strings.Count(text, "\n")+1 > MaxEditorAnnotationLines || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return errors.New("annotations need UTF-8 text within 2 MiB and 20,000 editor lines")
	}
	return nil
}

// annotationFileRows excludes the editor-only empty row after the last terminator.
func annotationFileRows(rows []string) []string {
	if rows[len(rows)-1] == "" {
		return rows[:len(rows)-1]
	}
	return rows
}

func projectEditorAnnotationRows(result, blame []domain.BlameLine, base, current []string) {
	if slices.Equal(base, current) {
		copy(result, blame)
		return
	}
	baseUnique := uniqueAnnotationRows(base)
	currentUnique := uniqueAnnotationRows(current)
	type anchor struct{ base, current int }
	anchors := make([]anchor, 0, min(len(base), len(current)))
	for i, line := range current {
		if n := baseUnique[line]; n > 0 && currentUnique[line] > 0 {
			anchors = append(anchors, anchor{base: n - 1, current: i})
		}
	}
	// A row that crosses another anchor may have moved. Exclude both ends of every crossing.
	minAfter := len(base)
	crossesLater := make([]bool, len(anchors))
	for i := len(anchors) - 1; i >= 0; i-- {
		crossesLater[i] = anchors[i].base >= minAfter
		minAfter = min(minAfter, anchors[i].base)
	}
	maxBefore := -1
	baseStart, currentStart := 0, 0
	for i, a := range anchors {
		crossesEarlier := a.base <= maxBefore
		maxBefore = max(maxBefore, a.base)
		if crossesLater[i] || crossesEarlier {
			continue
		}
		if slices.Equal(base[baseStart:a.base], current[currentStart:a.current]) {
			copy(result[currentStart:a.current], blame[baseStart:a.base])
		}
		result[a.current] = blame[a.base]
		baseStart, currentStart = a.base+1, a.current+1
	}
	if slices.Equal(base[baseStart:], current[currentStart:]) {
		copy(result[currentStart:], blame[baseStart:])
	}
}

// uniqueAnnotationRows stores a one-based position, or zero for repeated or absent text.
func uniqueAnnotationRows(rows []string) map[string]int {
	positions := make(map[string]int, len(rows))
	for i, row := range rows {
		if _, exists := positions[row]; exists {
			positions[row] = 0
		} else {
			positions[row] = i + 1
		}
	}
	return positions
}
