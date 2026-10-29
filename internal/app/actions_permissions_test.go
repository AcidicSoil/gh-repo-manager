package app

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/actions"
)

func TestActionsPermissionsStatusRendersPerRepository(t *testing.T) {
	calls := 0
	m := actionModel(func(_ context.Context, req actions.Request, repos []string) (actions.Result, error) {
		calls++
		if req.Kind != actions.ActionsPermissions || req.Value != "status" || len(repos) != 1 || repos[0] != "alice/alpha" {
			t.Fatalf("request=%#v repos=%v", req, repos)
		}
		return actions.Result{Detail: "Enabled"}, nil
	})
	m = keyUpdate(t, m, tea.Key{Code: tea.KeySpace})
	m = keyUpdate(t, m, tea.Key{Text: "g", Code: 'g'})
	m = moveToActionKind(t, m, actions.ActionsPermissions)
	m = keyUpdate(t, m, tea.Key{Code: tea.KeyEnter})
	if m.actionStage != actionParameter || !strings.Contains(m.View().Content, "status") {
		t.Fatalf("missing status parameter %q", m.View().Content)
	}
	m = keyUpdate(t, m, tea.Key{Code: tea.KeyEnter})
	if m.actionStage != actionReview || !strings.Contains(m.View().Content, "--jq .enabled") {
		t.Fatalf("missing status review %q", m.View().Content)
	}
	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = updated.(Model)
	if cmd == nil || m.actionStage != actionResults {
		t.Fatalf("status did not execute without mutation confirmation")
	}
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if calls != 1 || !strings.Contains(m.View().Content, "alice/alpha") || !strings.Contains(m.View().Content, "Enabled") {
		t.Fatalf("result=%q calls=%d", m.View().Content, calls)
	}
}

func TestActionsPermissionsMutationRequiresSeparateConfirmation(t *testing.T) {
	calls := 0
	m := actionModel(func(_ context.Context, req actions.Request, repos []string) (actions.Result, error) {
		calls++
		if req.Kind != actions.ActionsPermissions || req.Value != "enable" {
			t.Fatalf("request=%#v", req)
		}
		return actions.Result{Detail: "Enabled"}, nil
	})
	m = keyUpdate(t, m, tea.Key{Code: tea.KeySpace})
	m = keyUpdate(t, m, tea.Key{Text: "g", Code: 'g'})
	m = moveToActionKind(t, m, actions.ActionsPermissions)
	m = keyUpdate(t, m, tea.Key{Code: tea.KeyEnter})
	m = keyUpdate(t, m, tea.Key{Code: tea.KeyRight})
	m = keyUpdate(t, m, tea.Key{Code: tea.KeyEnter})
	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEnter}))
	m = updated.(Model)
	if cmd != nil || calls != 0 || m.actionStage != actionConfirm || !strings.Contains(m.View().Content, "Confirm GitHub Actions Change") || !strings.Contains(m.View().Content, "enabled") {
		t.Fatalf("mutation ran before confirmation: %q", m.View().Content)
	}
	updated, cmd = m.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyEsc}))
	m = updated.(Model)
	if cmd != nil || calls != 0 || m.actionStage != actionNone {
		t.Fatalf("cancel executed mutation")
	}
}

func TestActionsPermissionsDisableConfirmExecutes(t *testing.T) {
	var requests []actions.Request
	m := actionModel(func(_ context.Context, req actions.Request, _ []string) (actions.Result, error) {
		requests = append(requests, req)
		return actions.Result{Detail: "Disabled"}, nil
	})
	m = keyUpdate(t, m, tea.Key{Code: tea.KeySpace})
	m = keyUpdate(t, m, tea.Key{Text: "g", Code: 'g'})
	m = moveToActionKind(t, m, actions.ActionsPermissions)
	m = keyUpdate(t, m, tea.Key{Code: tea.KeyEnter})
	m = keyUpdate(t, m, tea.Key{Code: tea.KeyRight})
	m = keyUpdate(t, m, tea.Key{Code: tea.KeyRight})
	m = keyUpdate(t, m, tea.Key{Code: tea.KeyEnter})
	m = keyUpdate(t, m, tea.Key{Code: tea.KeyEnter})
	updated, cmd := m.Update(tea.KeyPressMsg(tea.Key{Text: "y", Code: 'y'}))
	m = updated.(Model)
	if cmd == nil {
		t.Fatal("confirmed mutation did not execute")
	}
	updated, _ = m.Update(cmd())
	m = updated.(Model)
	if len(requests) != 1 || requests[0].Value != "disable" || !strings.Contains(m.View().Content, "Disabled") {
		t.Fatalf("requests=%#v view=%q", requests, m.View().Content)
	}
}

func TestActionsPermissionsReviewFitsNarrowTerminal(t *testing.T) {
	m := actionModel(nil)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 50, Height: 16})
	m = updated.(Model)
	m = keyUpdate(t, m, tea.Key{Code: tea.KeySpace})
	m = keyUpdate(t, m, tea.Key{Text: "g", Code: 'g'})
	m = moveToActionKind(t, m, actions.ActionsPermissions)
	m = keyUpdate(t, m, tea.Key{Code: tea.KeyEnter})
	m = keyUpdate(t, m, tea.Key{Code: tea.KeyEnter})
	assertViewFits(t, m, 50, 16)
	if !strings.Contains(m.View().Content, "GitHub Actions") {
		t.Fatalf("review hidden %q", m.View().Content)
	}
}
