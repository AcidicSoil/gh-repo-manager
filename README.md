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

## Test and verify

```sh
gofmt -w ./cmd ./internal
go test ./...
go vet ./...
go build ./...
```

Tests inject the `gh` command boundary, so they do not require live GitHub authentication or network access.
