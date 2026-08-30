# TUI Fundamentals Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make `gh-repo-manager` responsive, sortable, fully keyboard navigable, and safe to use with large lists without changing repository-management semantics.

**Architecture:** Keep the current Bubble Tea v2 model/update/view loop. Extract only the layout/render and repository-ordering helpers needed to stop `model.go` from accumulating more responsibilities; model state remains the source of truth. Browser transforms are search/filter -> deterministic sort -> viewport, with selection independent and focus preserved by stable `owner/name` identity.

**Tech Stack:** Go 1.25, Bubble Tea v2.0.9, existing Go module dependencies; `github.com/mattn/go-runewidth` may be promoted from indirect to direct because display-width correctness is functional, not styling.

**Spec:** `docs/superpowers/specs/2026-08-29-tui-fundamentals-design.md` (canonical request: GitHub issue #7)

## Global Constraints

- Preserve existing built-in GitHub action behavior and destructive confirmation semantics.
- Preserve `g` for Bulk Actions.
- Do not add GitHub API fields solely for sorting.
- Do not replace Bubble Tea or add another UI architecture.
- Normal layouts must work at `120x40`, `80x24`, and `50x16`.
- Use an explicit undersized fallback below `40x12`.
- Selection remains keyed by `owner/name` and independent of search/filter/sort.
- Default sort is name ascending; ties use full `owner/name`.
- Final verification is local only; do not use GitHub Actions.

---

### Task 1: Display-width-safe responsive layout primitives

**Files:**
- Create: `internal/app/layout.go`
- Create: `internal/app/layout_test.go`
- Modify: `internal/app/model.go`
- Modify: `go.mod` only if `go mod tidy` promotes the already-present `go-runewidth` module to direct

**Interfaces:**
- Produces: `const minTerminalWidth = 40`, `const minTerminalHeight = 12`, `const wideLayoutMinWidth = 72`
- Produces: `type layoutMetrics struct { Width, Height, ListStartY, ListCapacity, LeftWidth, RightWidth, FooterRows int; Wide bool; TooSmall bool }`
- Produces: `func (m Model) layout() layoutMetrics`
- Produces: `func displayWidth(string) int`, `func clipDisplay(string, int) string`, `func padDisplay(string, int) string`, `func wrapDisplay(string, int) []string`
- Produces: `func viewportBounds(total, focus, capacity int) (start, end int)`

- [ ] **Step 1: Write failing display-width and layout tests**

Add table tests proving ASCII and wide Unicode never exceed the requested display width and proving `layout()` returns bounded metrics for `120x40`, `80x24`, `50x16`, and an undersized terminal.

```go
func TestClipDisplayHonorsTerminalCellWidth(t *testing.T) {
    for _, tc := range []struct {
        value string
        width int
    }{
        {"abcdef", 4},
        {"界界界", 4},
        {"repo-界-name", 8},
    } {
        got := clipDisplay(tc.value, tc.width)
        if displayWidth(got) > tc.width {
            t.Fatalf("clipDisplay(%q, %d) width = %d, value %q", tc.value, tc.width, displayWidth(got), got)
        }
    }
}

func TestLayoutUsesActualWindowBounds(t *testing.T) {
    for _, size := range []tea.WindowSizeMsg{
        {Width: 120, Height: 40},
        {Width: 80, Height: 24},
        {Width: 50, Height: 16},
    } {
        model := NewModel(browserFixture())
        updated, _ := model.Update(size)
        metrics := updated.(Model).layout()
        if metrics.Width != size.Width || metrics.Height != size.Height || metrics.TooSmall {
            t.Fatalf("layout(%dx%d) = %#v", size.Width, size.Height, metrics)
        }
    }
}
```

- [ ] **Step 2: Run the focused tests and confirm RED**

```sh
go test ./internal/app -run 'Test(ClipDisplay|LayoutUsesActualWindowBounds)' -count=1
```

Expected: FAIL because the new layout/display helpers do not exist and current `effectiveWidth()` deliberately expands narrow terminals.

- [ ] **Step 3: Implement the layout helpers minimally**

Use `runewidth.StringWidth` for cell width. `clipDisplay` must reserve one cell for `…` when truncation is required. `layout()` must honor `m.width`/`m.height` exactly once received; only a zero/uninitialized window may use a conservative default for unit tests that do not send `WindowSizeMsg`.

```go
func (m Model) layout() layoutMetrics {
    width, height := m.width, m.height
    if width <= 0 { width = 100 }
    if height <= 0 { height = 24 }
    if width < minTerminalWidth || height < minTerminalHeight {
        return layoutMetrics{Width: width, Height: height, TooSmall: true}
    }
    wide := width >= wideLayoutMinWidth
    // Reserve top/header and footer/status rows first; the list owns only the remainder.
    // Wide mode uses a two-pane split; narrow mode gives the repository list the full width.
    // ListCapacity must never be negative.
    ...
}
```

Replace `pad`, `clip`, and `wrapWords` call sites with display-width-aware equivalents as each touched view is migrated; do not keep two competing width systems.

- [ ] **Step 4: Add rendered-bound regression tests**

Add a helper that checks every rendered line's display width and total rendered row count.

```go
func assertViewFits(t *testing.T, model Model, width, height int) {
    t.Helper()
    updated, _ := model.Update(tea.WindowSizeMsg{Width: width, Height: height})
    view := updated.(Model).View().Content
    lines := strings.Split(strings.TrimSuffix(view, "\n"), "\n")
    if len(lines) > height { t.Fatalf("rendered %d rows into height %d\n%s", len(lines), height, view) }
    for i, line := range lines {
        if got := displayWidth(line); got > width {
            t.Fatalf("line %d width = %d > %d: %q", i, got, width, line)
        }
    }
}
```

Exercise `120x40`, `80x24`, and `50x16` browser views plus a `39x11` undersized fallback.

- [ ] **Step 5: Run focused tests and commit**

```sh
gofmt -w ./internal/app
go test ./internal/app -run 'Test(ClipDisplay|Layout|ViewFits)' -count=1
git add internal/app/layout.go internal/app/layout_test.go internal/app/model.go go.mod go.sum
git commit -m "refactor(tui): establish responsive layout bounds"
```

---

### Task 2: Deterministic sorting, identity-preserving focus, and page navigation

**Files:**
- Create: `internal/app/browser.go`
- Create: `internal/app/sort_test.go`
- Modify: `internal/app/model.go`
- Modify: `internal/app/browser_test.go`
- Modify: `internal/app/filter_test.go`

**Interfaces:**
- Produces: `type sortField uint8` with `sortName`, `sortUpdated`, `sortVisibility`, `sortArchived`, `sortFork`
- Produces: `type sortDirection uint8` with `sortAscending`, `sortDescending`
- Adds to `Model`: `sortField sortField`, `sortDirection sortDirection`
- Produces: `func (m Model) transformedRepositories() []github.Repository`
- Produces: `func compareRepository(left, right github.Repository, field sortField) int`
- Produces: `func (m *Model) mutateBrowserView(change func())` to preserve focused `owner/name` across transformations
- Produces: `func (m *Model) moveTo(index int)` and `func (m *Model) movePage(delta int)`

- [ ] **Step 1: Write sorting tests first**

Use fixtures where primary sort keys tie so `owner/name` tie-breaking is observable. Test all five fields in both directions, default name ascending, and selection/focus preservation.

```go
func TestRepositorySortDefaultsToNameAscending(t *testing.T) {
    data := browserFixture()
    data.Repositories = []github.Repository{
        {Owner: "alice", Name: "zeta"},
        {Owner: "alice", Name: "alpha"},
    }
    model := NewModel(data)
    got := model.transformedRepositories()
    if got[0].Name != "alpha" || got[1].Name != "zeta" {
        t.Fatalf("default order = %#v", got)
    }
}
```

- [ ] **Step 2: Run sorting tests and confirm RED**

```sh
go test ./internal/app -run 'TestRepositorySort' -count=1
```

- [ ] **Step 3: Implement the transformation pipeline**

Move the existing search/filter logic out of `visibleRepositories()` into `transformedRepositories()`, then sort the filtered copy. Never mutate `m.data.Repositories` in place.

Comparison rules:

```text
name: case-insensitive name, then owner/name
updated: ISO-8601 string comparison; empty sorts before non-empty ascending
visibility: public before private ascending
archived: active before archived ascending
fork: source before fork ascending
tie: full owner/name, case-insensitive then exact string
```

Descending reverses the primary comparison while retaining deterministic full-key ordering for exact primary ties.

- [ ] **Step 4: Write focus-preservation and navigation tests**

Add tests proving:

```go
// Focus beta, reverse sort, beta remains focused by identity.
// Filter beta out, focus normalizes to the nearest surviving index.
// PageDown advances by current layout().ListCapacity without wrapping.
// PageUp, Home, End clamp at boundaries.
```

- [ ] **Step 5: Implement key handling**

In normal browser mode:

```text
j/down        next row (existing wrap behavior may remain for single-step movement)
k/up          previous row
pgdown        +ListCapacity, clamped
pgup          -ListCapacity, clamped
home          first
end           last
s             next sort field
S             reverse sort direction
```

Wrap filter/search/sort mutations in the identity-preserving helper. Owner changes may preserve selection globally but reset focus against the newly loaded owner data.

- [ ] **Step 6: Run focused tests and commit**

```sh
gofmt -w ./internal/app
go test ./internal/app -run 'Test(RepositorySort|Browser.*Focus|Browser.*Page|BrowserMetadataFilters)' -count=1
git add internal/app/browser.go internal/app/sort_test.go internal/app/model.go internal/app/browser_test.go internal/app/filter_test.go
git commit -m "feat(tui): add deterministic sorting and page navigation"
```

---

### Task 3: Bounded action palettes and batch-result scrolling

**Files:**
- Create: `internal/app/action_view.go`
- Modify: `internal/app/model.go`
- Modify: `internal/app/action_palette_test.go`
- Modify: `internal/app/batch_results_test.go`
- Modify: `internal/app/custom_action_test.go`

**Interfaces:**
- Adds to `Model`: `actionResultOffset int`
- Produces: `func (m Model) modalCapacity() int`
- Produces: `func modalSlice(lines []string, focus, capacity int) (start int, visible []string)`
- Produces: `func (m *Model) moveResultOffset(delta int)`
- `actionPalette` rendering derives its visible slice from `actionIndex`; it does not need a second cursor.

- [ ] **Step 1: Write failing short-terminal palette test**

Create enough synthetic action lines through the existing definitions count to prove the palette at `50x16` fits the terminal and the focused action remains visible after repeated Down presses.

```go
func TestActionPaletteScrollsInsideShortTerminal(t *testing.T) {
    model := actionModel(nil)
    model = keyUpdate(t, model, tea.Key{Code: tea.KeySpace})
    updated, _ := model.Update(tea.WindowSizeMsg{Width: 50, Height: 16})
    model = updated.(Model)
    model = keyUpdate(t, model, tea.Key{Text: "g", Code: 'g'})
    for i := 0; i < len(actions.Definitions())-1; i++ {
        model = keyUpdate(t, model, tea.Key{Code: tea.KeyDown})
    }
    assertViewFits(t, model, 50, 16)
    if !strings.Contains(model.View().Content, "Custom gh argv") {
        t.Fatalf("focused final action is off-screen: %q", model.View().Content)
    }
}
```

- [ ] **Step 2: Write failing batch-results scrolling/progress test**

Construct 20 selected repositories, start a batch, render at `50x16`, and prove the running/current row remains reachable while execution advances. After completion, `j/k`, Page Up/Page Down, Home/End scroll results without changing batch data. The fixed summary must include `Progress: current/total`, `Success`, and `Failed`.

- [ ] **Step 3: Run focused tests and confirm RED**

```sh
go test ./internal/app -run 'Test(ActionPaletteScrolls|BatchResults.*Scroll|BatchResults.*Progress)' -count=1
```

- [ ] **Step 4: Implement bounded modal rendering**

Move `actionView`/`modalView` responsibilities into `action_view.go`. Modal width is `min(96, terminalWidth-4)` but never exceeds terminal width; modal height is bounded by available rows. Wrapped lines are sliced to fit rather than appended below the terminal.

For `actionResults`, add key handling:

```text
j/down        scroll +1
k/up          scroll -1
pgdown        scroll +modalCapacity
pgup          scroll -modalCapacity
home          first result
end           last result
enter/esc     return to browser (existing behavior)
```

During execution, automatically move the results window so the currently running item is visible unless the user has explicitly scrolled; keep implementation minimal—one offset plus a boolean only if tests prove it is necessary.

- [ ] **Step 5: Preserve destructive/custom semantics**

Re-run existing action tests unchanged first. Review and confirm screens may wrap, but the command preview and destructive second confirmation must remain semantically identical.

- [ ] **Step 6: Run focused action tests and commit**

```sh
gofmt -w ./internal/app
go test ./internal/app -run 'Test(Action|Bulk|Batch|Custom)' -count=1
git add internal/app/action_view.go internal/app/model.go internal/app/action_palette_test.go internal/app/batch_results_test.go internal/app/custom_action_test.go
git commit -m "fix(tui): keep action flows within terminal bounds"
```

---

### Task 4: Responsive status/help, minimum-size fallback, and mouse correctness

**Files:**
- Create: `internal/app/help_view.go`
- Modify: `internal/app/model.go`
- Modify: `internal/app/browser_test.go`
- Modify: `internal/app/model_security_test.go`
- Create: `internal/app/help_view_test.go`

**Interfaces:**
- Add `dialogHelp` to `dialogMode`
- Produces: `func (m Model) statusLines() []string`
- Produces: `func (m Model) helpLines() []string`
- Produces: `func (m Model) undersizedView() string`
- Produces: `func (m Model) repositoryRowAtMouseY(y int) (index int, ok bool)` based on `layout().ListStartY` and the current viewport start

- [ ] **Step 1: Write failing help/status/undersized tests**

Prove `?` opens help, `Esc` closes it, help fits `50x16`, and `39x11` renders only a short resize instruction within bounds.

```go
func TestHelpFitsConstrainedTerminal(t *testing.T) {
    model := NewModel(browserFixture())
    updated, _ := model.Update(tea.WindowSizeMsg{Width: 50, Height: 16})
    model = updated.(Model)
    model = keyUpdate(t, model, tea.Key{Text: "?", Code: '?'})
    assertViewFits(t, model, 50, 16)
    if !strings.Contains(model.View().Content, "Help") { t.Fatal("help not shown") }
}
```

- [ ] **Step 2: Implement responsive information hierarchy**

Wide status (`>=100`) shows owner, visible/total, selected, search, all filters, sort field/direction, and primary keys. Medium status (`72..99`) keeps counts/filter/sort and short key hints. Narrow status (`40..71`) may use two short lines but must keep visible/total, selected, active search/filter indicator, and sort indicator.

`?` help lists all current bindings, including Page Up/Down, Home/End, sort, filters, owner switch, search/regex, selection, actions, and quit.

- [ ] **Step 3: Write and fix mouse-after-scroll/resize tests**

Use 20 repositories. Scroll the keyboard viewport, click the first visibly rendered repository row, and assert that exact repository toggles. Resize from `120x40 -> 50x16 -> 120x40`, then repeat the click. Mouse Y mapping must use layout/viewport state, never the old hard-coded `repoListStartY` assumption.

- [ ] **Step 4: Preserve terminal sanitization and add wide-text regression**

Keep `safeText` control/format-character stripping. Add repository names/descriptions with ANSI escape/control text and CJK characters; assert no escape sequence survives and every rendered line remains within terminal display width.

- [ ] **Step 5: Run focused tests and commit**

```sh
gofmt -w ./internal/app
go test ./internal/app -run 'Test(Help|Status|Undersized|BrowserMouse|.*Security|.*Unicode)' -count=1
git add internal/app/help_view.go internal/app/help_view_test.go internal/app/model.go internal/app/browser_test.go internal/app/model_security_test.go
git commit -m "feat(tui): add responsive help and resilient mouse mapping"
```

---

### Task 5: Documentation, integration verification, and manual smoke pass

**Files:**
- Modify: `README.md`
- Modify: `docs/bulk-actions.md`
- Modify: `docs/superpowers/plans/2026-08-29-tui-fundamentals.md` only to check completed boxes if the execution workflow tracks them in-file; otherwise leave the plan immutable and use the SDD ledger

- [ ] **Step 1: Update user-facing controls**

Document:

```text
j/k, arrows      move
PageUp/PageDown  page
Home/End         first/last
Space            toggle selection
a / c            select visible / clear
s / S            sort field / reverse direction
v / x / f        visibility / archived / fork filters
/ / r            search / regex
Tab, ], [         owner navigation
g                 bulk actions
?                 help
Esc               back/cancel
q                 quit from browser
```

State the default `name ascending` sort and explain that selection persists independently of filters/sort.

- [ ] **Step 2: Update bulk-action docs**

Document that palettes/results scroll inside the terminal, result navigation bindings, progress counts, and unchanged destructive confirmation behavior.

- [ ] **Step 3: Run the full local verification gate**

```sh
gofmt -w ./cmd ./internal
git diff --check
go test ./...
go vet ./...
go build ./...
```

Expected: all commands exit `0`.

- [ ] **Step 4: Run the live-resize regression test set**

Ensure automated tests explicitly exercise:

```text
120x40
80x24
50x16
39x11 minimum-size fallback
120x40 -> 50x16 -> 120x40
```

No rendered line may exceed supplied display width and no rendered view may exceed supplied height.

- [ ] **Step 5: Manual TUI smoke pass**

With an authenticated `gh` session and a large repository list:

```text
1. Launch gh repo-manager.
2. Browse at a normal terminal size.
3. Resize to ~50x16 and back while keeping the focused repository visible.
4. Search + apply metadata filters + cycle/reverse sorting.
5. Confirm selections survive those transforms.
6. Open Bulk Actions in the short terminal and reach every action.
7. Exercise a non-destructive review/action path.
8. Exercise destructive review -> confirmation but cancel before mutation.
9. Inspect/scroll a multi-row Batch Results screen.
10. Verify keyboard-only navigation and mouse targeting after scroll and resize.
```

Record actual terminal sizes and observations in the PR body.

- [ ] **Step 6: Final commit**

```sh
git add README.md docs/bulk-actions.md
git commit -m "docs: document responsive TUI controls"
```

## Plan self-review

- **Spec coverage:** Tasks 1-4 cover resize/bounds, viewport/navigation, sorting/focus, action/result scrolling, status/help, keyboard/mouse behavior, Unicode width, sanitization, and minimum-size behavior. Task 5 covers docs and both automated/manual verification.
- **Scope:** No new GitHub action/API features, no theme redesign, no preference persistence, and no Bubble Tea replacement.
- **Type/interface consistency:** Sorting state is owned by `Model`; display/layout helpers are package-local; action result scrolling is isolated from repository cursor state; mouse mapping consumes the same layout/viewport calculations as rendering.
- **Known ruling:** `40x12` is the explicit minimum terminal threshold. This is below the required supported `50x16` size while leaving enough cells for a concise resize message and avoids inventing a complex ultra-small layout.