package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"vela/internal/application"
	"vela/internal/domain"
)

const (
	showBlame         commandID = "editor.show-blame"
	closeAnnotations  commandID = "editor.close-annotations"
	annotationDetails commandID = "editor.annotation-details"
)

type editorAnnotation struct {
	root, revision, path string
	buffer               *editor.Buffer
	version              uint64
	owner                *editorDocument
	request              *readRequest
	rows                 []domain.BlameLine
	gutterRows           []blameGutterRow
	status               string
	messages             map[string]string
}

type annotationHoverRead struct {
	owner  *editorAnnotation
	commit string
	cancel context.CancelFunc
}

func (a *Workspace) annotationEntry(t commandTarget) *tab {
	r := a.repo()
	if r.mergeActive != "" || r.preview != nil {
		return nil
	}
	if r.active < 0 || r.active >= len(r.tabs) {
		return nil
	}
	entry := &r.tabs[r.active]
	if split := r.split; split != nil && split.code != nil {
		if t.editorState == split.code || t.editorState == nil && (t.tabID == "" && a.focusedEditor == split.code || r.splitMoved && split.id == entry.id) {
			entry = split
		}
	}
	if entry.code == nil ||
		(t.tabID != "" && t.tabID != entry.id) || (t.editorState != nil && t.editorState != entry.code) ||
		(t.file.Path != "" && t.file.Path != entry.path) {
		return nil
	}
	if t.source != "" && t.source != entry.source && a.blameRevision(t) != a.annotationRevision(entry) {
		return nil
	}
	return entry
}

func (a *Workspace) annotationRevision(entry *tab) string {
	if entry.source == "project" {
		return a.Model.Active().Repository.Head
	}
	if revision, ok := strings.CutPrefix(entry.source, "revision:"); ok {
		return revision
	}
	return ""
}

func annotationPathDisabled(repo domain.Repository, path string) string {
	if f, ok := matchFile(repo.Working, path); ok {
		switch f.Status {
		case "?":
			return "Untracked files have no Git annotations"
		case "A", "R", "C":
			return "File is not present in HEAD"
		case "U":
			return "Resolve file conflicts before annotating"
		}
	}
	if f, ok := matchFile(repo.Staged, path); ok {
		switch f.Status {
		case "A", "R", "C", "D":
			return "File is not present in HEAD"
		}
	}
	if _, ok := matchFile(repo.Project, path); !ok {
		return "File is not present in the Git project snapshot"
	}
	return ""
}

func (a *Workspace) annotationState(entry *tab) *editorAnnotation {
	if entry == nil || entry.document == nil || entry.code == nil {
		return nil
	}
	s := entry.document.annotation
	if s == nil || s.root != a.Model.Active().Repository.Root || s.path != entry.path ||
		s.revision != a.annotationRevision(entry) || s.buffer != entry.code.Buffer {
		return nil
	}
	return s
}

func isAnnotationCommand(id commandID) bool {
	return id == showBlame || id == closeAnnotations || id == annotationDetails
}

func (a *Workspace) annotationDisabled(id commandID, t commandTarget) string {
	entry := a.annotationEntry(t)
	s := a.annotationState(entry)
	if id == closeAnnotations || (id == showBlame && s != nil) {
		if s == nil {
			return "No annotations are open"
		}
		return ""
	}
	repo := a.Model.Active().Repository
	if repo.Root == "" {
		return "Open a local Git repository"
	}
	if entry == nil {
		if id == showBlame && t.file.Path != "" && (t.source == "project" || t.source == "working" || t.source == "staged") {
			if reason := annotationPathDisabled(repo, t.file.Path); reason != "" {
				return reason
			}
		}
		return "Open this file in the source editor"
	}
	if id == annotationDetails {
		if a.ReadRepositoryLog == nil || s == nil || t.annotation != s || s.line(t.index).Commit == "" {
			return "Select an attributed line"
		}
		return ""
	}
	if !fixedObjectID(a.annotationRevision(entry)) {
		return "Select a committed source file"
	}
	if entry.source == "project" {
		if reason := annotationPathDisabled(repo, entry.path); reason != "" {
			return reason
		}
	}
	if a.repositoryRead != nil || a.repositoryWrite != "" {
		return "Wait for the current repository task"
	}
	if a.ReadEditorAnnotations == nil {
		return "Git annotations are unavailable"
	}
	if buffer := entry.code.Buffer; buffer.Len() > application.MaxEditorAnnotationBytes || buffer.LineCount() > application.MaxEditorAnnotationLines {
		return "Git annotations support up to 2 MiB and 20,000 editor lines"
	}
	return ""
}

