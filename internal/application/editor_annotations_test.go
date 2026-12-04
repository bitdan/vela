package application

import (
	"context"
	"strings"
	"testing"

	"vela/internal/domain"
)

func TestEditorAnnotationsProjectsOnlyProvenRows(t *testing.T) {
	first, second := strings.Repeat("1", 40), strings.Repeat("2", 40)
	query := EditorAnnotationQuery{Root: "repo", Revision: first, Path: "目录/a b.txt", Text: "inserted\nhead\ndup\nkeep\nchanged\ntail"}
	doc := domain.BlameDocument{
		Path: query.Path, Revision: query.Revision,
		Text: "head\r\ndup\r\ndup\r\nkeep\r\ntail",
		Lines: []domain.BlameLine{
			{Line: 1, OriginalLine: 1, Text: "head\r", Commit: first},
			{Line: 2, OriginalLine: 2, Text: "dup\r", Commit: first},
			{Line: 3, OriginalLine: 1, Text: "dup\r", Commit: second},
			{Line: 4, OriginalLine: 2, Text: "keep\r", Commit: second},
			{Line: 5, OriginalLine: 3, Text: "tail", Commit: second},
		},
	}
	read := func(_ context.Context, root, revision, path string) (domain.BlameDocument, error) {
		if root != query.Root || revision != query.Revision || path != query.Path {
			t.Fatalf("unexpected blame query: %q %q %q", root, revision, path)
		}
		return doc, nil
	}
	got, err := ReadEditorAnnotations(context.Background(), query, read)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"", first, "", second, "", second}
	if len(got.Rows) != len(want) {
		t.Fatalf("got %d rows for %d editor lines", len(got.Rows), len(want))
	}
	for i, expected := range want {
		if got.Rows[i].Commit != expected {
			t.Fatalf("row %d commit = %q, want %q", i+1, got.Rows[i].Commit, expected)
		}
	}
	doc.Lines[3].Text = "wrong row"
	if result, err := ReadEditorAnnotations(context.Background(), query, read); err == nil || len(result.Rows) != 0 {
		t.Fatalf("mismatched fixed-revision response accepted: %+v, %v", result, err)
	}
}
