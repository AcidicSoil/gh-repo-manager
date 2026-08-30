# gh-repo-manager

A Bubble Tea v2 TUI for GitHub repositories, packaged as a standalone binary and a GitHub CLI extension.

## Requirements

- Go 1.25 or newer
- GitHub CLI (`gh`) on `PATH`
- An active GitHub CLI authentication session (`gh auth login`)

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

## Run as a GitHub CLI extension

From the repository root, build the root-level executable and install the local repository as an extension:

```sh
go build -o ./gh-repo-manager ./cmd/gh-repo-manager
gh extension install . --force
gh repo-manager
```

The same binary is invoked by `gh repo-manager`. Remove the local extension with:

```sh
gh extension remove repo-manager
```

## Browser controls

- `j` / `k` or arrow keys: move repository focus
- `PageUp` / `PageDown`: move by one visible page; `Home` / `End`: jump to the first / last repository
- `Space`: toggle the focused repository; `a`: select all visible repositories; `c`: clear all selections
- `s`: cycle sort field; `S`: reverse sort direction
- `v`: cycle visibility; `x`: cycle active/archived; `f`: cycle source/fork
- `/`: edit plain-text search; `r`: edit regex search
- `Tab` or `]`: switch to the next owner; `[`: switch to the previous owner
- `g`: open bulk actions for the current selection
- `?`: open the full keyboard-help view
- Mouse click on a visible repository row: focus and toggle it
- `Esc`: close / cancel an active dialog or action; from the browser, `Esc` or `q` quits

Repositories default to **name ascending**. Sorting is deterministic and can use name, update time, visibility, archived state, or fork/source state. Focus is preserved by `owner/name` across search, filter, sort, and resize operations whenever that repository remains visible. Selections are also keyed by `owner/name`, so filtering, sorting, or switching owners does not discard prior selections.

The TUI responds to live terminal resizing. Normal layouts support `120x40`, `80x24`, and `50x16`; below `40x12` the app shows a concise resize instruction instead of overflowing. Bulk-action palettes and result lists stay inside the terminal and scroll when necessary. Built-in bulk actions are previewed before execution; delete and custom operations require an additional confirmation. Custom operations accept a JSON array of `gh` arguments containing exactly one `{repo}` item, for example `["repo","view","{repo}","--json","name"]`.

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
