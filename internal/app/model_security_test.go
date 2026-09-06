package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

func TestModelViewStripsTerminalControlsFromRemoteText(t *testing.T) {
	model := NewModel(github.Context{
		CurrentUser:   "alice\x1b[31m",
		ActiveOwner:   "alice",
		Organizations: []string{"acme\nspoof"},
		Repositories: []github.Repository{{
			Owner:       "alice",
			Name:        "repo\x1b]8;;https://example.com\x07",
			Description: "description\nspoof",
		}},
	})
	model.theme = theme{} // isolate untrusted text sanitization from renderer-owned ANSI styling
	view := model.View().Content

	if strings.ContainsRune(view, '\x1b') || strings.ContainsRune(view, '\x07') {
		t.Fatalf("View() contains terminal control characters: %q", view)
	}
	if strings.Contains(view, "description\nspoof") || strings.Contains(view, "acme\nspoof") {
		t.Fatalf("View() contains an injected line break: %q", view)
	}
}

func TestUnicodeRemoteTextStaysSanitizedAndWithinBounds(t *testing.T) {
	model := NewModel(github.Context{
		CurrentUser: "alice",
		ActiveOwner: "alice",
		Repositories: []github.Repository{{
			Owner:       "alice",
			Name:        "界界界-repo\x1b[31m",
			Description: "説明\nspoof\x07界界界界界界界界界界",
			URL:         "https://example.com/界界界界界界界界界界界界界界界界",
		}},
	})
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 50, Height: 16})
	model = updated.(Model)
	model.theme = theme{} // isolate untrusted text sanitization from renderer-owned ANSI styling
	view := model.View().Content
	if strings.ContainsRune(view, '\x1b') || strings.ContainsRune(view, '\x07') || strings.Contains(view, "説明\nspoof") {
		t.Fatalf("sanitization failed: %q", view)
	}
	assertViewFits(t, model, 50, 16)
}
