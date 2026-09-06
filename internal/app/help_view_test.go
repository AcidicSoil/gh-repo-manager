package app

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

func TestHelpFitsConstrainedTerminal(t *testing.T) {
	model := NewModel(browserFixture())
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 50, Height: 16})
	model = updated.(Model)
	model = keyUpdate(t, model, tea.Key{Text: "?", Code: '?'})
	assertViewFits(t, model, 50, 16)
	view := model.View().Content
	for _, want := range []string{"Help", "Getting started", "PgUp/PgDn", "actions", "Safety", "quit"} {
		if !strings.Contains(view, want) {
			t.Fatalf("help missing %q: %q", want, view)
		}
	}
}

func TestHelpEscReturnsToBrowser(t *testing.T) {
	model := NewModel(browserFixture())
	model = keyUpdate(t, model, tea.Key{Text: "?", Code: '?'})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEsc})
	if strings.Contains(model.View().Content, "│ Help") {
		t.Fatalf("help remained open after Esc: %q", model.View().Content)
	}
}

func TestStatusLinesFitAndExposeCoreState(t *testing.T) {
	for _, width := range []int{120, 80, 50} {
		model := NewModel(browserFixture())
		updated, _ := model.Update(tea.WindowSizeMsg{Width: width, Height: 24})
		model = updated.(Model)
		lines := model.statusLines()
		if len(lines) != 2 {
			t.Fatalf("status width %d returned %d lines, want 2", width, len(lines))
		}
		joined := strings.Join(lines, " ")
		for _, want := range []string{"Selected", "Search", "help", "actions"} {
			if !strings.Contains(joined, want) {
				t.Fatalf("status width %d missing %q: %#v", width, want, lines)
			}
		}
		for i, line := range lines {
			if got := displayWidth(line); got > width {
				t.Fatalf("status width %d line %d uses %d cells: %q", width, i, got, line)
			}
		}
	}
}

func TestWideStatusIncludesCompleteBrowserState(t *testing.T) {
	model := NewModel(browserFixture())
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	model = updated.(Model)
	status := strings.Join(model.statusLines(), " ")
	for _, want := range []string{"Owner:", "Visible:", "Selected:", "Search:", "Visibility:", "Archived:", "Fork:", "Sort:"} {
		if !strings.Contains(status, want) {
			t.Fatalf("wide status missing %q: %q", want, status)
		}
	}
}

func TestBrowserMouseTargetsVisibleRowAfterScrollAndResize(t *testing.T) {
	data := browserFixture()
	data.Repositories = nil
	for i := 0; i < 20; i++ {
		data.Repositories = append(data.Repositories, github.Repository{
			Owner: "alice",
			Name:  fmt.Sprintf("repo-%02d", i),
		})
	}
	model := NewModel(data)
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 50, Height: 16})
	model = updated.(Model)
	for i := 0; i < 12; i++ {
		model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
	}
	start, _ := model.viewport(model.transformedRepositories())
	want := repositoryKey(model.transformedRepositories()[start])
	updated, _ = model.Update(tea.MouseClickMsg(tea.Mouse{X: 2, Y: model.layout().ListStartY, Button: tea.MouseLeft}))
	model = updated.(Model)
	if _, ok := model.selected[want]; !ok {
		t.Fatalf("click after scroll selected %#v, want %s", model.selected, want)
	}

	updated, _ = model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	model = updated.(Model)
	updated, _ = model.Update(tea.WindowSizeMsg{Width: 50, Height: 16})
	model = updated.(Model)
	updated, _ = model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	model = updated.(Model)
	model.moveTo(15)
	start, _ = model.viewport(model.transformedRepositories())
	want = repositoryKey(model.transformedRepositories()[start])
	updated, _ = model.Update(tea.MouseClickMsg(tea.Mouse{X: 2, Y: model.layout().ListStartY, Button: tea.MouseLeft}))
	model = updated.(Model)
	if _, ok := model.selected[want]; !ok {
		t.Fatalf("click after resize selected %#v, want %s", model.selected, want)
	}
}

func TestHelpQuestionMarkTogglesBackToBrowser(t *testing.T) {
	model := NewModel(browserFixture())
	model = keyUpdate(t, model, tea.Key{Text: "?", Code: '?'})
	model = keyUpdate(t, model, tea.Key{Text: "?", Code: '?'})
	if strings.Contains(model.View().Content, "│ Help") {
		t.Fatalf("help remained open after ?: %q", model.View().Content)
	}
}

func TestWideDetailsTeachFocusedRepositoryActions(t *testing.T) {
	model := NewModel(browserFixture())
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	model = updated.(Model)
	view := model.View().Content
	for _, want := range []string{"Quick actions", "Enter", "Manage this repository", "Space", "Select this repository", "?", "Full help"} {
		if !strings.Contains(view, want) {
			t.Fatalf("guided details missing %q: %q", want, view)
		}
	}
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	view = model.View().Content
	for _, want := range []string{"Selected for action", "Enter", "Manage selection", "g", "Open actions", "d", "Delete selected", "Deselect"} {
		if !strings.Contains(view, want) {
			t.Fatalf("selected guidance missing %q: %q", want, view)
		}
	}
}
