package actions

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestActionsPermissionsArgumentsAndValidation(t *testing.T) {
	tests := []struct {
		value string
		want  []string
	}{
		{"status", []string{"api", "repos/alice/one/actions/permissions", "--jq", ".enabled"}},
		{"enable", []string{"api", "--method", "PUT", "repos/alice/one/actions/permissions", "-F", "enabled=true"}},
		{"disable", []string{"api", "--method", "PUT", "repos/alice/one/actions/permissions", "-F", "enabled=false"}},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			got, err := (Request{Kind: ActionsPermissions, Value: tt.value}).Args("alice/one")
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("args=%v err=%v want=%v", got, err, tt.want)
			}
		})
	}
	for _, value := range []string{"", "other", "on"} {
		if _, err := (Request{Kind: ActionsPermissions, Value: value}).Args("alice/one"); err == nil {
			t.Fatalf("invalid value %q accepted", value)
		}
	}
}

func TestActionsPermissionsStatusIsReadOnlyAndReturnsDetail(t *testing.T) {
	calls := 0
	reader := func(_ context.Context, executable string, args []string) (string, error) {
		calls++
		if executable != "gh" || !reflect.DeepEqual(args, []string{"api", "repos/alice/one/actions/permissions", "--jq", ".enabled"}) {
			t.Fatalf("read args %s %v", executable, args)
		}
		return "true\n", nil
	}
	executor := NewExecutorWithStatus(func(context.Context, string, []string) error {
		t.Fatal("status attempted to mutate repository")
		return nil
	}, reader)
	result, err := executor.Execute(context.Background(), Request{Kind: ActionsPermissions, Value: "status"}, []string{"alice/one"})
	if err != nil || result.Detail != "Enabled" || calls != 1 {
		t.Fatalf("result=%#v err=%v calls=%d", result, err, calls)
	}
}

func TestActionsPermissionsStatusRejectsInvalidResponse(t *testing.T) {
	for _, outcome := range []struct {
		value string
		err   error
	}{{"unexpected", nil}, {"", errors.New("permission denied")}} {
		executor := NewExecutorWithStatus(nil, func(context.Context, string, []string) (string, error) { return outcome.value, outcome.err })
		_, err := executor.Execute(context.Background(), Request{Kind: ActionsPermissions, Value: "status"}, []string{"alice/one"})
		if err == nil || !strings.Contains(err.Error(), "alice/one") {
			t.Fatalf("response=%q error=%v", outcome.value, err)
		}
	}
}

func TestActionsPermissionsMutationUsesExistingRunner(t *testing.T) {
	var got []string
	executor := NewExecutor(func(_ context.Context, exe string, args []string) error {
		got = append(got, exe+" "+strings.Join(args, " "))
		return nil
	})
	result, err := executor.Execute(context.Background(), Request{Kind: ActionsPermissions, Value: "disable"}, []string{"alice/one"})
	if err != nil || result.Detail != "Disabled" {
		t.Fatalf("result=%#v err=%v", result, err)
	}
	want := "gh api --method PUT repos/alice/one/actions/permissions -F enabled=false"
	if !reflect.DeepEqual(got, []string{want}) {
		t.Fatalf("calls=%#v", got)
	}
}