func (s *editorAnnotation) line(index int) domain.BlameLine {
	if s.buffer.Version() != s.version || index < 0 || index >= len(s.rows) {
		return domain.BlameLine{}
	}
	return s.rows[index]
}

func (a *Workspace) runAnnotation(id commandID, t commandTarget) {
	entry := a.annotationEntry(t)
	if s := a.annotationState(entry); s != nil {
		if id == annotationDetails {
			a.openLineCommitDetails(s.root, s.path, s.line(t.index).Commit)
			return
		}
		a.stopAnnotationRead()
		a.stopAnnotationHover()
		entry.document.annotation = nil
		return
	}
	a.stopAnnotationRead()
	a.stopAnnotationHover()
	if entry.document == nil {
		entry.document = &editorDocument{}
	}
	buffer := entry.code.Buffer
	s := &editorAnnotation{root: a.Model.Active().Repository.Root, revision: a.annotationRevision(entry), path: entry.path,
		buffer: buffer, version: buffer.Version(), owner: entry.document, status: "Loading Git annotations…"}
	entry.document.annotation, a.annotationRead = s, s
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	s.request = &readRequest{cancel: cancel}
	query := application.EditorAnnotationQuery{Root: s.root, Revision: s.revision, Path: s.path, Text: buffer.String()}
	navigation := a.repositoryNavigation
	t.editorState = entry.code
	a.ReadEditorAnnotations(ctx, query, func(result application.EditorAnnotations, err error) {
		if a.annotationRead != s {
			return
		}
		if a.repositoryNavigation != navigation || a.annotationState(a.annotationEntry(t)) != s {
			a.stopAnnotationRead()
			return
		}
		if err == nil {
			err = ctx.Err()
		}
		stopRead(&s.request)
		a.annotationRead = nil
		s.status = ""
		switch {
		case s.buffer.Version() != s.version:
			return
		case errors.Is(err, context.Canceled):
			s.status = "Git annotations canceled"
		case errors.Is(err, context.DeadlineExceeded):
			s.status = "Git annotations timed out"
		case err != nil:
			s.status = "Could not load Git annotations"
		default:
			s.rows = result.Rows
			s.gutterRows = annotationGutterRows(s.rows)
			if !slices.ContainsFunc(s.rows, func(line domain.BlameLine) bool { return line.Commit != "" }) {
				s.status = "No committed lines to annotate"
			}
		}
	})
}

func (a *Workspace) stopAnnotationRead() {
	if s := a.annotationRead; s != nil {
		stopRead(&s.request)
		if s.owner.annotation == s {
			s.owner.annotation = nil
		}
		a.annotationRead = nil
	}
}

func annotationTarget(entry *tab) commandTarget {
	return commandTarget{tabID: entry.id, editorState: entry.code, source: entry.source, file: entry.file}
}

func (a *Workspace) annotationToggleMenu(m *ui.Menu, target commandTarget) {
	a.menuNamed(m, showBlame, target, commandLabel(showBlame), "").Checked(a.annotationState(a.annotationEntry(target)) != nil)
}

