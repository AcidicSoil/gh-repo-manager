package lifecycle

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackupCreatesVerifiedRecoverableArtifact(t *testing.T) {
	root := t.TempDir()
	runner := newFakeRunner(t)
	manager := NewManager(root, runner.run, func() time.Time {
		return time.Date(2026, 9, 6, 8, 0, 0, 0, time.UTC)
	})

	result, err := manager.Backup(context.Background(), "alice/project")
	if err != nil {
		t.Fatalf("Backup() error = %v", err)
	}
	if !strings.Contains(result.Path, "alice--project--20260906T080000Z") {
		t.Fatalf("backup path = %q", result.Path)
	}
	for _, name := range []string{"manifest.json", "repository.json", "repository.bundle", "repository.git", "issues.json", "pulls.json"} {
		if _, err := os.Stat(filepath.Join(result.Path, name)); err != nil {
			t.Fatalf("backup missing %s: %v", name, err)
		}
	}
	if _, err := manager.Verify(context.Background(), result.Path); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
}

func TestBackupFailureDoesNotPublishPartialBackup(t *testing.T) {
	root := t.TempDir()
	runner := newFakeRunner(t)
	runner.failClone = true
	manager := NewManager(root, runner.run, time.Now)

	if _, err := manager.Backup(context.Background(), "alice/project"); err == nil {
		t.Fatal("Backup() error = nil")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("partial backup leaked: %#v", entries)
	}
}

func TestRecreateEmptyBacksUpBeforeDeleteAndPreservesSettings(t *testing.T) {
	root := t.TempDir()
	runner := newFakeRunner(t)
	manager := NewManager(root, runner.run, func() time.Time {
		return time.Date(2026, 9, 6, 8, 5, 0, 0, time.UTC)
	})

	result, err := manager.RecreateEmpty(context.Background(), "alice/project")
	if err != nil {
		t.Fatalf("RecreateEmpty() error = %v", err)
	}
	if _, err := manager.Verify(context.Background(), result.Path); err != nil {
		t.Fatalf("backup was not verified: %v", err)
	}
	joined := strings.Join(runner.calls, "\n")
	deleteAt := strings.Index(joined, "gh repo delete alice/project --yes")
	createAt := strings.Index(joined, "gh repo create alice/project --private")
	if deleteAt < 0 || createAt < 0 || deleteAt > createAt {
		t.Fatalf("lifecycle order is wrong:\n%s", joined)
	}
	for _, want := range []string{"--description demo repository", "--enable-issues=true", "--enable-wiki=false", "--enable-projects=true", "--enable-discussions=true"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("recreate did not preserve %q:\n%s", want, joined)
		}
	}
}

func TestRestoreRecreatesRepositoryAndPushesHeadsAndTags(t *testing.T) {
	root := t.TempDir()
	runner := newFakeRunner(t)
	manager := NewManager(root, runner.run, func() time.Time {
		return time.Date(2026, 9, 6, 8, 10, 0, 0, time.UTC)
	})
	backup, err := manager.Backup(context.Background(), "alice/project")
	if err != nil {
		t.Fatal(err)
	}

	remote := filepath.Join(t.TempDir(), "restored.git")
	if out, err := exec.Command("git", "init", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %v: %s", err, out)
	}
	runner.repoMissing = true
	manager.remoteURL = func(string) string { return remote }

	if err := manager.Restore(context.Background(), backup.Path); err != nil {
		t.Fatalf("Restore() error = %v", err)
	}
	out, err := exec.Command("git", "--git-dir", remote, "show-ref", "--verify", "refs/heads/main").CombinedOutput()
	if err != nil {
		t.Fatalf("restored main missing: %v: %s", err, out)
	}
}

func TestRestoreRefusesToOverwriteExistingRepository(t *testing.T) {
	root := t.TempDir()
	runner := newFakeRunner(t)
	manager := NewManager(root, runner.run, time.Now)
	backup, err := manager.Backup(context.Background(), "alice/project")
	if err != nil {
		t.Fatal(err)
	}
	runner.repoMissing = false
	if err := manager.Restore(context.Background(), backup.Path); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("Restore() error = %v", err)
	}
}

type fakeRunner struct {
	t           *testing.T
	calls       []string
	failClone   bool
	repoMissing bool
	fork        bool
}

func newFakeRunner(t *testing.T) *fakeRunner { return &fakeRunner{t: t} }

func (f *fakeRunner) run(ctx context.Context, name string, args ...string) (CommandOutput, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	if name == "gh" {
		return f.runGH(args...)
	}
	cmd := exec.CommandContext(ctx, name, args...)
	stdout, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return CommandOutput{Stdout: stdout, Stderr: exitErr.Stderr}, err
		}
	}
	return CommandOutput{Stdout: stdout}, err
}

