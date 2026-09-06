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

func moveToActionKind(t *testing.T, model Model, kind actions.Kind) Model {
	t.Helper()
	index := -1
	for i, definition := range actions.Definitions() {
		if definition.Kind == kind {
			index = i
			break
		}
	}
	if index < 0 {
		t.Fatalf("action %q missing", kind)
	}
	for i := 0; i < index; i++ {
		model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
	}
	return model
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
	model = moveToActionKind(t, model, actions.Visibility)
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
	run := func(_ context.Context, request actions.Request, repos []string) (actions.Result, error) {
		calls = append(calls, actionCall{request: request, repos: append([]string(nil), repos...)})
		return actions.Result{}, nil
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
	model := actionModel(func(_ context.Context, _ actions.Request, _ []string) (actions.Result, error) {
		calls++
		return actions.Result{}, nil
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
	model = moveToActionKind(t, model, actions.Visibility)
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

func TestDeleteShortcutOpensSafeBackupDeleteReview(t *testing.T) {
	model := actionModel(nil)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	model = keyUpdate(t, model, tea.Key{Text: "d", Code: 'd'})
	view := model.View().Content
	for _, want := range []string{"Review Action", "Action: Backup + delete", "Target: alice/alpha", "Workflow:", "recovery backup"} {
		if !strings.Contains(view, want) {
			t.Fatalf("safe delete shortcut missing %q: %q", want, view)
		}
	}
	if strings.Contains(view, "gh repo delete") {
		t.Fatalf("safe delete review exposed raw-delete path: %q", view)
	}
}

func TestDeleteShortcutAutoSelectsFocusedRepository(t *testing.T) {
	model := actionModel(nil)
	model = keyUpdate(t, model, tea.Key{Text: "d", Code: 'd'})
	view := model.View().Content
	if !strings.Contains(view, "Action: Backup + delete") || !strings.Contains(view, "Target: alice/alpha") {
		t.Fatalf("safe delete shortcut did not select focused repository: %q", view)
	}
}

func TestBackupShortcutAutoSelectsFocusedRepository(t *testing.T) {
	model := actionModel(nil)
	model = keyUpdate(t, model, tea.Key{Text: "b", Code: 'b'})
	view := model.View().Content
	for _, want := range []string{"Review Action", "Action: Backup", "Target: alice/alpha", "verify", "metadata backup"} {
		if !strings.Contains(view, want) {
			t.Fatalf("backup shortcut missing %q: %q", want, view)
		}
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

func TestBackupResultShowsRecoveryPath(t *testing.T) {
	model := actionModel(func(_ context.Context, request actions.Request, repos []string) (actions.Result, error) {
		if request.Kind != actions.Backup || len(repos) != 1 || repos[0] != "alice/alpha" {
			t.Fatalf("backup request = %#v repos=%#v", request, repos)
		}
		return actions.Result{Detail: "Backup: /home/alice/gh-repo-manager-backups/alice--alpha--20260906T080000Z"}, nil
	})
	model = keyUpdate(t, model, tea.Key{Text: "b", Code: 'b'})
	updated, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("backup command = nil")
	}
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	view := model.View().Content
	for _, want := range []string{"Batch Results", "success", "gh-repo-manager-backups", "alice--alpha"} {
		if !strings.Contains(view, want) {
			t.Fatalf("backup result missing %q: %q", want, view)
		}
	}
}

func TestRecreateEmptyRequiresExactlyOneRepository(t *testing.T) {
	model := actionModel(nil)
	model = keyUpdate(t, model, tea.Key{Text: "a", Code: 'a'})
	model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
	model = moveToActionKind(t, model, actions.RecreateEmpty)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	view := model.View().Content
	if !strings.Contains(view, "Bulk Actions") || !strings.Contains(view, "requires exactly one selected repository") {
		t.Fatalf("recreate-empty multi-select validation missing: %q", view)
	}
	if strings.Contains(view, "Confirm Destructive Action") {
		t.Fatalf("recreate-empty advanced with invalid selection: %q", view)
	}
}
