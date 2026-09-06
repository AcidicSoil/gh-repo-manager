package command

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/AcidicSoil/gh-repo-manager/internal/lifecycle"
)

func TestHelpDocumentsRecoveryCommands(t *testing.T) {
	var out, errOut bytes.Buffer
	handled, code := Run(context.Background(), []string{"--help"}, &out, &errOut, &fakeService{})
	if !handled || code != 0 {
		t.Fatalf("handled=%v code=%d stderr=%q", handled, code, errOut.String())
	}
	for _, want := range []string{"backup OWNER/REPO", "backups", "verify BACKUP_DIR", "restore BACKUP_DIR", "delete-with-backup OWNER/REPO --yes", "recreate-empty OWNER/REPO --yes"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("help missing %q: %q", want, out.String())
		}
	}
}

func TestNoArgumentsLeavesTUIPathUnhandled(t *testing.T) {
	handled, code := Run(context.Background(), nil, &bytes.Buffer{}, &bytes.Buffer{}, &fakeService{})
	if handled || code != 0 {
		t.Fatalf("handled=%v code=%d", handled, code)
	}
}

func TestBackupAndVerifyPrintRecoveryPath(t *testing.T) {
	service := &fakeService{}
	var out, errOut bytes.Buffer
	handled, code := Run(context.Background(), []string{"backup", "alice/project"}, &out, &errOut, service)
	if !handled || code != 0 || !strings.Contains(out.String(), "/backups/alice--project") {
		t.Fatalf("backup handled=%v code=%d stdout=%q stderr=%q", handled, code, out.String(), errOut.String())
	}
	out.Reset()
	handled, code = Run(context.Background(), []string{"verify", "/backups/alice--project"}, &out, &errOut, service)
	if !handled || code != 0 || !strings.Contains(out.String(), "verified") {
		t.Fatalf("verify handled=%v code=%d stdout=%q stderr=%q", handled, code, out.String(), errOut.String())
	}
}

func TestDestructiveCommandsRequireExplicitYes(t *testing.T) {
	for _, args := range [][]string{{"delete-with-backup", "alice/project"}, {"recreate-empty", "alice/project"}} {
		service := &fakeService{}
		var out, errOut bytes.Buffer
		handled, code := Run(context.Background(), args, &out, &errOut, service)
		if !handled || code != 2 || !strings.Contains(errOut.String(), "--yes") || len(service.calls) != 0 {
			t.Fatalf("args=%v handled=%v code=%d calls=%v stderr=%q", args, handled, code, service.calls, errOut.String())
		}
	}
}

func TestRestoreSurfacesFailure(t *testing.T) {
	service := &fakeService{restoreErr: errors.New("repository already exists")}
	var out, errOut bytes.Buffer
	handled, code := Run(context.Background(), []string{"restore", "/backups/demo"}, &out, &errOut, service)
	if !handled || code != 1 || !strings.Contains(errOut.String(), "already exists") {
		t.Fatalf("handled=%v code=%d stdout=%q stderr=%q", handled, code, out.String(), errOut.String())
	}
}

type fakeService struct {
	calls      []string
	restoreErr error
}

func (f *fakeService) Backup(_ context.Context, repo string) (lifecycle.BackupResult, error) {
	f.calls = append(f.calls, "backup "+repo)
	return lifecycle.BackupResult{Repository: repo, Path: "/backups/" + strings.ReplaceAll(repo, "/", "--")}, nil
}
func (f *fakeService) DeleteWithBackup(_ context.Context, repo string) (lifecycle.BackupResult, error) {
	f.calls = append(f.calls, "delete-with-backup "+repo)
	return lifecycle.BackupResult{Repository: repo, Path: "/backups/" + strings.ReplaceAll(repo, "/", "--")}, nil
}
func (f *fakeService) RecreateEmpty(_ context.Context, repo string) (lifecycle.BackupResult, error) {
	f.calls = append(f.calls, "recreate-empty "+repo)
	return lifecycle.BackupResult{Repository: repo, Path: "/backups/" + strings.ReplaceAll(repo, "/", "--")}, nil
}
func (f *fakeService) Verify(_ context.Context, path string) (lifecycle.VerifiedBackup, error) {
	f.calls = append(f.calls, "verify "+path)
	return lifecycle.VerifiedBackup{Path: path, Manifest: lifecycle.Manifest{Repository: "alice/project"}}, nil
}
func (f *fakeService) Restore(_ context.Context, path string) error {
	f.calls = append(f.calls, "restore "+path)
	return f.restoreErr
}
func (f *fakeService) ListBackups() ([]lifecycle.BackupResult, error) {
	f.calls = append(f.calls, "backups")
	return []lifecycle.BackupResult{{Repository: "alice/project", Path: "/backups/alice--project"}}, nil
}
