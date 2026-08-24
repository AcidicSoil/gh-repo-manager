package github

import (
	"context"
	"reflect"
	"testing"
)

func TestLoaderLoadOwnerUsesRepoListMetadata(t *testing.T) {
	runner := &fakeRunner{responses: map[string]fakeResponse{
		key([]string{"repo", "list", "acme", "--limit", "1000", "--json", "name,description,isPrivate,isArchived,isFork,url,updatedAt"}): {
			stdout: `[{"name":"service","description":"svc","isPrivate":false,"isArchived":true,"isFork":true,"url":"https://github.com/acme/service","updatedAt":"2026-08-23T12:00:00Z"}]`,
		},
	}}

	got, err := NewLoader(runner.run).LoadOwner(context.Background(), "acme")
	if err != nil {
		t.Fatalf("LoadOwner() error = %v", err)
	}
	want := []Repository{{
		Owner: "acme", Name: "service", Description: "svc",
		IsPrivate: false, IsArchived: true, IsFork: true,
		URL: "https://github.com/acme/service", UpdatedAt: "2026-08-23T12:00:00Z",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadOwner() = %#v, want %#v", got, want)
	}
}
