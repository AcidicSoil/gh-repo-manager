package actions

import (
	"reflect"
	"testing"
)

func TestParseCustomTemplateJSONAndSubstituteRepository(t *testing.T) {
	template, err := ParseTemplateJSON(`["repo","edit","{repo}","--enable-issues=true"]`)
	if err != nil {
		t.Fatalf("ParseTemplateJSON() error = %v", err)
	}
	request := Request{Kind: Custom, Template: template}
	got, err := request.Args("alice/project")
	if err != nil {
		t.Fatalf("Args() error = %v", err)
	}
	want := []string{"repo", "edit", "alice/project", "--enable-issues=true"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Args() = %#v, want %#v", got, want)
	}
}

func TestParseCustomTemplateJSONRejectsInvalidTemplates(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"invalid json", `not-json`},
		{"not array", `{"repo":"{repo}"}`},
		{"empty", `[]`},
		{"missing placeholder", `["repo","view"]`},
		{"multiple placeholders", `["repo","view","{repo}","{repo}"]`},
		{"embedded placeholder", `["repo","view","prefix-{repo}"]`},
		{"includes executable", `["gh","repo","view","{repo}"]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ParseTemplateJSON(tt.input); err == nil {
				t.Fatalf("ParseTemplateJSON(%q) error = nil", tt.input)
			}
		})
	}
}

func TestCustomDefinitionIsDestructiveByDefault(t *testing.T) {
	definition, ok := DefinitionFor(Custom)
	if !ok || !definition.Destructive || definition.Label != "Custom gh argv" {
		t.Fatalf("custom definition = %#v, ok=%v", definition, ok)
	}
}