func (f *fakeRunner) runGH(args ...string) (CommandOutput, error) {
	joined := strings.Join(args, " ")
	if len(args) >= 4 && args[0] == "repo" && args[1] == "clone" {
		if f.failClone {
			return CommandOutput{Stderr: []byte("clone failed")}, errors.New("clone failed")
		}
		destination := args[3]
		createMirror(f.t, destination)
		return CommandOutput{}, nil
	}
	if len(args) >= 3 && args[0] == "api" && args[1] == "--method" && args[2] == "GET" {
		endpoint := args[3]
		if endpoint == "repos/alice/project" {
			if f.repoMissing {
				return CommandOutput{Stderr: []byte("HTTP 404: Not Found")}, errors.New("exit 1")
			}
			metadata := `{"full_name":"alice/project","name":"project","owner":{"login":"alice"},"private":true,"visibility":"private","description":"demo repository","homepage":"","archived":false,"fork":false,"has_issues":true,"has_projects":true,"has_wiki":false,"has_discussions":true,"default_branch":"main"}`
			if f.fork {
				metadata = strings.Replace(metadata, `"fork":false`, `"fork":true`, 1)
			}
			return CommandOutput{Stdout: []byte(metadata)}, nil
		}
		return CommandOutput{Stdout: []byte("[]")}, nil
	}
	if strings.HasPrefix(joined, "repo create ") || strings.HasPrefix(joined, "repo edit ") || strings.HasPrefix(joined, "repo delete ") || strings.HasPrefix(joined, "repo archive ") {
		return CommandOutput{}, nil
	}
	return CommandOutput{}, nil
}

func createMirror(t *testing.T, destination string) {
	t.Helper()
	source := t.TempDir()
	mustRun(t, source, "git", "init", "-b", "main")
	mustRun(t, source, "git", "config", "user.name", "Test")
	mustRun(t, source, "git", "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(source, "README.md"), []byte("demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, source, "git", "add", "README.md")
	mustRun(t, source, "git", "commit", "-m", "initial")
	mustRun(t, source, "git", "tag", "v1")
	mustRun(t, "", "git", "clone", "--mirror", source, destination)
}

func mustRun(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %s: %v: %s", name, strings.Join(args, " "), err, out)
	}
}

func TestRestoreRollsBackNewRemoteWhenPushFails(t *testing.T) {
	root := t.TempDir()
	runner := newFakeRunner(t)
	manager := NewManager(root, runner.run, time.Now)
	backup, err := manager.Backup(context.Background(), "alice/project")
	if err != nil {
		t.Fatal(err)
	}
	runner.repoMissing = true
	manager.remoteURL = func(string) string { return filepath.Join(t.TempDir(), "missing", "remote.git") }

	if err := manager.Restore(context.Background(), backup.Path); err == nil {
		t.Fatal("Restore() error = nil, want push failure")
	}
	joined := strings.Join(runner.calls, "\n")
	if !strings.Contains(joined, "gh repo delete alice/project --yes") {
		t.Fatalf("restore did not roll back created remote:\n%s", joined)
	}
}

func TestRecreateEmptyRefusesForkBeforeDeletion(t *testing.T) {
	root := t.TempDir()
	runner := newFakeRunner(t)
	runner.fork = true
	manager := NewManager(root, runner.run, time.Now)

	if _, err := manager.RecreateEmpty(context.Background(), "alice/project"); err == nil || !strings.Contains(err.Error(), "fork") {
		t.Fatalf("RecreateEmpty() error = %v", err)
	}
	for _, call := range runner.calls {
		if call == "gh repo delete alice/project --yes" {
			t.Fatalf("fork was deleted before unsupported relationship was rejected: %v", runner.calls)
		}
	}
}

func TestRestoreRefusesForkBeforeCreatingRemote(t *testing.T) {
	root := t.TempDir()
	runner := newFakeRunner(t)
	runner.fork = true
	manager := NewManager(root, runner.run, time.Now)
	backup, err := manager.Backup(context.Background(), "alice/project")
	if err != nil {
		t.Fatal(err)
	}
	runner.repoMissing = true
	callsBefore := len(runner.calls)

	if err := manager.Restore(context.Background(), backup.Path); err == nil || !strings.Contains(err.Error(), "fork") {
		t.Fatalf("Restore() error = %v", err)
	}
	for _, call := range runner.calls[callsBefore:] {
		if strings.HasPrefix(call, "gh repo create ") {
			t.Fatalf("fork restore created a standalone repository: %v", runner.calls[callsBefore:])
		}
	}
}
