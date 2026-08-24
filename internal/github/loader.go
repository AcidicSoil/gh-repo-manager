package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	gh "github.com/cli/go-gh/v2"
)

// ExecFunc is the command boundary used by Loader. Production uses gh.ExecContext;
// tests can provide a deterministic implementation without a live gh session.
type ExecFunc func(context.Context, ...string) (stdout, stderr bytes.Buffer, err error)

type Loader struct {
	exec ExecFunc
}

func NewLoader(exec ExecFunc) Loader {
	return Loader{exec: exec}
}

func NewGHLoader() Loader {
	return NewLoader(gh.ExecContext)
}

type Context struct {
	CurrentUser   string
	Organizations []string
	ActiveOwner   string
	Repositories  []Repository
}

type Repository struct {
	Owner       string `json:"-"`
	Name        string `json:"name"`
	Description string `json:"description"`
	IsPrivate   bool   `json:"isPrivate"`
	IsArchived  bool   `json:"isArchived"`
	IsFork      bool   `json:"isFork"`
	URL         string `json:"url"`
	UpdatedAt   string `json:"updatedAt"`
}

type userResponse struct {
	Login string `json:"login"`
}

type organizationResponse struct {
	Login string `json:"login"`
}

const repositoryJSONFields = "name,description,isPrivate,isArchived,isFork,url,updatedAt"

func (l Loader) Load(ctx context.Context) (Context, error) {
	if _, err := l.command(ctx, "authentication check", "auth", "status"); err != nil {
		return Context{}, err
	}

	userOutput, err := l.command(ctx, "current user", "api", "user")
	if err != nil {
		return Context{}, err
	}
	var user userResponse
	if err := json.Unmarshal(userOutput, &user); err != nil {
		return Context{}, fmt.Errorf("current user response is invalid: %w", err)
	}
	user.Login = strings.TrimSpace(user.Login)
	if user.Login == "" {
		return Context{}, fmt.Errorf("current user response is invalid: missing login")
	}

	organizationOutput, err := l.command(ctx, "organizations", "api", "user/orgs", "--paginate", "--slurp")
	if err != nil {
		return Context{}, err
	}
	organizations, err := decodeOrganizations(organizationOutput)
	if err != nil {
		return Context{}, fmt.Errorf("organizations response is invalid: %w", err)
	}

	repositories, err := l.LoadOwner(ctx, user.Login)
	if err != nil {
		return Context{}, err
	}

	return Context{
		CurrentUser:   user.Login,
		Organizations: organizations,
		ActiveOwner:   user.Login,
		Repositories:  repositories,
	}, nil
}

func (l Loader) LoadOwner(ctx context.Context, owner string) ([]Repository, error) {
	owner = strings.TrimSpace(owner)
	if owner == "" {
		return nil, fmt.Errorf("repository owner is required")
	}
	repositoryOutput, err := l.command(ctx, "repositories for owner", "repo", "list", owner, "--limit", "1000", "--json", repositoryJSONFields)
	if err != nil {
		return nil, err
	}
	var repositories []Repository
	if err := json.Unmarshal(repositoryOutput, &repositories); err != nil {
		return nil, fmt.Errorf("repositories response is invalid: %w", err)
	}
	for index := range repositories {
		if strings.TrimSpace(repositories[index].Name) == "" {
			return nil, fmt.Errorf("repositories response is invalid: repository %d is missing name", index)
		}
		repositories[index].Owner = owner
	}
	if repositories == nil {
		repositories = []Repository{}
	}
	return repositories, nil
}

func (l Loader) command(ctx context.Context, name string, args ...string) ([]byte, error) {
	stdout, stderr, err := l.exec(ctx, args...)
	if err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return nil, fmt.Errorf("%s failed: %s: %w", name, detail, err)
		}
		return nil, fmt.Errorf("%s failed: %w", name, err)
	}
	return append([]byte(nil), stdout.Bytes()...), nil
}

func decodeOrganizations(data []byte) ([]string, error) {
	var pages [][]organizationResponse
	if err := json.Unmarshal(data, &pages); err != nil {
		return nil, err
	}

	organizations := make([]string, 0)
	seen := make(map[string]struct{})
	for _, page := range pages {
		for _, organization := range page {
			login := strings.TrimSpace(organization.Login)
			if login == "" {
				return nil, fmt.Errorf("organization is missing login")
			}
			if _, ok := seen[login]; ok {
				continue
			}
			seen[login] = struct{}{}
			organizations = append(organizations, login)
		}
	}
	return organizations, nil
}
