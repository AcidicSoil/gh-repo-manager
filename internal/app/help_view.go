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

	var first, second string
	switch {
	case metrics.Width >= 100:
		first = fmt.Sprintf("Owner: %s  Visible: %d/%d  Selected: %d  Search: %s  Sort: %s", owner, visible, total, len(m.selected), search, m.sortLabel())
		second = fmt.Sprintf("Visibility: %s  Archived: %s  Fork: %s  | Enter manage  Space select  g actions  b backup  d safe-delete  ? help  q quit", m.visibilityLabel(), m.archivedLabel(), m.forkLabel())
	case metrics.Width >= wideLayoutMinWidth:
		first = fmt.Sprintf("Visible: %d/%d  Selected: %d  Search: %s", visible, total, len(m.selected), search)
		second = fmt.Sprintf("Sort: %s | Enter manage | g actions | b backup | d safe-delete | ? help | q quit", m.sortLabel())
	default:
		first = fmt.Sprintf("Visible: %d/%d Selected: %d Search: %s", visible, total, len(m.selected), search)
		second = "Ent manage  g actions  b back  d safe  ? help  q quit"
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
