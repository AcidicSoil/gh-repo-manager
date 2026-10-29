# gh-repo-manager

A Bubble Tea v2 TUI for GitHub repositories, packaged as a standalone binary and a GitHub CLI extension.

## Requirements

- Go 1.25 or newer
- GitHub CLI (`gh`) on `PATH`
- Git on `PATH` for backup verification and restore
- An active GitHub CLI authentication session (`gh auth login`)

## GitHub authentication and scopes

`gh-repo-manager` uses the active GitHub CLI authentication context rather than storing its own token. A normal browser-based `gh auth login` supplies GitHub CLI's baseline scopes (`repo`, `read:org`, and `gist`), which cover repository discovery and the built-in archive, visibility, feature-toggle, and fork-sync operations when your GitHub account itself has permission to perform them.

Repository deletion is the exception: GitHub CLI requires the additional `delete_repo` OAuth scope. If you want the built-in **Delete** action to work, authorize that scope once for the active GitHub host:

```sh
gh auth refresh -h github.com -s delete_repo
gh auth status
```

If you authenticate through `GH_TOKEN`, `GITHUB_TOKEN`, or another externally supplied token instead of GitHub CLI's stored login, that token must already carry the permissions required by the operation; `gh auth refresh` does not expand an externally supplied token.

Custom `gh` argv operations can invoke commands outside the built-in action set and may therefore require additional scopes. Check the corresponding `gh` command documentation before running a custom mutation. `gh-repo-manager` does not request broader credentials automatically.

## Build

```sh
go build -o ./gh-repo-manager ./cmd/gh-repo-manager
```

## Run standalone

Build the binary, then run it directly:

```sh
./gh-repo-manager
```

The program uses the active `gh` authentication context, discovers the signed-in user and accessible organizations, and displays repository metadata for the signed-in user.

The browser is self-guided: the focused repository shows contextual **Quick actions**, the footer keeps the primary commands visible, and `?` opens the complete keyboard reference. Press `Enter` to manage the focused repository immediately. Use `Space` for multi-select, `g` for the full action palette, `b` for a verified backup, or `d` for the safer backup-and-delete flow. Raw deletion remains available in the action palette and still requires separate destructive confirmation.

## Appearance and terminal support

The TUI uses Lip Gloss v2 for a restrained semantic palette: accent for focus and keybindings, green for success, amber for warnings and running work, and red for destructive actions. Bubble Tea queries the terminal background so light and dark terminals receive appropriate contrast, and its renderer down-samples the palette to the terminal's supported color profile.

Color is never the only signal: focus markers, `[x]` selection, `[!]` destructive labels, status words, and confirmation copy remain meaningful in monochrome. Set `NO_COLOR=1` (or use `TERM=dumb`) to disable color. Layout measurement is ANSI-aware, so styling does not change clipping, alignment, or terminal-width guarantees.

## Run as a GitHub CLI extension

From the repository root, build the root-level executable and install the local repository as an extension:

```sh
go build -o ./gh-repo-manager ./cmd/gh-repo-manager
gh extension install .
gh repo-manager
```

The same binary is invoked by `gh repo-manager`. To refresh an existing local installation after rebuilding, remove it and install the checkout again:

```sh
gh extension remove repo-manager
gh extension install .
```

## Browser controls

- `j` / `k` or arrow keys: move repository focus
- `PageUp` / `PageDown`: move by one visible page; `Home` / `End`: jump to the first / last repository
- `Enter`: manage the focused repository; if nothing is selected, the TUI selects it and opens the action palette
- `Space`: toggle the focused repository; `a`: select all visible repositories; `c`: clear all selections
- `s`: cycle sort field; `S`: reverse sort direction
- `v`: cycle visibility; `x`: cycle active/archived; `f`: cycle source/fork
- `/`: edit plain-text search; `r`: edit regex search
- `Tab` or `]`: switch to the next owner; `[`: switch to the previous owner
- `g`: open all actions for the current selection
- `b`: create a verified recovery backup; if nothing is selected, back up the focused repository
- `d`: create and verify a backup, then delete; if nothing is selected, use the focused repository
- `?`: open or close the full keyboard-help view
- Mouse click on a visible repository row: focus and toggle it
- `Esc`: close / cancel an active dialog or action; from the browser, `Esc` or `q` quits

