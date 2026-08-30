package app

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

func sortedFixture() github.Context {
	return github.Context{
		CurrentUser: "alice",
		ActiveOwner: "alice",
		Repositories: []github.Repository{
			{Owner: "alice", Name: "zeta", UpdatedAt: "2026-08-03T00:00:00Z", IsPrivate: true, IsArchived: true, IsFork: true},
			{Owner: "alice", Name: "Alpha", UpdatedAt: "", IsPrivate: false, IsArchived: false, IsFork: false},
			{Owner: "alice", Name: "alpha", UpdatedAt: "2026-08-02T00:00:00Z", IsPrivate: false, IsArchived: true, IsFork: false},
			{Owner: "alice", Name: "beta", UpdatedAt: "2026-08-01T00:00:00Z", IsPrivate: true, IsArchived: false, IsFork: true},
		},
	}
}

func repositoryKeys(repositories []github.Repository) []string {
	keys := make([]string, len(repositories))
	for i, repository := range repositories {
		keys[i] = repositoryKey(repository)
	}
	return keys
}

func TestRepositorySortDefaultsToNameAscending(t *testing.T) {
	model := NewModel(sortedFixture())
	got := repositoryKeys(model.transformedRepositories())
	want := []string{"alice/Alpha", "alice/alpha", "alice/beta", "alice/zeta"}
	if !equalStrings(got, want) {
		t.Fatalf("default order = %#v, want %#v", got, want)
	}
}

func TestRepositorySortFieldsAndDirections(t *testing.T) {
	tests := []struct {
		name      string
		field     sortField
		direction sortDirection
		first     string
		last      string
	}{
		{"name asc", sortName, sortAscending, "alice/Alpha", "alice/zeta"},
		{"name desc", sortName, sortDescending, "alice/zeta", "alice/alpha"},
		{"updated asc", sortUpdated, sortAscending, "alice/Alpha", "alice/zeta"},
		{"updated desc", sortUpdated, sortDescending, "alice/zeta", "alice/Alpha"},
		{"visibility asc", sortVisibility, sortAscending, "alice/Alpha", "alice/zeta"},
		{"visibility desc", sortVisibility, sortDescending, "alice/beta", "alice/alpha"},
		{"archived asc", sortArchived, sortAscending, "alice/Alpha", "alice/zeta"},
		{"archived desc", sortArchived, sortDescending, "alice/alpha", "alice/beta"},
		{"fork asc", sortFork, sortAscending, "alice/Alpha", "alice/zeta"},
		{"fork desc", sortFork, sortDescending, "alice/beta", "alice/alpha"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			model := NewModel(sortedFixture())
			model.sortField = tc.field
			model.sortDirection = tc.direction
			got := repositoryKeys(model.transformedRepositories())
			if got[0] != tc.first || got[len(got)-1] != tc.last {
				t.Fatalf("order = %#v, want first=%q last=%q", got, tc.first, tc.last)
			}
		})
	}
}

