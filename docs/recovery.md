# Repository recovery

`gh-repo-manager` keeps destructive repository work recoverable by creating a verified local artifact before the safe delete and clean-reset workflows continue.

## Create a backup

From the TUI, focus a repository and press `b`. If a selection already exists, the backup action uses that selection.

From the command line:

```sh
gh repo-manager backup OWNER/REPO
```

Backups default to `~/gh-repo-manager-backups`. Override the root with `GH_REPO_MANAGER_BACKUP_DIR`.

A backup is published only after the tool verifies the Git mirror, creates and verifies a complete Git bundle, and checks the recorded SHA-256 values. Failed staging directories are removed instead of appearing as usable backups.

## Inspect and verify backups

List known backups:

```sh
gh repo-manager backups
```

Verify one before recovery:

```sh
gh repo-manager verify BACKUP_DIR
```

Verification checks the manifest version, repository identity, recorded file hashes, mirror object integrity, and bundle integrity.

## Delete with a recovery point

Press `d` in the TUI for the safety-first delete path. The action creates and verifies the backup before it issues the GitHub deletion request. If backup creation or verification fails, deletion does not run.

The command-line equivalent requires an explicit destructive flag:

```sh
gh repo-manager delete-with-backup OWNER/REPO --yes
```

The raw **Delete** action remains in the full TUI action palette for intentional no-new-backup deletion.

## Recreate a repository with clean history

Use **Recreate empty** in the TUI, or run:

```sh
gh repo-manager recreate-empty OWNER/REPO --yes
```

The operation creates and verifies a backup, deletes the repository, and recreates the same `OWNER/REPO` without restoring Git refs. It reapplies visibility, description/homepage where present, and the Issues, Wiki, Projects, and Discussions feature toggles. The TUI allows one repository per recreate-empty operation.

Use this operation when the remote repository itself should remain but its Git history should start over. Recreate-empty refuses fork repositories because recreating them as ordinary repositories would lose the GitHub fork relationship.

## Restore a missing repository

Restore from a verified backup with:

```sh
gh repo-manager restore BACKUP_DIR
```

Restore refuses to overwrite an existing `OWNER/REPO`. It also refuses fork backups because the current restore contract cannot reconstruct the GitHub fork relationship safely. For supported repositories, restore recreates the missing repository, materializes the checksum-protected bundle, pushes branches and tags, restores the default branch, reapplies basic repository settings, and restores archived state when applicable.

If Git can read the repository but cannot authenticate for the push, run:

```sh
gh auth setup-git
```

Then retry. If the initial bundle materialization or ref push fails, the tool removes the newly created partial remote automatically so the verified backup remains ready for a clean retry.

## Recovery boundary

The backup also exports issues, pull requests, branches, tags, and releases as JSON reference data. Those exports help preserve the old repository record, but the built-in restore path does not recreate GitHub issue or pull-request history.

The current restore contract does not restore issue/PR comments, Actions secrets, webhooks, collaborators, environments, branch-protection rules, or other account-side secrets and administrative configuration. GitHub does not expose secret values for backup through this tool.
