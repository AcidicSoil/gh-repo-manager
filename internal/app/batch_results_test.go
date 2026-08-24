package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/actions"
)

func TestBulkExecutionContinuesAfterRepositoryFailureAndShowsResults(t *testing.T) {
	calls := []string{}
	run := func(_ context.Context, _ actions.Request, repositories []string) error {
		if len(repositories) != 1 {
			t.Fatalf("runner repositories = %#v, want exactly one", repositories)
		}
		repository := repositories[0]
		calls = append(calls, repository)
		if repository == "alice/beta" {
			return errors.New("permission denied")
		}
		return nil
	}

	model := actionModel(run)
	model = keyUpdate(t, model, tea.Key{Text: "a", Code: 'a'})
	model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter}) // archive -> review

	updated, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("first batch command = nil")
	}
	view := model.View().Content
	for _, want := range []string{"Batch Results", "alice/alpha", "running", "alice/beta", "queued", "alice/gamma"} {
		if !strings.Contains(view, want) {
			t.Fatalf("initial batch view missing %q: %q", want, view)
		}
	}

	for cmd != nil {
		msg := cmd()
		updated, cmd = model.Update(msg)
		model = updated.(Model)
	}

	if got := strings.Join(calls, ","); got != "alice/alpha,alice/beta,alice/gamma" {
		t.Fatalf("runner calls = %q", got)
	}
	view = model.View().Content
	for _, want := range []string{"alice/alpha", "success", "alice/beta", "failure", "alice/gamma", "Success: 2", "Failed: 1"} {
		if !strings.Contains(view, want) {
			t.Fatalf("final batch view missing %q: %q", want, view)
		}
	}

	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEsc})
	view = model.View().Content
	if strings.Contains(view, "Batch Results") || !strings.Contains(view, "Selected: 3") || !strings.Contains(view, "Owner: alice") {
		t.Fatalf("batch dismissal did not preserve browser state: %q", view)
	}
}
