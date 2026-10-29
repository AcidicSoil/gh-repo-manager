package command

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/AcidicSoil/gh-repo-manager/internal/lifecycle"
)

type Service interface {
	Backup(context.Context, string) (lifecycle.BackupResult, error)
	DeleteWithBackup(context.Context, string) (lifecycle.BackupResult, error)
	RecreateEmpty(context.Context, string) (lifecycle.BackupResult, error)
	Verify(context.Context, string) (lifecycle.VerifiedBackup, error)
	Restore(context.Context, string) error
	ListBackups() ([]lifecycle.BackupResult, error)
}

func Run(ctx context.Context, args []string, out, errOut io.Writer, service Service) (bool, int) {
	if len(args) == 0 {
		return false, 0
	}
	command := args[0]
	switch command {
	case "help", "--help", "-h":
		writeHelp(out)
		return true, 0
	case "backup":
		if len(args) != 2 {
			return usageError(errOut, "usage: gh repo-manager backup OWNER/REPO")
		}
		result, err := service.Backup(ctx, args[1])
		if err != nil {
			return commandError(errOut, err)
		}
		fmt.Fprintf(out, "backup created\nrepository: %s\npath: %s\n", result.Repository, result.Path)
		return true, 0
	case "backups":
		if len(args) != 1 {
			return usageError(errOut, "usage: gh repo-manager backups")
		}
		backups, err := service.ListBackups()
		if err != nil {
			return commandError(errOut, err)
		}
		if len(backups) == 0 {
			fmt.Fprintln(out, "no backups found")
			return true, 0
		}
		for _, backup := range backups {
			fmt.Fprintf(out, "%s\t%s\n", backup.Repository, backup.Path)
		}
		return true, 0
	case "verify":
		if len(args) != 2 {
			return usageError(errOut, "usage: gh repo-manager verify BACKUP_DIR")
		}
		verified, err := service.Verify(ctx, args[1])
		if err != nil {
			return commandError(errOut, err)
		}
		fmt.Fprintf(out, "verified\nrepository: %s\npath: %s\n", verified.Manifest.Repository, verified.Path)
		return true, 0
	case "restore":
		if len(args) != 2 {
			return usageError(errOut, "usage: gh repo-manager restore BACKUP_DIR")
		}
		verified, err := service.Verify(ctx, args[1])
		if err != nil {
			return commandError(errOut, err)
		}
		if err := service.Restore(ctx, args[1]); err != nil {
			return commandError(errOut, err)
		}
		fmt.Fprintf(out, "restored\nrepository: %s\n", verified.Manifest.Repository)
		return true, 0
	case "delete-with-backup":
		if len(args) != 3 || args[2] != "--yes" {
			return usageError(errOut, "destructive command requires --yes\nusage: gh repo-manager delete-with-backup OWNER/REPO --yes")
		}
		result, err := service.DeleteWithBackup(ctx, args[1])
		if err != nil {
			return commandError(errOut, err)
		}
		fmt.Fprintf(out, "deleted after verified backup\nrepository: %s\nbackup: %s\n", result.Repository, result.Path)
		return true, 0
	case "recreate-empty":
		if len(args) != 3 || args[2] != "--yes" {
			return usageError(errOut, "destructive command requires --yes\nusage: gh repo-manager recreate-empty OWNER/REPO --yes")
		}
		result, err := service.RecreateEmpty(ctx, args[1])
		if err != nil {
			return commandError(errOut, err)
		}
		fmt.Fprintf(out, "recreated empty after verified backup\nrepository: %s\nbackup: %s\n", result.Repository, result.Path)
		return true, 0
	default:
		fmt.Fprintf(errOut, "unknown command %q\n\n", command)
		writeHelp(errOut)
		return true, 2
	}
}

func writeHelp(out io.Writer) {
	fmt.Fprintln(out, strings.TrimSpace(`gh repo-manager

Run without arguments to open the TUI.

GitHub Actions permissions:
  actions enable REPO...|all [--owner OWNER] [--dry-run] [--yes]
  actions disable REPO...|all [--owner OWNER] [--dry-run] [--yes]
  actions status REPO...|all [--owner OWNER]

Recovery commands:
  backup OWNER/REPO                    Create and verify a local recovery backup
  backups                              List local recovery backups
  verify BACKUP_DIR                    Verify checksums, Git mirror, and bundle
  restore BACKUP_DIR                   Recreate a missing repository from a backup
  delete-with-backup OWNER/REPO --yes  Back up, verify, then delete
  recreate-empty OWNER/REPO --yes      Back up, verify, then recreate with clean history

Set GH_REPO_MANAGER_BACKUP_DIR to override the default backup directory.`))
}

func usageError(errOut io.Writer, message string) (bool, int) {
	fmt.Fprintln(errOut, message)
	return true, 2
}

func commandError(errOut io.Writer, err error) (bool, int) {
	fmt.Fprintln(errOut, err)
	return true, 1
}
