package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const manifestVersion = 1

type CommandOutput struct {
	Stdout []byte
	Stderr []byte
}

type CommandFunc func(context.Context, string, ...string) (CommandOutput, error)

type Manager struct {
	root      string
	run       CommandFunc
	now       func() time.Time
	remoteURL func(string) string
}

type BackupResult struct {
	Path       string
	Repository string
	CreatedAt  string
}

type Manifest struct {
	Version      int               `json:"version"`
	Repository   string            `json:"repository"`
	CreatedAt    string            `json:"created_at"`
	Checksums    map[string]string `json:"sha256"`
	ExportErrors map[string]string `json:"export_errors,omitempty"`
}

type RepositorySnapshot struct {
	FullName string `json:"full_name"`
	Name     string `json:"name"`
	Owner    struct {
		Login string `json:"login"`
	} `json:"owner"`
	Private        bool   `json:"private"`
	Visibility     string `json:"visibility"`
	Description    string `json:"description"`
	Homepage       string `json:"homepage"`
	Archived       bool   `json:"archived"`
	Fork           bool   `json:"fork"`
	HasIssues      bool   `json:"has_issues"`
	HasProjects    bool   `json:"has_projects"`
	HasWiki        bool   `json:"has_wiki"`
	HasDiscussions bool   `json:"has_discussions"`
	DefaultBranch  string `json:"default_branch"`
}

type VerifiedBackup struct {
	Path     string
	Manifest Manifest
	Snapshot RepositorySnapshot
}

func NewManager(root string, run CommandFunc, now func() time.Time) *Manager {
	if now == nil {
		now = time.Now
	}
	if run == nil {
		run = OSCommand
	}
	return &Manager{
		root: root,
		run:  run,
		now:  now,
		remoteURL: func(repository string) string {
			return "https://github.com/" + repository + ".git"
		},
	}
}

func NewDefaultManager() (*Manager, error) {
	root, err := DefaultBackupRoot()
	if err != nil {
		return nil, err
	}
	return NewManager(root, OSCommand, time.Now), nil
}

func DefaultBackupRoot() (string, error) {
	if override := strings.TrimSpace(os.Getenv("GH_REPO_MANAGER_BACKUP_DIR")); override != "" {
		return filepath.Abs(override)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, "gh-repo-manager-backups"), nil
}

func OSCommand(ctx context.Context, name string, args ...string) (CommandOutput, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	stdout, err := cmd.Output()
	if err == nil {
		return CommandOutput{Stdout: stdout}, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return CommandOutput{Stdout: stdout, Stderr: append([]byte(nil), exitErr.Stderr...)}, err
	}
	return CommandOutput{Stdout: stdout}, err
}

func (m *Manager) Root() string { return m.root }

