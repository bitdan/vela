package application

import (
	"strings"
	"testing"
	"time"

	"vela/internal/domain"
)

func TestCommitLogFilterValidation(t *testing.T) {
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	valid := domain.CommitLogSnapshot{
		Authors: []domain.CommitLogUser{{Name: "A.* [测试]", Email: "a+test@example.test"}},
		After:   start,
		Before:  start.Add(time.Hour),
		Paths:   []string{"目录/file name.go", "-option.go", "literal[1].go"},
	}
	if err := ValidateCommitLogFilters(valid); err != nil {
		t.Fatalf("valid filters rejected: %v", err)
	}
	invalid := []domain.CommitLogSnapshot{
		{Authors: []domain.CommitLogUser{{Email: "missing-name@example.test"}}},
		{Authors: []domain.CommitLogUser{{Name: "bad\nname"}}},
		{Authors: []domain.CommitLogUser{{Name: strings.Repeat("x", 513)}}},
		{Authors: make([]domain.CommitLogUser, 101)},
		{After: start, Before: start},
		{After: start.Add(time.Hour), Before: start},
		{Paths: []string{"../outside"}},
		{Paths: []string{"/absolute"}},
		{Paths: []string{"C:/absolute"}},
		{Paths: []string{"src\\windows"}},
		{Paths: []string{".git/config"}},
		{Paths: []string{"bad\x00path"}},
		{Paths: make([]string, 1001)},
	}
	for _, snapshot := range invalid {
		if err := ValidateCommitLogFilters(snapshot); err == nil {
			t.Fatalf("invalid filters accepted: %#v", snapshot)
		}
	}
}