Repositories default to **name ascending**. Sorting is deterministic and can use name, update time, visibility, archived state, or fork/source state. Focus is preserved by `owner/name` across search, filter, sort, and resize operations whenever that repository remains visible. Selections are also keyed by `owner/name`, so filtering, sorting, or switching owners does not discard prior selections.

The TUI responds to live terminal resizing. Normal layouts support `120x40`, `80x24`, and `50x16`; below `40x12` the app shows a concise resize instruction instead of overflowing. Wide action palettes use two columns so the complete built-in action set remains discoverable; narrow palettes scroll inside the terminal. The focused action includes a plain-language description. Reviews name the affected repository targets. Built-in actions are previewed before execution; delete and custom operations require an additional confirmation. Custom operations accept a JSON array of `gh` arguments containing exactly one `{repo}` item, for example `["repo","view","{repo}","--json","name"]`.

## GitHub Actions permissions

In the TUI, select repositories, press `g`, choose **GitHub Actions**, then select
`status`, `enable`, or `disable`. Status runs directly after review; changes
require an explicit confirmation and report individual repository outcomes.

The CLI supports the same permissions using the active GitHub authentication:

```sh
gh repo-manager actions status all
gh repo-manager actions status repo-one OWNER/repo-two
gh repo-manager actions disable repo-one repo-two
gh repo-manager actions disable all --dry-run
gh repo-manager actions enable all --owner SomeOrg --yes
```

`enable` and `disable` confirm before changing anything unless `--yes` is supplied.
`--dry-run` previews every target without performing a mutation. `status` is read-only
and needs no confirmation. Repository targets accept names, `OWNER/repo`, and
`https://github.com/OWNER/repo` URLs; `all` cannot be combined with explicit targets.
The `all` selector uses the GitHub CLI repository list limit of 1000.
The command continues after individual repository errors but returns exit code 1 if any fail.
You must have repository admin permission and token authorization to change Actions settings.

## Recovery and clean-reset commands

Run `gh repo-manager` without arguments for the TUI. Recovery commands also work directly:

```sh
gh repo-manager backup OWNER/REPO
gh repo-manager backups
gh repo-manager verify BACKUP_DIR
gh repo-manager restore BACKUP_DIR
gh repo-manager delete-with-backup OWNER/REPO --yes
gh repo-manager recreate-empty OWNER/REPO --yes
```

Backups default to `~/gh-repo-manager-backups`. Set `GH_REPO_MANAGER_BACKUP_DIR` to use another directory. Each published backup contains a Git mirror, a checksum-protected Git bundle, repository metadata, and issue/PR/branch/tag/release exports. Backup publication occurs only after checksum, `git fsck`, and bundle verification pass.

`restore` recreates a missing repository, restores branches and tags from the verified bundle, and reapplies basic repository settings. Issue and pull-request exports are preserved for reference; the restore command does not recreate GitHub issue/PR history, comments, secrets, webhooks, collaborators, or branch protection. See `docs/recovery.md` for the recovery contract and failure behavior.

`recreate-empty` is the clean-history reset. It first publishes and verifies a recovery backup, deletes the repository, and recreates the same repository name with its visibility and basic feature settings but no Git history. The TUI limits this operation to one selected repository at a time.

## Build precompiled extension binaries locally

Create the Linux, macOS, and Windows amd64/arm64 binaries used by a precompiled GitHub CLI extension release:

```sh
go run ./cmd/package-release -out ./dist
```

The command produces `gh-repo-manager-<os>-<arch>` binaries, with `.exe` for Windows. Release publishing is intentionally separate; this repository does not require a GitHub Actions workflow to build these artifacts.

## Test and verify

```sh
gofmt -w ./cmd ./internal
go test ./...
go vet ./...
go build ./...
```

Tests inject the `gh` command boundary, so they do not require live GitHub authentication or network access.
