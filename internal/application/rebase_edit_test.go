package application

import (
	"strings"
	"testing"

	"vela/internal/domain"
)

func TestInteractiveRebaseEditPlan(t *testing.T) {
	commit := strings.Repeat("a", 40)
	preview := domain.CommitRewritePreview{Selected: []string{commit}, RebaseCommits: []domain.InteractiveRebaseCommit{{Commit: commit}}}
	for _, tt := range []struct {
		name    string
		action  domain.InteractiveRebaseAction
		message string
		valid   bool
	}{
		{name: "first step", action: domain.RebaseEdit, valid: true},
		{name: "replacement message", action: domain.RebaseEdit, message: "new message"},
		{name: "unsupported action", action: "Exec"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateInteractiveRebasePlan(preview, []domain.InteractiveRebaseStep{{Commit: commit, Action: tt.action, Message: tt.message}})
			if (err == nil) != tt.valid {
				t.Fatalf("valid = %v, error = %v", tt.valid, err)
			}
		})
	}
}