func (m *Manager) Backup(ctx context.Context, repository string) (BackupResult, error) {
	repository, slug, err := normalizeRepository(repository)
	if err != nil {
		return BackupResult{}, err
	}
	if err := os.MkdirAll(m.root, 0o700); err != nil {
		return BackupResult{}, fmt.Errorf("create backup root: %w", err)
	}
	createdAt := m.now().UTC()
	stamp := createdAt.Format("20060102T150405Z")
	finalPath := uniquePath(filepath.Join(m.root, slug+"--"+stamp))
	tempPath, err := os.MkdirTemp(m.root, "."+slug+"-partial-")
	if err != nil {
		return BackupResult{}, fmt.Errorf("create backup staging directory: %w", err)
	}
	published := false
	defer func() {
		if !published {
			_ = os.RemoveAll(tempPath)
		}
	}()

	snapshotData, err := m.gh(ctx, "api", "--method", "GET", "repos/"+repository)
	if err != nil {
		return BackupResult{}, fmt.Errorf("read repository metadata: %w", err)
	}
	var snapshot RepositorySnapshot
	if err := json.Unmarshal(snapshotData, &snapshot); err != nil {
		return BackupResult{}, fmt.Errorf("decode repository metadata: %w", err)
	}
	if snapshot.FullName != repository {
		return BackupResult{}, fmt.Errorf("repository metadata mismatch: got %q", snapshot.FullName)
	}
	if err := os.WriteFile(filepath.Join(tempPath, "repository.json"), snapshotData, 0o600); err != nil {
		return BackupResult{}, fmt.Errorf("write repository metadata: %w", err)
	}

	mirror := filepath.Join(tempPath, "repository.git")
	if _, err := m.command(ctx, "gh", "repo", "clone", repository, mirror, "--", "--mirror"); err != nil {
		return BackupResult{}, fmt.Errorf("clone repository mirror: %w", err)
	}
	if _, err := m.command(ctx, "git", "--git-dir", mirror, "fsck", "--full"); err != nil {
		return BackupResult{}, fmt.Errorf("verify repository mirror: %w", err)
	}
	bundle := filepath.Join(tempPath, "repository.bundle")
	if _, err := m.command(ctx, "git", "--git-dir", mirror, "bundle", "create", bundle, "--all"); err != nil {
		return BackupResult{}, fmt.Errorf("create repository bundle: %w", err)
	}
	if _, err := m.command(ctx, "git", "--git-dir", mirror, "bundle", "verify", bundle); err != nil {
		return BackupResult{}, fmt.Errorf("verify repository bundle: %w", err)
	}

	exports := []struct {
		file     string
		endpoint string
	}{
		{"issues.json", "issues?state=all&per_page=100"},
		{"pulls.json", "pulls?state=all&per_page=100"},
		{"branches.json", "branches?per_page=100"},
		{"tags.json", "tags?per_page=100"},
		{"releases.json", "releases?per_page=100"},
	}
	exportErrors := map[string]string{}
	for _, item := range exports {
		data, exportErr := m.gh(ctx, "api", "--method", "GET", "repos/"+repository+"/"+item.endpoint, "--paginate", "--slurp")
		if exportErr != nil {
			exportErrors[item.file] = exportErr.Error()
			data = []byte("[]")
		}
		if err := os.WriteFile(filepath.Join(tempPath, item.file), data, 0o600); err != nil {
			return BackupResult{}, fmt.Errorf("write %s: %w", item.file, err)
		}
	}

	checksums := map[string]string{}
	for _, name := range []string{"repository.json", "repository.bundle", "issues.json", "pulls.json", "branches.json", "tags.json", "releases.json"} {
		sum, err := fileSHA256(filepath.Join(tempPath, name))
		if err != nil {
			return BackupResult{}, err
		}
		checksums[name] = sum
	}
	manifest := Manifest{Version: manifestVersion, Repository: repository, CreatedAt: createdAt.Format(time.RFC3339), Checksums: checksums}
	if len(exportErrors) > 0 {
		manifest.ExportErrors = exportErrors
	}
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return BackupResult{}, err
	}
	if err := os.WriteFile(filepath.Join(tempPath, "manifest.json"), append(manifestData, '\n'), 0o600); err != nil {
		return BackupResult{}, fmt.Errorf("write manifest: %w", err)
	}
	if _, err := m.verifyPath(ctx, tempPath); err != nil {
		return BackupResult{}, fmt.Errorf("verify staged backup: %w", err)
	}
	if err := os.Rename(tempPath, finalPath); err != nil {
		return BackupResult{}, fmt.Errorf("publish backup: %w", err)
	}
	published = true
	return BackupResult{Path: finalPath, Repository: repository, CreatedAt: manifest.CreatedAt}, nil
}

func (m *Manager) Verify(ctx context.Context, path string) (VerifiedBackup, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return VerifiedBackup{}, err
	}
	return m.verifyPath(ctx, absolute)
}

func (m *Manager) verifyPath(ctx context.Context, path string) (VerifiedBackup, error) {
	manifestData, err := os.ReadFile(filepath.Join(path, "manifest.json"))
	if err != nil {
		return VerifiedBackup{}, fmt.Errorf("read manifest: %w", err)
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return VerifiedBackup{}, fmt.Errorf("decode manifest: %w", err)
	}
	if manifest.Version != manifestVersion {
		return VerifiedBackup{}, fmt.Errorf("unsupported backup version %d", manifest.Version)
	}
	if _, _, err := normalizeRepository(manifest.Repository); err != nil {
		return VerifiedBackup{}, fmt.Errorf("invalid manifest repository: %w", err)
	}
	for name, want := range manifest.Checksums {
		if filepath.Base(name) != name {
			return VerifiedBackup{}, fmt.Errorf("unsafe checksum path %q", name)
		}
		got, err := fileSHA256(filepath.Join(path, name))
		if err != nil {
			return VerifiedBackup{}, err
		}
		if got != want {
			return VerifiedBackup{}, fmt.Errorf("checksum mismatch for %s", name)
		}
	}
	snapshotData, err := os.ReadFile(filepath.Join(path, "repository.json"))
	if err != nil {
		return VerifiedBackup{}, fmt.Errorf("read repository metadata: %w", err)
	}
	var snapshot RepositorySnapshot
	if err := json.Unmarshal(snapshotData, &snapshot); err != nil {
		return VerifiedBackup{}, fmt.Errorf("decode repository metadata: %w", err)
	}
	if snapshot.FullName != manifest.Repository {
		return VerifiedBackup{}, fmt.Errorf("backup repository mismatch")
	}
	mirror := filepath.Join(path, "repository.git")
	if _, err := m.command(ctx, "git", "--git-dir", mirror, "fsck", "--full"); err != nil {
		return VerifiedBackup{}, fmt.Errorf("verify mirror: %w", err)
	}
	if _, err := m.command(ctx, "git", "--git-dir", mirror, "bundle", "verify", filepath.Join(path, "repository.bundle")); err != nil {
		return VerifiedBackup{}, fmt.Errorf("verify bundle: %w", err)
	}
	return VerifiedBackup{Path: path, Manifest: manifest, Snapshot: snapshot}, nil
}

