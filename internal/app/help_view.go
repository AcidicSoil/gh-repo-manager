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
		first = fmt.Sprintf("Owner: %s  Visible: %d/%d  Selected: %d  Search: %s", owner, visible, total, len(m.selected), search)
		second = fmt.Sprintf("Sort: %s  Visibility: %s  Archived: %s  Fork: %s  [?] help [j/k] move [space] select [g] actions [q] quit", m.sortLabel(), m.visibilityLabel(), m.archivedLabel(), m.forkLabel())
	case metrics.Width >= wideLayoutMinWidth:
		first = fmt.Sprintf("Visible: %d/%d  Selected: %d  Search: %s", visible, total, len(m.selected), search)
		second = fmt.Sprintf("Sort: %s  Visibility: %s  Archived: %s  Fork: %s  [?] help", m.sortLabel(), m.visibilityLabel(), m.archivedLabel(), m.forkLabel())
	default:
		first = fmt.Sprintf("Visible: %d/%d Selected: %d Search: %s", visible, total, len(m.selected), search)
		second = fmt.Sprintf("Sort: %s V:%s A:%s F:%s", m.sortLabel(), m.visibilityLabel(), m.archivedLabel(), m.forkLabel())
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
		"j/k arrows  move   PgUp/PgDn  page",
		"Home/End  first/last",
		"Space select   a/c select all/clear",
		"s/S sort field/reverse sort",
		"v/x/f visibility/archived/fork",
		"/ search   r regex   Tab ] [ owner",
		"g bulk actions   ? help",
		"Esc back/cancel   q quit",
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
