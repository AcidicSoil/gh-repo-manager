package actions

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/AcidicSoil/gh-repo-manager/internal/lifecycle"
	gh "github.com/cli/go-gh/v2"
)

type Kind string

const (
	Backup             Kind = "backup"
	Archive            Kind = "archive"
	Unarchive          Kind = "unarchive"
	Visibility         Kind = "visibility"
	Issues             Kind = "issues"
	Wiki               Kind = "wiki"
	Projects           Kind = "projects"
	Discussions        Kind = "discussions"
	ActionsPermissions Kind = "actions-permissions"
	SyncFork           Kind = "sync-fork"
	BackupDelete       Kind = "backup-delete"
	RecreateEmpty      Kind = "recreate-empty"
	Delete             Kind = "delete"
	Custom             Kind = "custom"
)

type Definition struct {
	Kind             Kind
	Label            string
	Description      string
	Destructive      bool
	SingleRepository bool
	Values           []string
}

type Request struct {
	Kind     Kind
	Value    string
	Template []string
}

type Result struct {
	Detail string
}

type RunFunc func(context.Context, string, []string) error
type StatusFunc func(context.Context, string, []string) (string, error)

type LifecycleService interface {
	Backup(context.Context, string) (lifecycle.BackupResult, error)
	DeleteWithBackup(context.Context, string) (lifecycle.BackupResult, error)
	RecreateEmpty(context.Context, string) (lifecycle.BackupResult, error)
}

type Executor struct {
	run       RunFunc
	read      StatusFunc
	lifecycle LifecycleService
}

var definitions = []Definition{
	{Kind: Backup, Label: "Backup", Description: "Create and verify a local mirror, bundle, and GitHub metadata backup."},
	{Kind: Archive, Label: "Archive", Description: "Archive without deleting history."},
	{Kind: Unarchive, Label: "Unarchive", Description: "Restore an archived repository."},
	{Kind: Visibility, Label: "Change visibility", Description: "Change who can access the repository.", Values: []string{"public", "private", "internal"}},
	{Kind: Issues, Label: "Issues", Description: "Enable or disable GitHub Issues.", Values: []string{"on", "off"}},
	{Kind: Wiki, Label: "Wiki", Description: "Enable or disable the repository wiki.", Values: []string{"on", "off"}},
	{Kind: Projects, Label: "Projects", Description: "Enable or disable GitHub Projects.", Values: []string{"on", "off"}},
	{Kind: Discussions, Label: "Discussions", Description: "Enable or disable Discussions.", Values: []string{"on", "off"}},
	{Kind: ActionsPermissions, Label: "GitHub Actions", Description: "Check, enable, or disable GitHub Actions for selected repositories.", Values: []string{"status", "enable", "disable"}},
	{Kind: SyncFork, Label: "Sync fork", Description: "Sync this fork with its upstream."},
	{Kind: BackupDelete, Label: "Backup + delete", Description: "Verify a recovery backup first, then permanently delete from GitHub.", Destructive: true},
	{Kind: RecreateEmpty, Label: "Recreate empty", Description: "Verify a backup, delete the repository, then recreate it empty with the same basic settings.", Destructive: true, SingleRepository: true},
	{Kind: Delete, Label: "Delete", Description: "Permanently delete from GitHub without creating a new backup. Requires delete_repo scope.", Destructive: true},
	{Kind: Custom, Label: "Custom gh argv", Description: "Run your own gh command template.", Destructive: true},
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

func IsLifecycle(kind Kind) bool {
	return kind == Backup || kind == BackupDelete || kind == RecreateEmpty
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
	case Backup, BackupDelete, RecreateEmpty:
		return nil, fmt.Errorf("%s is a managed lifecycle workflow", r.Kind)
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
	case ActionsPermissions:
		switch r.Value {
		case "status":
			return []string{"api", "repos/" + repository + "/actions/permissions", "--jq", ".enabled"}, nil
		case "enable", "disable":
			return []string{"api", "--method", "PUT", "repos/" + repository + "/actions/permissions", "-F", "enabled=" + fmt.Sprint(r.Value == "enable")}, nil
		default:
			return nil, fmt.Errorf("GitHub Actions must be status, enable, or disable")
		}
	case SyncFork:
		return []string{"repo", "sync", repository}, nil
	case Delete:
		return []string{"repo", "delete", repository, "--yes"}, nil
	case Custom:
		if err := validateTemplate(r.Template); err != nil {
			return nil, err
		}
		args := append([]string(nil), r.Template...)
		for index, value := range args {
			if value == "{repo}" {
				args[index] = repository
			}
		}
		return args, nil
	default:
		return nil, fmt.Errorf("unknown action %q", r.Kind)
	}
}

