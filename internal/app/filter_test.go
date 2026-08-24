package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

func TestBrowserMetadataFiltersCycle(t *testing.T) {
	data := browserFixture()
	data.Repositories = append(data.Repositories,
		github.Repository{Owner: "alice", Name: "archive", IsArchived: true},
		github.Repository{Owner: "alice", Name: "forked", IsFork: true},
	)
	model := NewModel(data)

	model = keyUpdate(t, model, tea.Key{Text: "v", Code: 'v'})
	if got := model.View().Content; !strings.Contains(got, "Visibility: public") || strings.Contains(got, "beta") {
		t.Fatalf("public filter view = %q", got)
	}
	model = keyUpdate(t, model, tea.Key{Text: "x", Code: 'x'})
	if got := model.View().Content; !strings.Contains(got, "Archived: active") || strings.Contains(got, "archive") {
		t.Fatalf("archive filter view = %q", got)
	}
	model = keyUpdate(t, model, tea.Key{Text: "f", Code: 'f'})
	if got := model.View().Content; !strings.Contains(got, "Fork: source") || strings.Contains(got, "forked") {
		t.Fatalf("fork filter view = %q", got)
	}
}
