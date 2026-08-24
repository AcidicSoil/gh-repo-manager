package github

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type fakeResponse struct {
	stdout string
	stderr string
	err    error
}

type fakeRunner struct {
	responses map[string]fakeResponse
	calls     [][]string
}

func (f *fakeRunner) run(_ context.Context, args ...string) (bytes.Buffer, bytes.Buffer, error) {
	f.calls = append(f.calls, append([]string(nil), args...))
	response, ok := f.responses[key(args)]
	if !ok {
		return bytes.Buffer{}, bytes.Buffer{}, errors.New("unexpected command")
	}
	return *bytes.NewBufferString(response.stdout), *bytes.NewBufferString(response.stderr), response.err
}

func key(args []string) string {
	return strings.Join(args, "\x00")
}

func TestLoaderLoad(t *testing.T) {
	runner := &fakeRunner{responses: map[string]fakeResponse{
		key([]string{"auth", "status"}): {
			stdout: "Logged in to github.com",
		},
		key([]string{"api", "user"}): {
			stdout: `{"login":"alice"}`,
		},
		key([]string{"api", "user/orgs", "--paginate", "--slurp"}): {
			stdout: `[[{"login":"acme"},{"login":"globex"}]]`,
		},
		key([]string{"repo", "list", "alice", "--limit", "1000", "--json", "name,description,isPrivate,isArchived,isFork,url,updatedAt"}): {
			stdout: `[{"name":"dotfiles","description":"Personal config","isPrivate":true,"url":"https://github.com/alice/dotfiles","updatedAt":"2026-08-20T12:00:00Z"}]`,
		},
	}}

	got, err := NewLoader(runner.run).Load(context.Background())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	want := Context{
		CurrentUser:   "alice",
		Organizations: []string{"acme", "globex"},
		ActiveOwner:   "alice",
		Repositories: []Repository{{
			Owner:       "alice",
			Name:        "dotfiles",
			Description: "Personal config",
			IsPrivate:   true,
			URL:         "https://github.com/alice/dotfiles",
			UpdatedAt:   "2026-08-20T12:00:00Z",
		}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load() = %#v, want %#v", got, want)
	}

	wantCalls := [][]string{
		{"auth", "status"},
		{"api", "user"},
		{"api", "user/orgs", "--paginate", "--slurp"},
		{"repo", "list", "alice", "--limit", "1000", "--json", "name,description,isPrivate,isArchived,isFork,url,updatedAt"},
	}
	if !reflect.DeepEqual(runner.calls, wantCalls) {
		t.Errorf("commands = %#v, want %#v", runner.calls, wantCalls)
	}
}

func TestLoaderAuthFailureStopsLoading(t *testing.T) {
	runner := &fakeRunner{responses: map[string]fakeResponse{
		key([]string{"auth", "status"}): {
			stderr: "not logged in",
			err:    errors.New("exit status 1"),
		},
	}}

	_, err := NewLoader(runner.run).Load(context.Background())
	if err == nil {
		t.Fatal("Load() error = nil, want authentication error")
	}
	if got := err.Error(); got != "authentication check failed: not logged in: exit status 1" {
		t.Errorf("Load() error = %q", got)
	}
	if !reflect.DeepEqual(runner.calls, [][]string{{"auth", "status"}}) {
		t.Errorf("commands = %#v, want auth status only", runner.calls)
	}
}

func TestLoaderRejectsMalformedData(t *testing.T) {
	runner := &fakeRunner{responses: map[string]fakeResponse{
		key([]string{"auth", "status"}): {},
		key([]string{"api", "user"}): {
			stdout: `{not-json}`,
		},
	}}

	_, err := NewLoader(runner.run).Load(context.Background())
	if err == nil {
		t.Fatal("Load() error = nil, want data error")
	}
	if !bytes.Contains([]byte(err.Error()), []byte("current user response")) {
		t.Errorf("Load() error = %q, want current-user context", err)
	}
}

func TestLoaderAllowsNoOrganizations(t *testing.T) {
	runner := &fakeRunner{responses: map[string]fakeResponse{
		key([]string{"auth", "status"}): {},
		key([]string{"api", "user"}): {
			stdout: `{"login":"alice"}`,
		},
		key([]string{"api", "user/orgs", "--paginate", "--slurp"}): {
			stdout: `[]`,
		},
		key([]string{"repo", "list", "alice", "--limit", "1000", "--json", "name,description,isPrivate,isArchived,isFork,url,updatedAt"}): {
			stdout: `[]`,
		},
	}}

	got, err := NewLoader(runner.run).Load(context.Background())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.ActiveOwner != "alice" || len(got.Organizations) != 0 || len(got.Repositories) != 0 {
		t.Errorf("Load() = %#v, want alice with no organizations or repositories", got)
	}
}