func NewExecutor(run RunFunc) Executor {
	return Executor{run: run}
}

func NewExecutorWithLifecycle(run RunFunc, service LifecycleService) Executor {
	return Executor{run: run, lifecycle: service}
}

func NewExecutorWithStatus(run RunFunc, read StatusFunc) Executor {
	return Executor{run: run, read: read}
}

func NewGHExecutor(service LifecycleService) Executor {
	executeGH := func(ctx context.Context, executable string, args []string) (string, error) {
		if executable != "gh" {
			return "", fmt.Errorf("unsupported executable %q", executable)
		}
		stdout, stderr, err := gh.ExecContext(ctx, args...)
		if err != nil {
			detail := strings.TrimSpace(stderr.String())
			if detail != "" {
				return "", fmt.Errorf("gh failed: %s: %w", detail, err)
			}
			return "", fmt.Errorf("gh failed: %w", err)
		}
		return stdout.String(), nil
	}
	executor := NewExecutorWithLifecycle(func(ctx context.Context, executable string, args []string) error {
		_, err := executeGH(ctx, executable, args)
		return err
	}, service)
	executor.read = executeGH
	return executor
}

func (e Executor) Execute(ctx context.Context, request Request, repositories []string) (Result, error) {
	if len(repositories) == 0 {
		return Result{}, fmt.Errorf("at least one repository is required")
	}
	details := make([]string, 0, len(repositories))
	for _, repository := range repositories {
		if IsLifecycle(request.Kind) {
			if e.lifecycle == nil {
				return Result{}, fmt.Errorf("lifecycle service is not configured")
			}
			var backup lifecycle.BackupResult
			var err error
			switch request.Kind {
			case Backup:
				backup, err = e.lifecycle.Backup(ctx, repository)
			case BackupDelete:
				backup, err = e.lifecycle.DeleteWithBackup(ctx, repository)
			case RecreateEmpty:
				backup, err = e.lifecycle.RecreateEmpty(ctx, repository)
			}
			if err != nil {
				return Result{}, fmt.Errorf("%s: %w", repository, err)
			}
			details = append(details, "Backup: "+backup.Path)
			continue
		}
		args, err := request.Args(repository)
		if err != nil {
			return Result{}, err
		}
		if request.Kind == ActionsPermissions && request.Value == "status" {
			if e.read == nil {
				return Result{}, fmt.Errorf("GitHub Actions status reader is not configured")
			}
			value, err := e.read(ctx, "gh", args)
			if err != nil {
				return Result{}, fmt.Errorf("%s: %w", repository, err)
			}
			switch strings.TrimSpace(value) {
			case "true":
				details = append(details, "Enabled")
			case "false":
				details = append(details, "Disabled")
			default:
				return Result{}, fmt.Errorf("%s: unexpected GitHub Actions status %q", repository, strings.TrimSpace(value))
			}
			continue
		}
		if e.run == nil {
			return Result{}, fmt.Errorf("action runner is not configured")
		}
		if err := e.run(ctx, "gh", args); err != nil {
			return Result{}, fmt.Errorf("%s: %w", repository, err)
		}
		if request.Kind == ActionsPermissions {
			if request.Value == "enable" {
				details = append(details, "Enabled")
			} else {
				details = append(details, "Disabled")
			}
		}
	}
	return Result{Detail: strings.Join(details, " | ")}, nil
}

func ParseTemplateJSON(input string) ([]string, error) {
	var template []string
	if err := json.Unmarshal([]byte(input), &template); err != nil {
		return nil, fmt.Errorf("custom argv must be a JSON array of strings: %w", err)
	}
	if err := validateTemplate(template); err != nil {
		return nil, err
	}
	return append([]string(nil), template...), nil
}

func validateTemplate(template []string) error {
	if len(template) == 0 {
		return fmt.Errorf("custom argv template cannot be empty")
	}
	if template[0] == "gh" {
		return fmt.Errorf("custom argv must omit the gh executable")
	}
	placeholders := 0
	for _, value := range template {
		if value == "{repo}" {
			placeholders++
			continue
		}
		if strings.Contains(value, "{repo}") {
			return fmt.Errorf("{repo} must be its own argument")
		}
	}
	if placeholders != 1 {
		return fmt.Errorf("custom argv must contain exactly one {repo} argument")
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
