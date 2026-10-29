---
version: alpha
name: "gh-repo-manager"
description: "Existing Bubble Tea terminal interface; source-backed reference, pending human design approval."
colors:
  primary: "#5B3FD6"
  accent-light: "#5B3FD6"
  accent-dark: "#8B7CFF"
omitted:
  - section: typography
    reason: "The terminal controls font family, font size, and line height; Go only sets bold or faint emphasis."
  - section: spacing
    reason: "Terminal row and column sizing is computed by Go layout code, not CSS spacing tokens."
  - section: rounded
    reason: "Terminal border glyphs are used instead of CSS border-radius values."
  - section: components
    reason: "Component styling uses Lip Gloss Go values, not declarative CSS component tokens."
---

## Overview

GitHub repository browser and action manager built with Bubble Tea v2 and Lip Gloss v2.
The active repository stays visible beside metadata in wide terminals. Action review,
confirmation, results, and help share the current terminal rather than opening a browser.
Sources: `internal/app/browser.go`, `internal/app/action_view.go`, `internal/app/theme.go`.

## Colors

`internal/app/theme.go:newTheme` selects light/dark colors after terminal background detection.
Light/dark pairs: accent `#5B3FD6` / `#8B7CFF`, foreground `#20242C` /
`#E8ECF4`, muted `#667085` / `#8F9BAD`, border `#C9D1DD` /
`#3D4656`, success `#167A55` / `#45D19A`, warning `#9A5B00` /
`#F2C14E`, danger `#B4233D` / `#FF7185`, focused-row background
`#E8E3FF` / `#2B2548`, focused-row foreground `#241B55` /
`#F7F5FF`. `NO_COLOR` or `TERM=dumb` removes color. The terminal handles
ANSI downsampling. Source role values: accent-light #5B3FD6; accent-dark #8B7CFF.
These are Go palette values, not reusable CSS tokens.

## Typography

Use the user's terminal font, cell size, and font scaling. No app-specific font
family, size, or line-height exists. Lip Gloss bold marks headers, keyboard
shortcuts, action focus, success, warning, and danger. Faint or muted foreground
marks secondary metadata. Never rely on color or bold alone for status.

## Layout

`internal/app/layout.go`: minimum usable screen `40x12`; below it show a resize
instruction. At widths of at least 72 cells, use two panes, with the left pane
52% of terminal width and a three-cell separation. Narrow layouts use a single
repository pane. Repository rows begin on the third terminal row. Footer and
modal rows consume space before list capacity is calculated. Modal heights
stay between 8 and 14 rows where the terminal permits. Wide action palettes
use two columns; below 80 cells, scroll the action list. All clipping and wrapping
measure ANSI-aware display columns, not UTF-8 byte length.

## Elevation & Depth

No drop shadows, floating layers, or CSS elevation. Modal titles and border
treatments distinguish action context from the persistent list. Selected-row
background distinguishes focus without changing repository ordering.

## Shapes

Existing line borders and framing come from `internal/app/action_view.go` and
semantic `modalBorder` / `dangerBorder` in `theme.go`. Retain the existing
terminal glyphs and fallback handling; do not introduce unsupported box glyphs
or new border-radius conventions. CSS rounding tokens do not apply to TUI cells.

## Components

Repository list: focused row, selected marker, filtering and stable selection.
Detail pane: selected repository metadata in available width.
Action palette: action name, description, selection count, and parameter choice.
Review: show requested value and selected repositories before execution.
Destructive confirmation: separate explicit `y` approval with danger treatment.
GitHub Actions: status reads directly after review, while enable/disable always
require a separate confirmation using the same modal and action runner.
Batch results: queued, running, success, failure, and scrollable per-repository rows.
Help: built-in keyboard reference. Component behavior is implemented in
`internal/app/model.go`, `action_view.go`, and `help_view.go`.

## Do's and Don'ts

Keep existing keyboard shortcuts, terminal minimums, ANSI-aware width handling,
explicit status words, and non-color destructive markers. Do not add promotional
text, global CSS, browser UI, changed palette tokens, or a second action workflow.

## Terminal interactions

`j/k` or arrows move focus; Space toggles; `a` selects visible; `c` clears.
Enter manages focus; `g` opens actions; `b` backs up; `d` safely deletes.
Tab or brackets switch owner. `/` searches, `r` uses regex, `s/S` sort,
`v/x/f` filter, `?` opens help. Esc cancels, and `q` quits from the browser.
Any mutation must show target review. Destructive operations get extra confirmation.

## Borders and box drawing

Render modal frames using the existing Lip Gloss border styles. Danger outlines
use the danger semantic color; ordinary modal framing uses the border color.
Keep separators, list indentation, and clipping within terminal cell bounds.
Do not assume a TrueColor terminal.

## Icons and indicators

Selections use visible checkbox markers such as `[x]`; destructive actions
include `[!]`; current focus and batch states have textual indicators. These
remain present when `NO_COLOR=1`. Preserve ASCII fallback behavior.

## Animation and motion

No UI animation contract is defined. Batch operations update textual progress
and running/success/failure states when asynchronous results arrive. Keep every
transition understandable without motion.

## Agent prompt guide

Reuse `internal/app/theme.go` and existing display-width helpers when adding
terminal UI. Verify at 120x40, 80x24, and 50x16, including monochrome. Preserve
the actual action review/confirmation flow. This source-backed document is
pending explicit human approval; it is not evidence of rendered design acceptance.
