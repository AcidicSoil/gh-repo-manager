package app

import "fmt"

func (m Model) sortFieldLabel() string {
	switch m.sortField {
	case sortUpdated:
		return "updated"
	case sortVisibility:
		return "visibility"
	case sortArchived:
		return "archived"
	case sortFork:
		return "fork"
	default:
		return "name"
	}
}

func (m Model) sortDirectionLabel() string {
	if m.sortDirection == sortDescending {
		return "desc"
	}
	return "asc"
}

func (m Model) sortLabel() string {
	return m.sortFieldLabel() + " " + m.sortDirectionLabel()
}

func (m Model) statusLines() []string {
	metrics := m.layout()
	visible := len(m.transformedRepositories())
	total := len(m.data.Repositories)
	owner := safeText(m.data.ActiveOwner)
	search := m.searchLabel()
	pair := func(label, value string) string { return m.theme.muted.Render(label + ": " + value) }
	sep := m.theme.subtle.Render("  •  ")

	var first, second string
	switch {
	case metrics.Width >= 100:
		first = pair("Owner", owner) + sep + pair("Visible", fmt.Sprintf("%d/%d", visible, total)) + sep +
			pair("Selected", fmt.Sprintf("%d", len(m.selected))) + sep + pair("Search", search) + sep + pair("Sort", m.sortLabel())
		second = pair("Visibility", m.visibilityLabel()) + sep + pair("Archived", m.archivedLabel()) + sep + pair("Fork", m.forkLabel()) +
			m.theme.subtle.Render("  │  ") + m.theme.compactShortcut("Enter", "manage") + "  " + m.theme.compactShortcut("g", "actions") +
			"  " + m.theme.compactShortcut("b", "backup") + "  " + m.theme.danger.Render("d") + m.theme.muted.Render(" safe-delete") +
			"  " + m.theme.compactShortcut("?", "help") + "  " + m.theme.compactShortcut("q", "quit")
	case metrics.Width >= wideLayoutMinWidth:
		first = pair("Visible", fmt.Sprintf("%d/%d", visible, total)) + sep + pair("Selected", fmt.Sprintf("%d", len(m.selected))) + sep + pair("Search", search)
		second = pair("Sort", m.sortLabel()) + m.theme.subtle.Render("  │  ") + m.theme.compactShortcut("Enter", "manage") + "  " +
			m.theme.compactShortcut("g", "actions") + "  " + m.theme.compactShortcut("b", "backup") + "  " + m.theme.danger.Render("d") +
			m.theme.muted.Render(" safe-delete") + "  " + m.theme.compactShortcut("?", "help")
	default:
		first = pair("Visible", fmt.Sprintf("%d/%d", visible, total)) + " " + pair("Selected", fmt.Sprintf("%d", len(m.selected))) + " " + pair("Search", search)
		second = m.theme.key.Render("Ent") + m.theme.muted.Render(" manage ") + m.theme.key.Render("g") + m.theme.muted.Render(" actions ") +
			m.theme.key.Render("b") + m.theme.muted.Render(" back ") + m.theme.danger.Render("d") + m.theme.muted.Render(" safe ") +
			m.theme.key.Render("?") + m.theme.muted.Render(" help")
	}
	return []string{clipDisplay(first, metrics.Width), clipDisplay(second, metrics.Width)}
}

func (m Model) statusRowCount() int {
	if m.actionStage != actionNone {
		return 1
	}
	return 2
}

func (m Model) helpLines() []string {
	return []string{
		"Getting started",
		"j/k arrows move  Enter manage",
		"Space select  g actions  b backup",
		"d backup+delete  / search  ? close",
		"PgUp/PgDn page  Home/End first/last",
		"Tab/]/[ owner  a select all  c clear",
		"s/S sort  v/x/f filters  r regex",
		"Safety: destructive actions confirm.",
		"Esc back/cancel  q quit",
	}
}
func (m Model) undersizedView() string {
	metrics := m.layout()
	return clipDisplay(fmt.Sprintf("Resize terminal to %dx%d", minTerminalWidth, minTerminalHeight), metrics.Width) + "\n"
}

func (m Model) repositoryRowAtMouseY(y int) (int, bool) {
	metrics := m.layout()
	if metrics.TooSmall {
		return 0, false
	}
	visible := m.transformedRepositories()
	start, displayed := m.viewport(visible)
	row := y - metrics.ListStartY
	if row < 0 || row >= len(displayed) {
		return 0, false
	}
	return start + row, true
}