func TestRepositorySortDescendingKeepsTieBreakDeterministic(t *testing.T) {
	data := github.Context{ActiveOwner: "alice", Repositories: []github.Repository{
		{Owner: "alice", Name: "zeta", IsPrivate: true},
		{Owner: "alice", Name: "alpha", IsPrivate: true},
	}}
	model := NewModel(data)
	model.sortField = sortVisibility
	model.sortDirection = sortDescending
	got := repositoryKeys(model.transformedRepositories())
	want := []string{"alice/alpha", "alice/zeta"}
	if !equalStrings(got, want) {
		t.Fatalf("tie order = %#v, want %#v", got, want)
	}
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func TestBrowserSortPreservesFocusedRepositoryIdentity(t *testing.T) {
	model := NewModel(sortedFixture())
	visible := model.transformedRepositories()
	for i, repository := range visible {
		if repository.Name == "beta" {
			model.cursor = i
			break
		}
	}
	focused := repositoryKey(model.transformedRepositories()[model.cursor])
	model = keyUpdate(t, model, tea.Key{Text: "S", Code: 'S'})
	got := repositoryKey(model.transformedRepositories()[model.cursor])
	if got != focused {
		t.Fatalf("focus after reverse sort = %q, want %q", got, focused)
	}
}

func TestBrowserFilterRemovalUsesNearestSurvivingIndex(t *testing.T) {
	model := NewModel(sortedFixture())
	visible := model.transformedRepositories()
	for i, repository := range visible {
		if repository.Name == "beta" {
			model.cursor = i
			break
		}
	}
	oldIndex := model.cursor
	model = keyUpdate(t, model, tea.Key{Text: "v", Code: 'v'})
	visible = model.transformedRepositories()
	if model.cursor != minInt(oldIndex, len(visible)-1) {
		t.Fatalf("cursor after filtering focused repo = %d, want nearest index %d", model.cursor, minInt(oldIndex, len(visible)-1))
	}
	if got := repositoryKey(visible[model.cursor]); got != "alice/alpha" {
		t.Fatalf("nearest surviving focus = %q, want alice/alpha", got)
	}
}

func TestBrowserSortAndFilterPreserveSelection(t *testing.T) {
	model := NewModel(sortedFixture())
	model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
	selected := model.selectedRepositoryKeys()
	model = keyUpdate(t, model, tea.Key{Text: "s", Code: 's'})
	model = keyUpdate(t, model, tea.Key{Text: "S", Code: 'S'})
	model = keyUpdate(t, model, tea.Key{Text: "v", Code: 'v'})
	if got := model.selectedRepositoryKeys(); !equalStrings(got, selected) {
		t.Fatalf("selection changed across transforms: got %#v want %#v", got, selected)
	}
}

func TestBrowserPageHomeEndNavigationClamps(t *testing.T) {
	data := browserFixture()
	data.Repositories = nil
	for i := 0; i < 30; i++ {
		data.Repositories = append(data.Repositories, github.Repository{Owner: "alice", Name: string(rune('a'+i%26)) + repositoryIndex(i)})
	}
	model := NewModel(data)
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 100, Height: 12})
	model = updated.(Model)
	capacity := model.layout().ListCapacity
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyPgDown})
	if model.cursor != capacity {
		t.Fatalf("PageDown cursor = %d, want %d", model.cursor, capacity)
	}
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnd})
	if model.cursor != len(model.transformedRepositories())-1 {
		t.Fatalf("End cursor = %d", model.cursor)
	}
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyPgDown})
	if model.cursor != len(model.transformedRepositories())-1 {
		t.Fatalf("PageDown wrapped at end: %d", model.cursor)
	}
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyHome})
	if model.cursor != 0 {
		t.Fatalf("Home cursor = %d", model.cursor)
	}
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyPgUp})
	if model.cursor != 0 {
		t.Fatalf("PageUp wrapped at start: %d", model.cursor)
	}
}

func repositoryIndex(index int) string {
	return fmt.Sprintf("-%02d", index)
}

func TestBrowserSearchPreservesFocusedRepositoryIdentity(t *testing.T) {
	model := NewModel(sortedFixture())
	visible := model.transformedRepositories()
	for i, repository := range visible {
		if repository.Name == "beta" {
			model.cursor = i
			break
		}
	}
	focused := repositoryKey(model.transformedRepositories()[model.cursor])
	model = keyUpdate(t, model, tea.Key{Text: "/", Code: '/'})
	model = keyUpdate(t, model, tea.Key{Text: "a", Code: 'a'})
	model = keyUpdate(t, model, tea.Key{Code: tea.KeyEnter})
	got := repositoryKey(model.transformedRepositories()[model.cursor])
	if got != focused {
		t.Fatalf("focus after search = %q, want %q", got, focused)
	}
}