func (m *Manager) DeleteWithBackup(ctx context.Context, repository string) (BackupResult, error) {
	backup, err := m.Backup(ctx, repository)
	if err != nil {
		return BackupResult{}, err
	}
	if _, err := m.command(ctx, "gh", "repo", "delete", backup.Repository, "--yes"); err != nil {
		return backup, fmt.Errorf("backup saved at %s; delete failed: %w", backup.Path, err)
	}
	return backup, nil
}

func (m *Manager) RecreateEmpty(ctx context.Context, repository string) (BackupResult, error) {
	backup, err := m.Backup(ctx, repository)
	if err != nil {
		return BackupResult{}, err
	}
	verified, err := m.Verify(ctx, backup.Path)
	if err != nil {
		return BackupResult{}, err
	}
	if verified.Snapshot.Fork {
		return backup, fmt.Errorf("recreate empty is not supported for forks because the fork relationship cannot be restored")
	}
	if _, err := m.command(ctx, "gh", "repo", "delete", backup.Repository, "--yes"); err != nil {
		return backup, fmt.Errorf("backup saved at %s; delete failed: %w", backup.Path, err)
	}
	if _, err := m.createRepository(ctx, verified.Snapshot); err != nil {
		return backup, fmt.Errorf("repository deleted; backup saved at %s; recreate failed: %w", backup.Path, err)
	}
	if verified.Snapshot.Archived {
		if _, err := m.command(ctx, "gh", "repo", "archive", verified.Manifest.Repository, "--yes"); err != nil {
			return backup, fmt.Errorf("repository recreated; backup saved at %s; restoring archive state failed: %w", backup.Path, err)
		}
	}
	return backup, nil
}

func (m *Manager) Restore(ctx context.Context, backupPath string) error {
	verified, err := m.Verify(ctx, backupPath)
	if err != nil {
		return err
	}
	exists, err := m.repositoryExists(ctx, verified.Manifest.Repository)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("repository %s already exists", verified.Manifest.Repository)
	}
	if verified.Snapshot.Fork {
		return fmt.Errorf("restore is not supported for forks because the fork relationship cannot be reconstructed")
	}
	created, err := m.createRepository(ctx, verified.Snapshot)
	if err != nil {
		if created {
			return m.rollbackCreatedRepository(ctx, verified.Manifest.Repository, err)
		}
		return err
	}
	restoreRoot, err := os.MkdirTemp("", "gh-repo-manager-restore-")
	if err != nil {
		return m.rollbackCreatedRepository(ctx, verified.Manifest.Repository, fmt.Errorf("create restore staging directory: %w", err))
	}
	defer os.RemoveAll(restoreRoot)
	restoreMirror := filepath.Join(restoreRoot, "repository.git")
	if _, err := m.command(ctx, "git", "clone", "--mirror", filepath.Join(verified.Path, "repository.bundle"), restoreMirror); err != nil {
		return m.rollbackCreatedRepository(ctx, verified.Manifest.Repository, fmt.Errorf("materialize verified bundle: %w", err))
	}
	remote := m.remoteURL(verified.Manifest.Repository)
	if _, err := m.command(ctx, "git", "--git-dir", restoreMirror, "push", remote, "refs/heads/*:refs/heads/*", "refs/tags/*:refs/tags/*"); err != nil {
		cause := fmt.Errorf("push restored refs: %w; if GitHub authentication is missing for git, run 'gh auth setup-git'", err)
		return m.rollbackCreatedRepository(ctx, verified.Manifest.Repository, cause)
	}
	if verified.Snapshot.DefaultBranch != "" {
		if _, err := m.command(ctx, "gh", "repo", "edit", verified.Manifest.Repository, "--default-branch", verified.Snapshot.DefaultBranch); err != nil {
			return fmt.Errorf("restore default branch: %w", err)
		}
	}
	if verified.Snapshot.Archived {
		if _, err := m.command(ctx, "gh", "repo", "archive", verified.Manifest.Repository, "--yes"); err != nil {
			return fmt.Errorf("restore archive state: %w", err)
		}
	}
	return nil
}

