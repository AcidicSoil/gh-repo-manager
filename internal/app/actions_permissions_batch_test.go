package app

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/actions"
)

func TestActionsPermissionsBulkStatusContinuesAfterFailure(t *testing.T) {
	count := 0
	model := actionModel(func(_ context.Context, request actions.Request, repos []string) (actions.Result, error) {
		if request.Kind != actions.ActionsPermissions || request.Value != "status" || len(repos) != 1 {
			t.Fatalf("unexpected request %#v repos=%v", request, repos)
		}
		count++
		if count == 1 {
			return actions.Result{}, errors.New("permission denied")
		}
		return actions.Result{Detail: "Disabled"}, nil
	})
	model = keyUpdate(t, model, tea.Key{Text: "a", Code: 'a'})
	if len(model.selected) < 2 {
		t.Fatal("fixture has fewer than two repositories")
	}
	model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
	model = moveToActionKind(t, model, actions.ActionsPermissions)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	updated, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	model = updated.(Model)
	for cmd != nil {
		updated, next := model.Update(cmd())
		model = updated.(Model)
		cmd = next
	}
	if !model.batchComplete() || count != len(model.selected) {
		t.Fatalf("status batch incomplete: count=%d selected=%d", count, len(model.selected))
	}
	if model.batch[0].Status != batchFailure || model.batch[1].Status != batchSuccess || model.batch[1].Detail != "Disabled" {
		t.Fatalf("batch results=%#v", model.batch)
	}
}
