package app

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/github"
	"github.com/charmbracelet/x/ansi"
)

func browserFixture() github.Context {
	return github.Context{
		CurrentUser:   "alice",
		Organizations: []string{"acme"},
		ActiveOwner:   "alice",
		Repositories: []github.Repository{
			{Owner: "alice", Name: "alpha", Description: "first", IsPrivate: false, URL: "https://github.com/alice/alpha"},
			{Owner: "alice", Name: "beta", Description: "second", IsPrivate: true, URL: "https://github.com/alice/beta"},
			{Owner: "alice", Name: "gamma", Description: "third", IsPrivate: false, URL: "https://github.com/alice/gamma"},
		},
	}
}

func TestTransformedRepositoriesScopesToActiveOwner(t *testing.T) {
	model := NewModel(github.Context{
		ActiveOwner: "alice",
		Repositories: []github.Repository{
			{Owner: "alice", Name: "kept"},
			{Owner: "bob", Name: "excluded"},
		},
	})

	got := model.transformedRepositories()
	if len(got) != 1 || got[0].Owner != "alice" {
		t.Fatalf("transformed repositories = %#v, want only alice", got)
	}
}

func keyUpdate(t *testing.T, model Model, key tea.Key) Model {
	t.Helper()
	updated, _ := model.Update(tea.KeyPressMsg(key))
	next, ok := updated.(Model)
	if !ok {
		t.Fatalf("updated model = %T, want Model", updated)
	}
	return next
}

func TestBrowserSelectionPersistsAcrossPlainSearch(t *testing.T) {
	model := NewModel(browserFixture())
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})

	model = keyUpdate(t, model, tea.Key{Text: "/", Code: '/'})
	for _, ch := range "gamma" {
		model = keyUpdate(t, model, tea.Key{Text: string(ch), Code: ch})
	}
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})

	view := model.View().Content
	if !strings.Contains(view, "gamma") || strings.Contains(view, "alpha\n") || strings.Contains(view, "beta\n") {
		t.Fatalf("filtered view = %q", view)
	}
	if !strings.Contains(view, "Visible: 1") || !strings.Contains(view, "Selected: 2") {
		t.Fatalf("counts missing from view: %q", view)
	}
}

func TestBrowserRegexValidationIsNonFatal(t *testing.T) {
	model := NewModel(browserFixture())
	model = keyUpdate(t, model, tea.Key{Text: "r", Code: 'r'})
	for _, ch := range "[" {
		model = keyUpdate(t, model, tea.Key{Text: string(ch), Code: ch})
	}
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	if !strings.Contains(model.View().Content, "Invalid regex") {
		t.Fatalf("invalid regex not surfaced: %q", model.View().Content)
	}
}

func TestBrowserOwnerSwitchReloadsRepositoriesAndKeepsSelection(t *testing.T) {
	loader := func(_ context.Context, owner string) ([]github.Repository, error) {
		if owner != "acme" {
			t.Fatalf("owner = %q, want acme", owner)
		}
		return []github.Repository{{Owner: "acme", Name: "service", URL: "https://github.com/acme/service"}}, nil
	}
	model := NewModelWithOwnerLoader(browserFixture(), loader)
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	updated, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyTab}))
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("owner switch command = nil")
	}
	model = keyUpdate(t, model, tea.Key{})
	msg := cmd()
	updated, _ = model.Update(msg)
	model = updated.(Model)
	view := model.View().Content
	if !strings.Contains(view, "Owner: acme") || !strings.Contains(view, "service") || !strings.Contains(view, "Selected: 1") {
		t.Fatalf("owner-switched view = %q", view)
	}
}

func TestBrowserLoadedViewHasTwoPaneChrome(t *testing.T) {
	model := NewModel(browserFixture())
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	view := updated.(Model).View().Content
	for _, want := range []string{"Repositories", "Details", "│", "Visible: 3", "Selected: 0"} {
		if !strings.Contains(view, want) {
			t.Errorf("view missing %q: %q", want, view)
		}
	}
}

func TestBrowserMouseClickTogglesVisibleRepository(t *testing.T) {
	model := NewModel(browserFixture())
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	model = updated.(Model)
	updated, _ = model.Update(tea.MouseClickMsg(tea.Mouse{X: 2, Y: 2, Button: tea.MouseLeft}))
	model = updated.(Model)
	if !strings.Contains(model.View().Content, "Selected: 1") {
		t.Fatalf("mouse click did not toggle repository: %q", model.View().Content)
	}
}

func TestBrowserSearchDialogIsCentered(t *testing.T) {
	model := NewModel(browserFixture())
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	model = updated.(Model)
	model = keyUpdate(t, model, tea.Key{Text: "/", Code: '/'})
	lines := strings.Split(model.View().Content, "\n")
	found := false
	for _, line := range lines {
		plain := ansi.Strip(line)
		if strings.Contains(plain, "│ Search") {
			found = true
			if len(plain)-len(strings.TrimLeft(plain, " ")) == 0 {
				t.Fatalf("dialog line not centered: %q", line)
			}
		}
	}
	if !found {
		t.Fatalf("search dialog missing: %q", model.View().Content)
	}
}

func TestBrowserViewportFollowsCursorWithinTerminalHeight(t *testing.T) {
	data := browserFixture()
	data.Repositories = nil
	for i := 0; i < 12; i++ {
		data.Repositories = append(data.Repositories, github.Repository{Owner: "alice", Name: fmt.Sprintf("repo-%02d", i)})
	}
	model := NewModel(data)
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 100, Height: 12})
	model = updated.(Model)
	for i := 0; i < 10; i++ {
		model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
	}
	view := model.View().Content
	if !strings.Contains(view, "repo-10") {
		t.Fatalf("focused repo missing after scroll: %q", view)
	}
	if strings.Contains(view, "repo-00") {
		t.Fatalf("viewport did not scroll: %q", view)
	}
}

func TestBrowserFailedOwnerSwitchRetriesSameOwner(t *testing.T) {
	calls := []string{}
	loader := func(_ context.Context, owner string) ([]github.Repository, error) {
		calls = append(calls, owner)
		return nil, errors.New("network unavailable")
	}
	model := NewModelWithOwnerLoader(browserFixture(), loader)
	updated, cmd := model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyTab}))
	model = updated.(Model)
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	_, cmd = model.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyTab}))
	if cmd == nil {
		t.Fatal("retry owner command = nil")
	}
	_ = cmd()
	if want := []string{"acme", "acme"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("owner load calls = %#v, want %#v", calls, want)
	}
}

func TestBrowserSelectAllVisibleAndClear(t *testing.T) {
	model := NewModel(browserFixture())
	model = keyUpdate(t, model, tea.Key{Text: "/", Code: '/'})
	model = keyUpdate(t, model, tea.Key{Text: "a", Code: 'a'})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	model = keyUpdate(t, model, tea.Key{Text: "a", Code: 'a'})
	if !strings.Contains(model.View().Content, "Selected: 3") {
		t.Fatalf("select-all failed: %q", model.View().Content)
	}
	model = keyUpdate(t, model, tea.Key{Text: "c", Code: 'c'})
	if !strings.Contains(model.View().Content, "Selected: 0") {
		t.Fatalf("clear failed: %q", model.View().Content)
	}
}
