package app

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/actions"
)

func moveToAction(t *testing.T, model Model, kind actions.Kind) Model {
	t.Helper()
	index := -1
	for i, definition := range actions.Definitions() {
		if definition.Kind == kind {
			index = i
			break
		}
	}
	if index < 0 {
		t.Fatalf("action %q not found", kind)
	}
	for i := 0; i < index; i++ {
		model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
	}
	return model
}

func typeText(t *testing.T, model Model, value string) Model {
	t.Helper()
	for _, ch := range value {
		model = keyUpdate(t, model, tea.Key{Text: string(ch), Code: ch})
	}
	return model
}

func TestCustomActionValidatesJSONAndUsesReviewFlow(t *testing.T) {
	calls := []actions.Request{}
	run := func(_ context.Context, request actions.Request, repositories []string) (actions.Result, error) {
		calls = append(calls, request)
		if len(repositories) != 1 || repositories[0] != "alice/alpha" {
			t.Fatalf("repositories = %#v", repositories)
		}
		return actions.Result{}, nil
	}
	model := actionModel(run)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
	model = moveToAction(t, model, actions.Custom)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	if !strings.Contains(model.View().Content, "Custom gh argv") || !strings.Contains(model.View().Content, "JSON array") {
		t.Fatalf("custom input view missing: %q", model.View().Content)
	}

	model = typeText(t, model, `["repo","view"]`)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	if !strings.Contains(model.View().Content, "exactly one {repo}") {
		t.Fatalf("invalid custom template not surfaced: %q", model.View().Content)
	}

	for i := 0; i < len(`["repo","view"]`); i++ {
		model = keyUpdate(t, model, tea.Key{Code: tea.KeyBackspace})
	}
	model = typeText(t, model, `["repo","view","{repo}","--json","name"]`)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	view := model.View().Content
	for _, want := range []string{"Review Action", "Custom gh argv", "Command: gh repo view alice/alpha --json name"} {
		if !strings.Contains(view, want) {
			t.Fatalf("custom review missing %q: %q", want, view)
		}
	}

	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	if !strings.Contains(model.View().Content, "Confirm Destructive Action") {
		t.Fatalf("custom action did not require confirmation: %q", model.View().Content)
	}
	updated, cmd := model.Update(tea.KeyPressMsg(tea.Key{Text: "y", Code: 'y'}))
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("custom action command = nil")
	}
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	if len(calls) != 1 || calls[0].Kind != actions.Custom || len(calls[0].Template) == 0 {
		t.Fatalf("custom runner requests = %#v", calls)
	}
}
