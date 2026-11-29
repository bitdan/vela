package ui

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"vela/internal/domain"
)

const (
	loadMoreCommits  commandID = "history.load-more-commits"
	cancelLogLoading commandID = "history.cancel-log-loading"
	mainLogPageSize            = 500
)

func (a *Workspace) commitLogDisabled(id commandID) string {
	if id == cancelLogLoading {
		if a.logRead == nil {
			return "No commit log query is running"
		}
		return ""
	}
	if a.ReadRepositoryLog == nil || a.Model.Active().Repository.Root == "" {
		return "Open a local repository"
	}
	if a.repositoryWrite != "" || a.repositoryRead != nil {
		return "Wait for the repository operation to finish"
	}
	if a.logRead != nil {
		return "History is loading"
	}
	if !a.mainLogHasMore() {
		return "All history is loaded"
	}
	return ""
}

func (a *Workspace) mainLogHasMore() bool {
	if a.searchingMainLog() {
		text := &a.repo().logText
		return text.pending || text.more
	}
	return a.Model.Active().Repository.LogHasMore
}

func (a *Workspace) loadMoreCommits() {
	if a.commitLogDisabled(loadMoreCommits) != "" {
		return
	}
	repo := a.Model.Active().Repository
	searching := a.searchingMainLog()
	history, _, _ := a.mainLogHistory()
	offset := len(history)
	snapshot := repo.LogSnapshot
	if searching {
		snapshot = a.mainLogSnapshot(repo)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	request := &readRequest{cancel: cancel}
	a.logRead = request
	a.repo().logError = ""
	a.ReadRepositoryLog(ctx, repo.Root, snapshot, offset, mainLogPageSize, func(page domain.CommitLogPage, err error) {
		if a.logRead != request || a.Model.Active().Repository.Root != repo.Root {
			return
		}
		if err == nil {
			err = ctx.Err()
		}
		stopRead(&a.logRead)
		s, r := a.Model.Active(), a.repo()
		if err != nil {
			r.logError = "Could not load commits · " + err.Error()
			return
		}
		current, _, _ := a.mainLogHistory()
		if len(current) != offset || len(page.Commits) > mainLogPageSize || len(page.Commits) == 0 && page.HasMore {
			r.logError = "Git returned an invalid commit log page; refresh the Log"
			return
		}
		seen := make(map[string]bool, offset+len(page.Commits))
		for _, commit := range current {
			seen[commit.Hash] = true
		}
		for _, commit := range page.Commits {
			if commit.Hash == "" || seen[commit.Hash] {
				r.logError = "Git returned a repeated commit; refresh the Log"
				return
			}
			seen[commit.Hash] = true
		}
		// Keep snapshots captured by other operations immutable.
		history := append(append(make([]domain.Commit, 0, offset+len(page.Commits)), current...), page.Commits...)
		domain.ReconnectCommitLog(history)
		if searching {
			r.logText.commits, r.logText.more, r.logText.pending = history, page.HasMore, false
			r.logText.children = logChildren(history)
			r.logText.graph, r.logText.graphWidth = buildGraph(history), logGraphWidth(history)
			r.lastQuery = ""
			r.detailsBranches.index = -1
			if snapshot.Text.HashOnly && len(history) == 1 {
				a.selectMainLogCommit(0)
				r.logScroll = true
			}
		} else {
			s.Repository.History, s.Repository.LogHasMore = history, page.HasMore
			r.rebuildCommitLog(s.Repository)
		}
	})
}

func logGraphWidth(history []domain.Commit) float32 {
	width := float32(graphWidth)
	for _, commit := range history {
		width = max(width, float32(graphStart+min(commit.Lane, lastGraphLane)*graphStep+graphStart))
	}
	return width
}

func logChildren(history []domain.Commit) [][]int {
	children := make([][]int, len(history))
	for i, commit := range history {
		for _, parent := range commit.Parents {
			children[parent] = append(children[parent], i)
		}
	}
	return children
}

func (a *Workspace) commitLogFooter(c *ui.Context, p tokens) {
	r := a.repo()
	history, _, _ := a.mainLogHistory()
	searching := a.searchingMainLog()
	queryKind := "filtered"
	if r.logText.filter.Text != "" {
		queryKind = "search"
	}
	ui.Column(c).FillWidth().Padding(0, gap).Gap(2).Children(func() {
		if r.logError != "" {
			ui.Text(c, r.logError).FillWidth().SingleLine().Ellipsis("…").Tooltip(r.logError).TextColor(p.theme.Danger)
		}
		ui.Row(c).FillWidth().Gap(gap).AlignItems(ui.Center).Children(func() {
			label := fmt.Sprintf("%d commits loaded", len(history))
			if searching {
				label = fmt.Sprintf("%d %s results loaded", len(history), queryKind)
			} else if a.mainLogHasMore() && (r.logHistoryPath != "" || r.logNoMerges) {
				label += " · local filters use loaded commits"
			}
			ui.Text(c, label).Grow(1).SingleLine().Ellipsis("…").Tooltip(label).TextColor(p.theme.TextMuted)
			if a.logRead != nil {
				progress := "Loading commits…"
				if searching {
					progress = "Filtering commits…"
					if queryKind == "search" {
						progress = "Searching commits…"
					}
				}
				ui.Text(c, progress).TextColor(p.theme.TextMuted)
				a.button(c, cancelLogLoading, "Cancel")
			} else if a.mainLogHasMore() {
				label := "Load More"
				if r.logError != "" {
					label = "Retry"
				} else if searching && r.logText.pending {
					label = "Apply Filter"
					if queryKind == "search" {
						label = "Search"
					}
				}
				a.button(c, loadMoreCommits, label)
			}
		})
	})
}
