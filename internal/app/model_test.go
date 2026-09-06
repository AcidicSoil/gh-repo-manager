package app

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

func TestLoadingModelUsesDeadlineAndReportsFailure(t *testing.T) {
	model := NewLoadingModel(func(ctx context.Context) (github.Context, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("loader context has no deadline")
		}
		return github.Context{}, context.Canceled
	})

	message := model.Init()()
	if _, ok := message.(LoadFailedMsg); !ok {
		t.Fatalf("Init() message = %T, want LoadFailedMsg", message)
	}
	updated, _ := model.Update(message)
	if !strings.Contains(updated.(Model).View().Content, "Unable to load GitHub context") {
		t.Fatalf("failure view = %q", updated.(Model).View().Content)
	}
}

func TestModelViewAndQuit(t *testing.T) {
	model := NewModel(github.Context{
		CurrentUser:   "alice",
		Organizations: []string{"acme"},
		ActiveOwner:   "alice",
		Repositories: []github.Repository{{
			Owner:       "alice",
			Name:        "dotfiles",
			Description: "Personal config",
			IsPrivate:   true,
			URL:         "https://github.com/alice/dotfiles",
			UpdatedAt:   "2026-08-20T12:00:00Z",
		}},
	})

	view := model.View()
	for _, want := range []string{"gh-repo-manager", "alice", "2 owners", "dotfiles", "private", "https://github.com/alice/dotfiles", "2026-08-20T12:00:00Z"} {
		if !strings.Contains(view.Content, want) {
			t.Errorf("View() does not contain %q: %q", want, view.Content)
		}
	}

	updated, cmd := model.Update(tea.KeyPressMsg(tea.Key{Text: "q"}))
	if cmd == nil {
		t.Fatal("Update(q) command = nil, want quit command")
	}
	if _, ok := updated.(Model); !ok {
		t.Fatalf("Update(q) model = %T, want app.Model", updated)
	}
}
