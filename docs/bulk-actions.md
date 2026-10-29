# Bulk actions guide

`gh repo-manager` can apply one operation to the repositories you have selected in the browser. This guide documents repository actions in `gh repo-manager`.

## Select repositories

In the repository browser:

- Press `Enter` to manage the focused repository. If nothing is selected, the TUI selects that repository and opens the action palette.
- Move focus with `j` / `k` or the arrow keys.
- Press `Space` to toggle the focused repository.
- Press `a` to select every repository matching the current filters.
- Press `c` to clear the selection.
- Filtering and owner changes do not discard existing selections because selections are tracked by `owner/name`.
- Press `g` to open all actions for the current selection. Wide terminals show the action set in two columns; narrow terminals scroll the palette.
- Press `b` to go directly to **Backup**. If nothing is selected, the focused repository becomes the selection.
- Press `d` to go directly to **Backup + delete**. This safety-first shortcut creates and verifies the backup before deletion can run.
- Press `?` at any time in the browser to open the complete keyboard reference.

## Built-in actions

The action palette currently provides:

| Action | Values | GitHub CLI operation per selected repository |
| --- | --- | --- |
| Backup | — | Verified Git mirror, bundle, and metadata backup |
| Archive | — | `gh repo archive OWNER/REPO --yes` |
| Unarchive | — | `gh repo unarchive OWNER/REPO --yes` |
| Change visibility | `public`, `private`, `internal` | `gh repo edit OWNER/REPO --visibility VALUE --accept-visibility-change-consequences` |
| Issues | `on`, `off` | `gh repo edit OWNER/REPO --enable-issues=BOOL` |
| Wiki | `on`, `off` | `gh repo edit OWNER/REPO --enable-wiki=BOOL` |
| Projects | `on`, `off` | `gh repo edit OWNER/REPO --enable-projects=BOOL` |
| Discussions | `on`, `off` | `gh repo edit OWNER/REPO --enable-discussions=BOOL` |
| GitHub Actions | `status`, `enable`, `disable` | `gh api repos/OWNER/REPO/actions/permissions --jq .enabled` or `gh api --method PUT repos/OWNER/REPO/actions/permissions -F enabled=BOOL` |
| Sync fork | — | `gh repo sync OWNER/REPO` |
| Backup + delete | — | Verify a local recovery backup, then `gh repo delete OWNER/REPO --yes` |
| Recreate empty | — | Verify a backup, delete, then recreate the repository without Git history |
| Delete | — | `gh repo delete OWNER/REPO --yes` without creating a new backup |
| Custom gh argv | JSON argv template | Runs the validated arguments through the current `gh` authentication context |

`BOOL` is `true` for `on` and `false` for `off`.

The action palette describes the focused operation and marks destructive operations with `[!]`. Focus uses a full-row highlight, destructive labels and confirmations use the danger treatment, and batch results distinguish running, success, and failure states. These colors are supplemental; the same markers and status words remain present with `NO_COLOR`. The review screen names the target repositories. Single-command actions preview the generated `gh` command; lifecycle actions describe the managed workflow instead. Backup + delete, Recreate empty, raw Delete, and custom operations require a second destructive confirmation before execution. Recreate empty accepts exactly one selected repository in the TUI.

## GitHub Actions permissions

Use `gh repo-manager actions enable|disable|status <repo...|all>` to manage GitHub
Actions independently of Issues, Wiki, and Discussions. The command accepts
`--owner`, `--dry-run`, and `--yes`. It displays the affected targets and prompts
for confirmation before mutations (unless `--yes` is supplied), preserves
per-repository success/error output, and exits nonzero after any failure.

The TUI also provides **GitHub Actions** in the existing bulk-action palette.
Choose `status` to read each repository permission; choose `enable` or `disable`
to preview each request and explicitly confirm before applying it. Results show
per-repository Enabled/Disabled status or the permission error. Existing action
shortcuts are unchanged.

## Authentication requirements

Bulk actions use the same active GitHub CLI authentication context as repository discovery. A normal browser-based `gh auth login` supplies GitHub CLI's baseline scopes (`repo`, `read:org`, and `gist`), but GitHub CLI documents one additional requirement for the built-in action set: repository deletion requires the `delete_repo` OAuth scope.

For a stored GitHub CLI login, enable that scope before using **Delete**:

```sh
gh auth refresh -h github.com -s delete_repo
gh auth status
```

The scope only authorizes the CLI to request deletion; GitHub still checks whether the signed-in account has permission to delete each selected repository.

If `gh` is authenticated through `GH_TOKEN`, `GITHUB_TOKEN`, or another externally supplied token, the token itself must already have the permissions required by the requested operation. `gh auth refresh` changes GitHub CLI's stored credentials, not an externally supplied token.

Custom operations are intentionally open-ended and can invoke commands that require scopes beyond the built-in action set. Verify the requirements of the selected `gh` command before confirming a custom mutation. The TUI does not silently broaden authentication scopes.

## Custom GitHub CLI operations

Custom operations let you apply another `gh` command to every selected repository without adding a new built-in action. Enter a JSON array of arguments **without** the `gh` executable. The array must contain exactly one `{repo}` item, and `{repo}` must be its own argument.

For example, to request each selected repository's name:

```json
["repo", "view", "{repo}", "--json", "name"]
```

For a selected repository such as `AcidicSoil/example`, the app substitutes the placeholder and invokes the equivalent of:

```sh
gh repo view AcidicSoil/example --json name
```

Invalid templates are rejected before execution. In particular:

- an empty array is invalid;
- including `"gh"` as the first item is invalid;
- omitting `{repo}` is invalid;
- including `{repo}` more than once is invalid;
- embedding `{repo}` inside another string is invalid.

Custom operations are intentionally treated as destructive because the arbitrary `gh` arguments may mutate repository state. Review the preview and confirmation before executing them.

## Results and failures

Operations run once per selected `owner/name`. The batch-results view stays within the current terminal, reports `Progress: current/total` plus success/failure counts, and keeps per-repository outcomes visible until dismissed. During execution, the currently running item stays in view.

For result lists longer than the available viewport, use `j` / `k` or the arrow keys for single-row scrolling, `PageUp` / `PageDown` for page scrolling, and `Home` / `End` for the first / last result. `Enter` or `Esc` returns to the browser after the batch completes.

Non-destructive actions execute from the review screen. Destructive actions continue to a second confirmation screen. Backup + delete states that deletion is blocked until recovery backup verification succeeds. Recreate empty states that GitHub Git history will be removed after the backup succeeds. Raw Delete explicitly states that it creates no new backup.

The operation uses the same active GitHub CLI authentication context as the rest of `gh repo-manager`. Permissions and GitHub-side policy still determine whether an individual operation succeeds.