func annotationGutterRows(lines []domain.BlameLine) []blameGutterRow {
	commitDates := make(map[string]int64)
	ages := make(map[int64]int)
	var dates []int64
	for _, line := range lines {
		if line.Commit == "" {
			continue
		}
		if _, known := commitDates[line.Commit]; known {
			continue
		}
		date := line.CommittedAt
		if date.IsZero() {
			date = line.AuthoredAt
		}
		epoch := date.Unix()
		commitDates[line.Commit] = epoch
		if _, known := ages[epoch]; !known {
			ages[epoch] = 0
			dates = append(dates, epoch)
		}
	}
	slices.Sort(dates)
	for i, date := range dates {
		ages[date] = i * (blameAgeBands - 1) / max(1, len(dates)-1)
	}
	rows := make([]blameGutterRow, len(lines))
	for i, line := range lines {
		if line.Commit != "" {
			rows[i] = blameGutterRow{text: line.AuthoredAt.Format("2006/01/02") + " " + strings.Join(strings.Fields(line.Author), " "), age: ages[commitDates[line.Commit]]}
		}
	}
	return rows
}

func (a *Workspace) annotationGutter(entry *tab) *blameGutter {
	s := a.annotationState(entry)
	if s == nil {
		return nil
	}
	target := annotationTarget(entry)
	g := &blameGutter{menu: func(m *ui.Menu) { a.menu(m, closeAnnotations, target) }}
	if s.buffer.Version() != s.version {
		return g
	}
	g.rows = s.gutterRows
	g.open = func(line int) {
		t := target
		t.index, t.annotation = line, s
		a.run(annotationDetails, t)
	}
	g.hover = func(line int) { a.hoverAnnotation(s, target, line) }
	g.tooltipFor = func(index int) string {
		line := s.line(index)
		if line.Commit == "" {
			return ""
		}
		message := s.messages[line.Commit]
		if message == "" {
			message = line.Summary
		}
		return line.Commit + "\n" + line.Author + " · " + line.AuthoredAt.Format("2006/01/02 15:04 UTC") + "\n\n" + message
	}
	return g
}

func (a *Workspace) annotationStatus() string {
	s := a.annotationState(a.annotationEntry(commandTarget{}))
	if s == nil {
		return ""
	}
	if s.version != s.buffer.Version() {
		return "Editor changed. Reopen Git annotations to refresh"
	}
	return s.status
}

func (a *Workspace) hoverAnnotation(s *editorAnnotation, target commandTarget, index int) {
	if a.ReadAnnotationCommit == nil || a.annotationState(a.annotationEntry(target)) != s {
		return
	}
	line := s.line(index)
	if line.Commit == "" || a.annotationHover != nil && a.annotationHover.owner == s && a.annotationHover.commit == line.Commit {
		return
	}
	a.stopAnnotationHover()
	if _, known := s.messages[line.Commit]; known {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	request := &annotationHoverRead{owner: s, commit: line.Commit, cancel: cancel}
	a.annotationHover = request
	a.ReadAnnotationCommit(ctx, s.root, line.Commit, func(commit domain.Commit, err error) {
		if a.annotationHover != request {
			return
		}
		defer a.stopAnnotationHover()
		if ctx.Err() != nil || a.annotationState(a.annotationEntry(target)) != s || s.line(index).Commit != line.Commit {
			return
		}
		if s.messages == nil || len(s.messages) >= 64 {
			s.messages = make(map[string]string)
		}
		if err != nil || commit.Hash != line.Commit {
			s.messages[line.Commit] = ""
			return
		}
		message := strings.TrimSpace(commit.Subject + "\n\n" + commit.Body)
		if runes := []rune(message); len(runes) > 2000 {
			message = string(runes[:2000]) + "…"
		}
		s.messages[line.Commit] = message
	})
}

func (a *Workspace) stopAnnotationHover() {
	if request := a.annotationHover; request != nil {
		request.cancel()
		a.annotationHover = nil
	}
}
