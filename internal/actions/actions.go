package actions

import (
	"context"
	"fmt"
	"strings"

	gh "github.com/cli/go-gh/v2"
)

type Kind string

const (
	Archive     Kind = "archive"
	Unarchive   Kind = "unarchive"
	Visibility  Kind = "visibility"
	Issues      Kind = "issues"
	Wiki        Kind = "wiki"
	Projects    Kind = "projects"
	Discussions Kind = "discussions"
	SyncFork    Kind = "sync-fork"
	Delete      Kind = "delete"
)

type Definition struct {
	Kind        Kind
	Label       string
	Destructive bool
	Values      []string
}

type Request struct {
	Kind  Kind
	Value string
}

type RunFunc func(context.Context, string, []string) error

type Executor struct {
	run RunFunc
}

var definitions = []Definition{
	{Kind: Archive, Label: "Archive"},
	{Kind: Unarchive, Label: "Unarchive"},
	{Kind: Visibility, Label: "Change visibility", Values: []string{"public", "private", "internal"}},
	{Kind: Issues, Label: "Issues", Values: []string{"on", "off"}},
	{Kind: Wiki, Label: "Wiki", Values: []string{"on", "off"}},
	{Kind: Projects, Label: "Projects", Values: []string{"on", "off"}},
	{Kind: Discussions, Label: "Discussions", Values: []string{"on", "off"}},
	{Kind: SyncFork, Label: "Sync fork"},
	{Kind: Delete, Label: "Delete", Destructive: true},
}

func Definitions() []Definition {
	result := make([]Definition, len(definitions))
	copy(result, definitions)
	for i := range result {
		result[i].Values = append([]string(nil), result[i].Values...)
	}
	return result
}

func DefinitionFor(kind Kind) (Definition, bool) {
	for _, definition := range definitions {
		if definition.Kind == kind {
			copyDef := definition
			copyDef.Values = append([]string(nil), definition.Values...)
			return copyDef, true
		}
	}
	return Definition{}, false
}

func (r Request) Args(repository string) ([]string, error) {
	repository = strings.TrimSpace(repository)
	if repository == "" || !strings.Contains(repository, "/") {
		return nil, fmt.Errorf("repository must use owner/name form")
	}
	if _, ok := DefinitionFor(r.Kind); !ok {
		return nil, fmt.Errorf("unknown action %q", r.Kind)
	}

	switch r.Kind {
	case Archive:
		return []string{"repo", "archive", repository, "--yes"}, nil
	case Unarchive:
		return []string{"repo", "unarchive", repository, "--yes"}, nil
	case Visibility:
		if !oneOf(r.Value, "public", "private", "internal") {
			return nil, fmt.Errorf("visibility must be public, private, or internal")
		}
		return []string{"repo", "edit", repository, "--visibility", r.Value, "--accept-visibility-change-consequences"}, nil
	case Issues:
		return toggleArgs(repository, "issues", r.Value)
	case Wiki:
		return toggleArgs(repository, "wiki", r.Value)
	case Projects:
		return toggleArgs(repository, "projects", r.Value)
	case Discussions:
		return toggleArgs(repository, "discussions", r.Value)
	case SyncFork:
		return []string{"repo", "sync", repository}, nil
	case Delete:
		return []string{"repo", "delete", repository, "--yes"}, nil
	default:
		return nil, fmt.Errorf("unknown action %q", r.Kind)
	}
}

func NewExecutor(run RunFunc) Executor {
	return Executor{run: run}
}

func NewGHExecutor() Executor {
	return NewExecutor(func(ctx context.Context, executable string, args []string) error {
		if executable != "gh" {
			return fmt.Errorf("unsupported executable %q", executable)
		}
		_, stderr, err := gh.ExecContext(ctx, args...)
		if err != nil {
			detail := strings.TrimSpace(stderr.String())
			if detail != "" {
				return fmt.Errorf("gh failed: %s: %w", detail, err)
			}
			return fmt.Errorf("gh failed: %w", err)
		}
		return nil
	})
}

func (e Executor) Execute(ctx context.Context, request Request, repositories []string) error {
	if e.run == nil {
		return fmt.Errorf("action runner is not configured")
	}
	if len(repositories) == 0 {
		return fmt.Errorf("at least one repository is required")
	}
	for _, repository := range repositories {
		args, err := request.Args(repository)
		if err != nil {
			return err
		}
		if err := e.run(ctx, "gh", args); err != nil {
			return fmt.Errorf("%s: %w", repository, err)
		}
	}
	return nil
}

func toggleArgs(repository, feature, value string) ([]string, error) {
	enabled := ""
	switch value {
	case "on":
		enabled = "true"
	case "off":
		enabled = "false"
	default:
		return nil, fmt.Errorf("%s must be on or off", feature)
	}
	return []string{"repo", "edit", repository, "--enable-" + feature + "=" + enabled}, nil
}

func oneOf(value string, values ...string) bool {
	for _, candidate := range values {
		if value == candidate {
			return true
		}
	}
	return false
}
