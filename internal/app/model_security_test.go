package app

import (
	"strings"
	"testing"

	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

func TestModelViewStripsTerminalControlsFromRemoteText(t *testing.T) {
	view := NewModel(github.Context{
		CurrentUser:   "alice\x1b[31m",
		ActiveOwner:   "alice",
		Organizations: []string{"acme\nspoof"},
		Repositories: []github.Repository{{
			Name:        "repo\x1b]8;;https://example.com\x07",
			Description: "description\nspoof",
		}},
	}).View().Content

	if strings.ContainsRune(view, '\x1b') || strings.ContainsRune(view, '\x07') {
		t.Fatalf("View() contains terminal control characters: %q", view)
	}
	if strings.Contains(view, "description\nspoof") || strings.Contains(view, "acme\nspoof") {
		t.Fatalf("View() contains an injected line break: %q", view)
	}
}