func (m *Manager) ListBackups() ([]BackupResult, error) {
	entries, err := os.ReadDir(m.root)
	if errors.Is(err, os.ErrNotExist) {
		return []BackupResult{}, nil
	}
	if err != nil {
		return nil, err
	}
	results := make([]BackupResult, 0)
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		manifestData, err := os.ReadFile(filepath.Join(m.root, entry.Name(), "manifest.json"))
		if err != nil {
			continue
		}
		var manifest Manifest
		if json.Unmarshal(manifestData, &manifest) != nil || manifest.Version != manifestVersion {
			continue
		}
		results = append(results, BackupResult{Path: filepath.Join(m.root, entry.Name()), Repository: manifest.Repository, CreatedAt: manifest.CreatedAt})
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].CreatedAt != results[j].CreatedAt {
			return results[i].CreatedAt > results[j].CreatedAt
		}
		return results[i].Repository < results[j].Repository
	})
	return results, nil
}

func (m *Manager) createRepository(ctx context.Context, snapshot RepositorySnapshot) (bool, error) {
	visibility := strings.ToLower(strings.TrimSpace(snapshot.Visibility))
	if visibility == "" {
		if snapshot.Private {
			visibility = "private"
		} else {
			visibility = "public"
		}
	}
	args := []string{"repo", "create", snapshot.FullName, "--" + visibility}
	if snapshot.Description != "" {
		args = append(args, "--description", snapshot.Description)
	}
	if snapshot.Homepage != "" {
		args = append(args, "--homepage", snapshot.Homepage)
	}
	if _, err := m.command(ctx, "gh", args...); err != nil {
		return false, fmt.Errorf("create repository: %w", err)
	}
	editArgs := []string{
		"repo", "edit", snapshot.FullName,
		"--enable-issues=" + boolString(snapshot.HasIssues),
		"--enable-wiki=" + boolString(snapshot.HasWiki),
		"--enable-projects=" + boolString(snapshot.HasProjects),
		"--enable-discussions=" + boolString(snapshot.HasDiscussions),
	}
	if _, err := m.command(ctx, "gh", editArgs...); err != nil {
		return true, fmt.Errorf("restore repository settings: %w", err)
	}
	return true, nil
}

func (m *Manager) repositoryExists(ctx context.Context, repository string) (bool, error) {
	output, err := m.command(ctx, "gh", "api", "--method", "GET", "repos/"+repository)
	if err == nil {
		return true, nil
	}
	detail := strings.ToLower(string(output.Stderr))
	if strings.Contains(detail, "404") || strings.Contains(detail, "not found") {
		return false, nil
	}
	return false, fmt.Errorf("check repository existence: %w: %s", err, strings.TrimSpace(string(output.Stderr)))
}

func (m *Manager) gh(ctx context.Context, args ...string) ([]byte, error) {
	output, err := m.command(ctx, "gh", args...)
	if err != nil {
		detail := strings.TrimSpace(string(output.Stderr))
		if detail != "" {
			return nil, fmt.Errorf("%s", detail)
		}
		return nil, err
	}
	return output.Stdout, nil
}

func (m *Manager) command(ctx context.Context, name string, args ...string) (CommandOutput, error) {
	output, err := m.run(ctx, name, args...)
	if err == nil {
		return output, nil
	}
	detail := strings.TrimSpace(string(output.Stderr))
	if detail != "" {
		return output, fmt.Errorf("%s %s failed: %s: %w", name, strings.Join(args, " "), detail, err)
	}
	return output, fmt.Errorf("%s %s failed: %w", name, strings.Join(args, " "), err)
}

func normalizeRepository(repository string) (string, string, error) {
	repository = strings.TrimSpace(repository)
	parts := strings.Split(repository, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || strings.ContainsAny(repository, "\\\x00") {
		return "", "", fmt.Errorf("repository must use owner/name form")
	}
	for _, part := range parts {
		if part == "." || part == ".." || strings.Contains(part, string(filepath.Separator)) {
			return "", "", fmt.Errorf("invalid repository name")
		}
	}
	return repository, parts[0] + "--" + parts[1], nil
}

func uniquePath(base string) string {
	if _, err := os.Stat(base); errors.Is(err, os.ErrNotExist) {
		return base
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open %s: %w", filepath.Base(path), err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", fmt.Errorf("hash %s: %w", filepath.Base(path), err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func (m *Manager) rollbackCreatedRepository(ctx context.Context, repository string, cause error) error {
	if _, err := m.command(ctx, "gh", "repo", "delete", repository, "--yes"); err != nil {
		return fmt.Errorf("%w; rollback of newly created repository failed: %v", cause, err)
	}
	return cause
}
