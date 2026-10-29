package command

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
)

func TestActionsCommand(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		input     string
		want      string
		wantCalls string
		wantExit  int
	}{
		{"status", []string{"status", "demo"}, "", "ENABLED", "api user --jq .login|api repos/alice/demo/actions/permissions --jq .enabled", 0},
		{"bulk dry run", []string{"disable", "all", "--dry-run"}, "", "WOULD DISABLE", "api user --jq .login|repo list alice --limit 1000 --json nameWithOwner --jq .[].nameWithOwner", 0},
		{"cancel", []string{"disable", "demo"}, "n\n", "Cancelled", "api user --jq .login", 0},
		{"mutation", []string{"enable", "alice/demo", "--yes"}, "", "ENABLED", "api user --jq .login|api --method PUT repos/alice/demo/actions/permissions -F enabled=true", 0},
		{"owner override", []string{"disable", "demo", "--owner", "org", "--yes"}, "", "DISABLED", "api --method PUT repos/org/demo/actions/permissions -F enabled=false", 0},
		{"URL target", []string{"enable", "https://github.com/org/demo.git/", "--yes"}, "", "ENABLED", "api user --jq .login|api --method PUT repos/org/demo/actions/permissions -F enabled=true", 0},
		{"all statuses", []string{"status", "all"}, "", "alice/one", "api user --jq .login|repo list alice --limit 1000 --json nameWithOwner --jq .[].nameWithOwner|api repos/alice/one/actions/permissions --jq .enabled|api repos/alice/two/actions/permissions --jq .enabled", 0},
		{"invalid repo", []string{"disable", "x/y/z", "--owner", "alice", "--yes"}, "", "invalid repository target", "", 2},
		{"bad targets", []string{"disable", "all", "demo", "--yes"}, "", "cannot be combined", "", 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			exec := func(_ context.Context, args ...string) (bytes.Buffer, bytes.Buffer, error) {
				calls = append(calls, strings.Join(args, " "))
				var stdout bytes.Buffer
				switch {
				case len(args) >= 2 && args[0] == "api" && args[1] == "user":
					stdout.WriteString("alice\n")
				case len(args) >= 2 && args[0] == "repo" && args[1] == "list":
					stdout.WriteString("alice/one\nalice/two\n")
				case len(args) >= 2 && args[0] == "api" && strings.Contains(args[1], "/actions/permissions"):
					stdout.WriteString("true\n")
				}
				return stdout, bytes.Buffer{}, nil
			}
			var out, errOut bytes.Buffer
			exit := RunActions(context.Background(), tt.args, strings.NewReader(tt.input), &out, &errOut, exec)
			if exit != tt.wantExit {
				t.Fatalf("exit = %d, want %d, stderr = %q", exit, tt.wantExit, errOut.String())
			}
			if !strings.Contains(out.String()+errOut.String(), tt.want) {
				t.Fatalf("output = %q / %q, want %q", out.String(), errOut.String(), tt.want)
			}
			if strings.Join(calls, "|") != tt.wantCalls {
				t.Fatalf("calls = %q, want %q", strings.Join(calls, "|"), tt.wantCalls)
			}
		})
	}
}

func TestActionsContinuesAfterRepositoryError(t *testing.T) {
	var calls int
	exec := func(_ context.Context, args ...string) (bytes.Buffer, bytes.Buffer, error) {
		calls++
		var out bytes.Buffer
		if len(args) >= 2 && args[1] == "user" {
			out.WriteString("alice\n")
		}
		if strings.Contains(strings.Join(args, " "), "/one/") {
			return out, bytes.Buffer{}, errors.New("denied")
		}
		return out, bytes.Buffer{}, nil
	}
	var out, errOut bytes.Buffer
	exit := RunActions(context.Background(), []string{"disable", "one", "two", "--yes"}, strings.NewReader(""), &out, &errOut, exec)
	if exit != 1 || calls != 3 || !strings.Contains(out.String(), "DISABLED") || !strings.Contains(errOut.String(), "ERROR") {
		t.Fatalf("exit = %d, calls = %d, output = %q / %q", exit, calls, out.String(), errOut.String())
	}
}
