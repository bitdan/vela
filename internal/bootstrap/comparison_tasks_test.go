package bootstrap

import (
	"context"
	"errors"
	"strings"
	"testing"

	"vela/internal/application"
	"vela/internal/domain"
	"vela/internal/ui"
)

func TestG1ComparisonTasksKeepIdenticalRangesIndependent(t *testing.T) {
	a := ui.New(application.NewWorkspace(), application.DefaultLayout())
	var readers []context.Context
	var completions []func(domain.CommitLogPage, error)
	a.ReadRepositoryComparisonCommits = func(ctx context.Context, _ string, _ domain.RevisionComparison, _, _ int, done func(domain.CommitLogPage, error)) {
		readers = append(readers, ctx)
		completions = append(completions, done)
	}
	connectReadTasks(a, func() {})
	oid := strings.Repeat("a", 40)
	comparison := domain.RevisionComparison{Left: oid, Right: oid}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	requests := []context.Context{
		application.WithComparisonReadOwner(ctx, "first tab", false),
		application.WithComparisonReadOwner(context.Background(), "first tab", true),
		application.WithComparisonReadOwner(context.Background(), "second tab", false),
	}
	results := make(map[int]error)
	for i, request := range requests {
		a.ReadRepositoryComparisonCommits(request, "repo", comparison, 0, 100, func(_ domain.CommitLogPage, err error) { results[i] = err })
	}
	if len(readers) != 3 || a.Tasks.ActiveCount() != 3 {
		t.Fatalf("identical ranges from independent views were coalesced: %v", results)
	}
	var duplicate error
	a.ReadRepositoryComparisonCommits(requests[0], "repo", comparison, 0, 100, func(_ domain.CommitLogPage, err error) { duplicate = err })
	if duplicate == nil || len(readers) != 3 {
		t.Fatal("duplicate page within one view was not rejected")
	}
	cancel()
	for _, finish := range completions {
		finish(domain.CommitLogPage{}, nil)
	}
	if !errors.Is(results[0], context.Canceled) || results[1] != nil || results[2] != nil || a.Tasks.ActiveCount() != 0 {
		t.Fatalf("canceling a view affected independent comparison ranges: %v", results)
	}
}
