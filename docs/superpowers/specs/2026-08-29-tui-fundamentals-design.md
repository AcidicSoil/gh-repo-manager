# TUI Fundamentals Design

**Canonical request:** GitHub issue #7 — `chore(tui): harden responsive layout, navigation, sorting, and UX fundamentals`.

## Goal

Make `gh-repo-manager` predictable and fully usable across terminal sizes and large repository/action/result sets without redesigning the product or changing repository-management semantics.

## Architecture

Keep the existing Bubble Tea v2 Model/Update/View architecture. Introduce small internal helpers for layout bounds, display-width-safe rendering, repository ordering/focus preservation, and scroll windows. Do not replace Bubble Tea or require a second UI framework.

The browser transformation order is fixed:

1. active owner's repositories
2. search / regex
3. visibility / archived / fork filters
4. deterministic sort
5. viewport projection

Selection remains independent and keyed by `owner/name`.

## Responsive layout contract

Every rendered loaded-state view uses the latest `tea.WindowSizeMsg` as a hard width/height bound. Normal rendering supports `120x40`, `80x24`, and `50x16`; smaller terminals use an explicit minimum-size fallback rather than overflow or corrupted borders.

Browser rows, details, validation text, search/custom input, action palettes, review/confirmation content, and batch results must remain reachable. Long content is clipped or wrapped using terminal display width rather than byte/rune count.

## Browser navigation and sorting

Preserve existing `j/k`, arrows, selection, filters, owner switching, and `g` for Bulk Actions. Add Page Up/Page Down and Home/End. Add sorting over fields already loaded by the repository model: name, `updatedAt`, visibility, archived state, and fork/source state. Default sort is name ascending; ties use full `owner/name`. `s` cycles sort field and `S` reverses direction.

Focus is preserved by repository identity across sort, resize, and transformations whenever the repository remains visible. If a transformation removes the focused repository, focus moves to the nearest valid row without clearing unrelated selections.

## Modal/action behavior

All list-like overlays use bounded scroll windows. Bulk Actions and Batch Results must never extend past the terminal. Action review and destructive confirmation keep the existing safety semantics. Batch Results report current/total progress plus success/failure counts.

`Esc` moves back/cancels where safe; `Enter` selects/continues/acknowledges. Text-entry modes consume printable input and cannot accidentally trigger browser commands.

## Information hierarchy and help

Keep visible/total count, selected count, active owner, search/filter state, and sort state accessible. Narrow terminals progressively abbreviate secondary status instead of overflowing. `?` opens an expanded help surface; a compact footer exposes the primary bindings when space permits.

## Terminal correctness

Keyboard-only operation is complete; mouse remains an optional equivalent input. Focus, selection, destructive state, success, and failure are not color-only. Repository/error text remains sanitized. Display-width-sensitive layout handles wide Unicode without breaking borders or row alignment. Mouse hit targets are derived from the actual visible row window after scrolling/resizing.

## Non-goals

- New repository-management actions
- New GitHub API fields solely for richer sorting
- Theme/visual redesign
- Replacing Bubble Tea
- Persisted preferences
- Fuzzy search or command-palette expansion

## Verification

Focused tests must cover normal, constrained, undersized, and live-resize transitions; sort/filter/focus composition; keyboard navigation; action/result scrolling; mouse targeting; and terminal-control sanitization. Final local gate:

```sh
gofmt -w ./cmd ./internal
go test ./...
go vet ./...
go build ./...
```

A manual TUI smoke pass records terminal sizes used and exercises browse, resize, search/filter/sort, selection retention, complete Bulk Actions navigation, safe action review/confirmation, batch results, keyboard-only navigation, and mouse targeting.