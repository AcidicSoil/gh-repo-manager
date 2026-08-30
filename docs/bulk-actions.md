# Bulk actions guide

`gh repo-manager` can apply one operation to the repositories you have selected in the browser. This guide documents the bulk-action behavior currently shipped on `main`.

## Select repositories

In the repository browser:

- Move focus with `j` / `k` or the arrow keys.
- Press `Space` to toggle the focused repository.
- Press `a` to select every repository matching the current filters.
- Press `c` to clear the selection.
- Filtering and owner changes do not discard existing selections because selections are tracked by `owner/name`.
- Press `g` to open bulk actions for the current selection. The palette scrolls inside the terminal when all actions do not fit at once.

## Built-in actions

The action palette currently provides:

| Action | Values | GitHub CLI operation per selected repository |
| --- | --- | --- |
| Archive | — | `gh repo archive OWNER/REPO --yes` |
| Unarchive | — | `gh repo unarchive OWNER/REPO --yes` |
| Change visibility | `public`, `private`, `internal` | `gh repo edit OWNER/REPO --visibility VALUE --accept-visibility-change-consequences` |
| Issues | `on`, `off` | `gh repo edit OWNER/REPO --enable-issues=BOOL` |
| Wiki | `on`, `off` | `gh repo edit OWNER/REPO --enable-wiki=BOOL` |
| Projects | `on`, `off` | `gh repo edit OWNER/REPO --enable-projects=BOOL` |
| Discussions | `on`, `off` | `gh repo edit OWNER/REPO --enable-discussions=BOOL` |
| Sync fork | — | `gh repo sync OWNER/REPO` |
| Delete | — | `gh repo delete OWNER/REPO --yes` |
| Custom gh argv | JSON argv template | Runs the validated arguments through the current `gh` authentication context |

`BOOL` is `true` for `on` and `false` for `off`.

The app previews built-in operations before execution. Delete and custom operations are marked destructive and require the additional confirmation used by the action flow.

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

Review and confirmation semantics are unchanged by scrolling: non-destructive actions execute from the review screen; destructive actions continue to a second confirmation screen before execution.

The operation uses the same active GitHub CLI authentication context as the rest of `gh repo-manager`. Permissions and GitHub-side policy still determine whether an individual operation succeeds.
