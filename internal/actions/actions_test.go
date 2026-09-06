package actions

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestBuiltInActionsRenderExactGitHubCLIArguments(t *testing.T) {
	tests := []struct {
		name string
		req  Request
		want []string
	}{
		{"archive", Request{Kind: Archive}, []string{"repo", "archive", "alice/project", "--yes"}},
		{"unarchive", Request{Kind: Unarchive}, []string{"repo", "unarchive", "alice/project", "--yes"}},
		{"visibility", Request{Kind: Visibility, Value: "private"}, []string{"repo", "edit", "alice/project", "--visibility", "private", "--accept-visibility-change-consequences"}},
		{"issues on", Request{Kind: Issues, Value: "on"}, []string{"repo", "edit", "alice/project", "--enable-issues=true"}},
		{"wiki off", Request{Kind: Wiki, Value: "off"}, []string{"repo", "edit", "alice/project", "--enable-wiki=false"}},
		{"projects on", Request{Kind: Projects, Value: "on"}, []string{"repo", "edit", "alice/project", "--enable-projects=true"}},
		{"discussions off", Request{Kind: Discussions, Value: "off"}, []string{"repo", "edit", "alice/project", "--enable-discussions=false"}},
		{"sync", Request{Kind: SyncFork}, []string{"repo", "sync", "alice/project"}},
		{"delete", Request{Kind: Delete}, []string{"repo", "delete", "alice/project", "--yes"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.req.Args("alice/project")
			if err != nil {
				t.Fatalf("Args() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Args() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestActionParametersAreValidated(t *testing.T) {
	tests := []Request{
		{Kind: Visibility},
		{Kind: Visibility, Value: "secret"},
		{Kind: Issues, Value: "maybe"},
		{Kind: Kind("unknown")},
	}
	for _, req := range tests {
		if _, err := req.Args("alice/project"); err == nil {
			t.Fatalf("Args(%#v) error = nil, want validation error", req)
		}
	}
}

func TestDefinitionsExposeParametersAndDestructiveClassification(t *testing.T) {
	defs := Definitions()
	if len(defs) != 10 {
		t.Fatalf("Definitions() len = %d, want 10", len(defs))
	}
	deleteDef, ok := DefinitionFor(Delete)
	if !ok || !deleteDef.Destructive {
		t.Fatalf("delete definition = %#v, want destructive", deleteDef)
	}
	if !strings.Contains(strings.ToLower(deleteDef.Description), "permanently delete") {
		t.Fatalf("delete description = %q, want explicit permanent-delete guidance", deleteDef.Description)
	}
	for _, definition := range defs {
		if strings.TrimSpace(definition.Description) == "" {
			t.Fatalf("definition %q is missing a description", definition.Kind)
		}
	}
	visibilityDef, ok := DefinitionFor(Visibility)
	if !ok || !reflect.DeepEqual(visibilityDef.Values, []string{"public", "private", "internal"}) {
		t.Fatalf("visibility definition = %#v", visibilityDef)
	}
}

func TestExecutorUsesDirectGHArgvAndStopsOnError(t *testing.T) {
	type call struct {
		executable string
		args       []string
	}
	calls := []call{}
	runner := func(_ context.Context, executable string, args []string) error {
		calls = append(calls, call{executable: executable, args: append([]string(nil), args...)})
		if len(calls) == 2 {
			return errors.New("boom")
		}
		return nil
	}

	err := NewExecutor(runner).Execute(context.Background(), Request{Kind: Archive}, []string{"alice/one", "alice/two", "alice/three"})
	if err == nil {
		t.Fatal("Execute() error = nil, want runner error")
	}
	want := []call{
		{executable: "gh", args: []string{"repo", "archive", "alice/one", "--yes"}},
		{executable: "gh", args: []string{"repo", "archive", "alice/two", "--yes"}},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("runner calls = %#v, want %#v", calls, want)
	}
}
