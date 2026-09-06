package app

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/actions"
)

type actionCall struct {
	request actions.Request
	repos   []string
}

func actionModel(run ActionRunFunc) Model {
	return NewModelWithServices(browserFixture(), nil, run)
}

func TestActionPaletteRequiresSelectionAndPreservesBrowserState(t *testing.T) {
	model := actionModel(nil)
	model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
	if strings.Contains(model.View().Content, "Bulk Actions") {
		t.Fatalf("action palette opened without selection: %q", model.View().Content)
	}
	if !strings.Contains(model.View().Content, "Press Space to select") {
		t.Fatalf("missing actionable selection guidance: %q", model.View().Content)
	}

	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
	view := model.View().Content
	for _, want := range []string{"Bulk Actions", "Archive", "Delete", "Selected: 1"} {
		if !strings.Contains(view, want) {
			t.Fatalf("palette view missing %q: %q", want, view)
		}
	}
}

func TestActionPaletteCollectsParameterAndShowsReviewCommand(t *testing.T) {
	model := actionModel(nil)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	if !strings.Contains(model.View().Content, "Parameter") || !strings.Contains(model.View().Content, "public") {
		t.Fatalf("visibility parameter view missing: %q", model.View().Content)
	}
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyRight})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	view := model.View().Content
	for _, want := range []string{"Review Action", "Change visibility", "Selected repositories: 1", "Command: gh repo edit alice/alpha --visibility private", "--accept-visibility-change-consequences"} {
		if !strings.Contains(view, want) {
			t.Fatalf("review view missing %q: %q", want, view)
		}
	}
	if strings.Contains(view, "accept-visibilit…") {
		t.Fatalf("review command was truncated instead of wrapped: %q", view)
	}
}

func TestDestructiveActionRequiresSecondConfirmationBeforeRunner(t *testing.T) {
	calls := []actionCall{}
	run := func(_ context.Context, request actions.Request, repos []string) error {
		calls = append(calls, actionCall{request: request, repos: append([]string(nil), repos...)})
		return nil
	}
	model := actionModel(run)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
	deleteIndex := -1
	for i, definition := range actions.Definitions() {
		if definition.Kind == actions.Delete {
			deleteIndex = i
			break
		}
	}
	if deleteIndex < 0 {
		t.Fatal("delete action missing")
	}
	for i := 0; i < deleteIndex; i++ {
		model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
	}
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	if !strings.Contains(model.View().Content, "Review Action") {
		t.Fatalf("delete review missing: %q", model.View().Content)
	}

	updated, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	model = updated.(Model)
	if cmd != nil || len(calls) != 0 || !strings.Contains(model.View().Content, "Confirm Destructive Action") {
		t.Fatalf("delete executed before second confirmation: cmd=%v calls=%d view=%q", cmd != nil, len(calls), model.View().Content)
	}

	updated, cmd = model.Update(tea.KeyPressMsg(tea.Key{Text: "y", Code: 'y'}))
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("destructive confirmation command = nil")
	}
	msg := cmd()
	updated, _ = model.Update(msg)
	model = updated.(Model)
	if len(calls) != 1 || calls[0].request.Kind != actions.Delete || len(calls[0].repos) != 1 || calls[0].repos[0] != "alice/alpha" {
		t.Fatalf("action calls = %#v", calls)
	}
	if strings.Contains(model.View().Content, "Confirm Destructive Action") {
		t.Fatalf("confirmation modal remained after completion: %q", model.View().Content)
	}
}

func TestActionReviewCancellationDoesNotRunMutation(t *testing.T) {
	calls := 0
	model := actionModel(func(_ context.Context, _ actions.Request, _ []string) error {
		calls++
		return nil
	})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEsc})
	if calls != 0 || strings.Contains(model.View().Content, "Review Action") || !strings.Contains(model.View().Content, "Repositories") {
		t.Fatalf("review cancellation failed: calls=%d view=%q", calls, model.View().Content)
	}
}

func TestActionPaletteScrollsInsideShortTerminal(t *testing.T) {
	model := actionModel(nil)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 50, Height: 16})
	model = updated.(Model)
	model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
	for i := 0; i < len(actions.Definitions())-1; i++ {
		model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
	}
	assertViewFits(t, model, 50, 16)
	if !strings.Contains(model.View().Content, "Custom gh argv") {
		t.Fatalf("focused final action is off-screen: %q", model.View().Content)
	}
}

func TestActionReviewKeepsCommandAndControlsInShortTerminal(t *testing.T) {
	model := actionModel(nil)
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 50, Height: 16})
	model = updated.(Model)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})

	view := model.View().Content
	assertViewFits(t, model, 50, 16)
	for _, want := range []string{"Review Action", "--accept-visibility-change-consequences", "[enter] execute", "[esc] cancel"} {
		if !strings.Contains(view, want) {
			t.Fatalf("short review missing %q: %q", want, view)
		}
	}
}

func TestActionPaletteExplainsFocusedActionAndRisk(t *testing.T) {
	model := actionModel(nil)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
	deleteIndex := -1
	for i, definition := range actions.Definitions() {
		if definition.Kind == actions.Delete {
			deleteIndex = i
			break
		}
	}
	for i := 0; i < deleteIndex; i++ {
		model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
	}
	view := model.View().Content
	for _, want := range []string{"[!] Delete", "Selected: 1", "About:", "Permanently delete"} {
		if !strings.Contains(view, want) {
			t.Fatalf("guided palette missing %q: %q", want, view)
		}
	}
}

func TestDeleteConfirmationNamesTargetAndConsequence(t *testing.T) {
	model := actionModel(nil)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
	deleteIndex := -1
	for i, definition := range actions.Definitions() {
		if definition.Kind == actions.Delete {
			deleteIndex = i
			break
		}
	}
	for i := 0; i < deleteIndex; i++ {
		model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
	}
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	view := model.View().Content
	for _, want := range []string{"alice/alpha", "permanently", "cannot be undone", "Press y"} {
		if !strings.Contains(view, want) {
			t.Fatalf("delete confirmation missing %q: %q", want, view)
		}
	}
}

func TestDeleteShortcutOpensReviewForCurrentSelection(t *testing.T) {
	model := actionModel(nil)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	model = keyUpdate(t, model, tea.Key{Text: "d", Code: 'd'})
	view := model.View().Content
	for _, want := range []string{"Review Action", "Action: Delete", "Target: alice/alpha", "gh repo delete alice/alpha --yes"} {
		if !strings.Contains(view, want) {
			t.Fatalf("delete shortcut missing %q: %q", want, view)
		}
	}
}

func TestDeleteShortcutWithoutSelectionExplainsWhatToDo(t *testing.T) {
	model := actionModel(nil)
	model = keyUpdate(t, model, tea.Key{Text: "d", Code: 'd'})
	view := model.View().Content
	if strings.Contains(view, "Review Action") || !strings.Contains(view, "Press Space to select") {
		t.Fatalf("delete shortcut without selection did not guide safely: %q", view)
	}
}

func TestEnterManagesFocusedRepositoryWithoutPreselection(t *testing.T) {
	model := actionModel(nil)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	view := model.View().Content
	for _, want := range []string{"Bulk Actions", "Selected: 1", "Archive", "[!] Delete"} {
		if !strings.Contains(view, want) {
			t.Fatalf("enter manage missing %q: %q", want, view)
		}
	}
	if _, ok := model.selected["alice/alpha"]; !ok {
		t.Fatalf("enter did not select focused repository: %#v", model.selected)
	}
}
