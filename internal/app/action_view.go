package app

import (
	"fmt"
	"strings"

	"github.com/AcidicSoil/gh-repo-manager/internal/actions"
)

const (
	minimumModalHeight = 8
	maximumModalHeight = 14
)

func (m Model) modalHeight() int {
	height := m.height
	if height <= 0 {
		height = 24
	}
	modalHeight := height - 4
	if modalHeight < minimumModalHeight {
		modalHeight = minimumModalHeight
	}
	if modalHeight > maximumModalHeight {
		modalHeight = maximumModalHeight
	}
	if modalHeight > height {
		modalHeight = height
	}
	return modalHeight
}

func (m Model) modalCapacity() int {
	capacity := m.modalHeight() - 3
	if capacity < 1 {
		return 1
	}
	return capacity
}

func (m Model) actionReservedRows() int {
	return m.modalHeight() + 1 // blank separator + modal
}

func modalSlice(lines []string, focus, capacity int) (int, []string) {
	if len(lines) == 0 || capacity <= 0 {
		return 0, nil
	}
	if capacity >= len(lines) {
		return 0, lines
	}
	if focus < 0 {
		focus = 0
	}
	if focus >= len(lines) {
		focus = len(lines) - 1
	}
	start := 0
	if focus >= capacity {
		start = focus - capacity + 1
	}
	if maxStart := len(lines) - capacity; start > maxStart {
		start = maxStart
	}
	return start, lines[start : start+capacity]
}

func (m Model) resultListCapacity(complete bool) int {
	fixed := 2 // action + progress summary
	if complete {
		fixed++
	}
	capacity := m.modalCapacity() - fixed
	if capacity < 1 {
		return 1
	}
	return capacity
}

func (m Model) batchComplete() bool {
	if len(m.batch) == 0 {
		return true
	}
	for _, item := range m.batch {
		if item.Status != batchSuccess && item.Status != batchFailure {
			return false
		}
	}
	return true
}

func (m *Model) clampResultOffset() {
	capacity := m.resultListCapacity(m.batchComplete())
	maxOffset := len(m.batch) - capacity
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.actionResultOffset < 0 {
		m.actionResultOffset = 0
	}
	if m.actionResultOffset > maxOffset {
		m.actionResultOffset = maxOffset
	}
}

func (m *Model) moveResultOffset(delta int) {
	m.actionResultOffset += delta
	m.clampResultOffset()
}

func (m *Model) ensureResultVisible(index int) {
	capacity := m.resultListCapacity(m.batchComplete())
	if index < m.actionResultOffset {
		m.actionResultOffset = index
	} else if index >= m.actionResultOffset+capacity {
		m.actionResultOffset = index - capacity + 1
	}
	m.clampResultOffset()
}

func actionNeedsConfirmation(definition actions.Definition, request actions.Request) bool {
	return definition.Destructive || (request.Kind == actions.ActionsPermissions && request.Value != "status")
}

func (m Model) actionView() string {
	definitions := actions.Definitions()
	if len(definitions) == 0 {
		return ""
	}
	index := m.actionIndex
	if index < 0 || index >= len(definitions) {
		index = 0
	}
	definition := definitions[index]
	request := m.currentActionRequest(definition)
	selected := m.selectedRepositoryKeys()

	switch m.actionStage {
	case actionPalette:
		labels := make([]string, len(definitions))
		for i, candidate := range definitions {
			label := candidate.Label
			if candidate.Destructive {
				label = m.theme.danger.Render("[!] " + label)
			}
			labels[i] = label
		}
		lines := make([]string, 0, m.modalCapacity())
		if m.effectiveWidth() >= 80 {
			rows := (len(labels) + 1) / 2
			contentWidth := minInt(88, m.effectiveWidth()-8)
			columnWidth := (contentWidth - 2) / 2
			for row := 0; row < rows; row++ {
				left := actionPaletteItem(labels, row, index)
				rightIndex := row + rows
				right := ""
				if rightIndex < len(labels) {
					right = actionPaletteItem(labels, rightIndex, index)
				}
				lines = append(lines, padDisplay(left, columnWidth)+"  "+right)
			}
		} else {
			listCapacity := m.modalCapacity() - 3
			if listCapacity < 1 {
				listCapacity = 1
			}
			start, visible := modalSlice(labels, index, listCapacity)
			for i, label := range visible {
				cursor := "  "
				if start+i == index {
					cursor = "> "
				}
				lines = append(lines, cursor+label)
			}
		}
		lines = append(lines,
			fmt.Sprintf("Selected: %d", len(selected)),
			"About: "+definition.Description,
		)
		if m.validation != "" {
			lines = append(lines, "Validation: "+m.validation)
		}
		lines = append(lines, "[j/k] choose  [enter] continue  [esc] cancel")
		return m.modalView("Bulk Actions", lines)
	case actionParameter:
		value := ""
		if len(definition.Values) > 0 {
			valueIndex := m.actionValueIndex
			if valueIndex < 0 || valueIndex >= len(definition.Values) {
				valueIndex = 0
			}
			value = definition.Values[valueIndex]
		}
		return m.modalView("Parameter", []string{
			"Action: " + definition.Label,
			"Value: " + value,
			"[←/→] change  [enter] review  [esc] back",
		})
	case actionCustomInput:
		lines := []string{
			"Enter a JSON array of gh arguments with exactly one {repo} item.",
			"> " + m.actionInput,
		}
		if m.validation != "" {
			lines = append(lines, "Validation: "+m.validation)
		}
		lines = append(lines, "[enter] review  [esc] back")
		return m.modalView("Custom gh argv", lines)
	case actionReview:
		lines := []string{
			"Action: " + definition.Label,
			fmt.Sprintf("Selected repositories: %d", len(selected)),
		}
		lines = append(lines, targetPreviewLines(selected, 2)...)
		if request.Value != "" {
			lines = append(lines, "Parameter: "+request.Value)
		}
		if actions.IsLifecycle(definition.Kind) {
			lines = append(lines, "Workflow: "+definition.Description)
		} else if len(selected) > 0 {
			if args, err := request.Args(selected[0]); err == nil {
				lines = append(lines, "Command: gh "+strings.Join(args, " "))
			}
		}
		if definition.Destructive {
			lines = append(lines, "[enter] continue to destructive confirmation  [esc] cancel")
		} else if actionNeedsConfirmation(definition, request) {
			lines = append(lines, "[enter] continue to confirmation  [esc] cancel")
		} else {
			lines = append(lines, "[enter] execute  [esc] cancel")
		}
		return m.modalView("Review Action", lines)
	case actionConfirm:
		lines := []string{
			"Action: " + definition.Label,
			fmt.Sprintf("Selected repositories: %d", len(selected)),
		}
		lines = append(lines, targetPreviewLines(selected, 2)...)
		switch definition.Kind {
		case actions.BackupDelete:
			lines = append(lines,
				"A verified recovery backup is created before deletion.",
				"If backup verification fails, deletion does not run.",
				"Press y to back up and delete. Press esc to cancel.",
			)
		case actions.RecreateEmpty:
			lines = append(lines,
				"A verified recovery backup is created first.",
				"GitHub history is then removed and the repository is recreated empty.",
				"Press y to recreate empty. Press esc to cancel.",
			)
		case actions.ActionsPermissions:
			lines = append(lines,
				"GitHub Actions will be "+request.Value+"d for selected repositories.",
				"Press y to confirm. Press esc to cancel.",
			)
		case actions.Delete:
			lines = append(lines,
				"This permanently deletes the selected repository from GitHub.",
				"No new backup is created by this action. This cannot be undone from the TUI.",
				"Press y to delete. Press esc to cancel.",
			)
		default:
			lines = append(lines,
				"This custom command may change or delete repository data.",
				"Press y to execute. Press esc to cancel.",
			)
		}
		if definition.Kind == actions.ActionsPermissions {
			return m.modalView("Confirm GitHub Actions Change", lines)
		}
		return m.modalView("Confirm Destructive Action", lines)
	case actionResults:
		return m.batchResultsView()
	default:
		return ""
	}
}

func actionPaletteItem(labels []string, itemIndex, focusedIndex int) string {
	if itemIndex < 0 || itemIndex >= len(labels) {
		return ""
	}
	cursor := "  "
	if itemIndex == focusedIndex {
		cursor = "> "
	}
	return cursor + labels[itemIndex]
}

func targetPreviewLines(selected []string, limit int) []string {
	if len(selected) == 0 || limit <= 0 {
		return nil
	}
	if len(selected) == 1 {
		return []string{"Target: " + selected[0]}
	}
	lines := []string{"Targets:"}
	shown := minInt(len(selected), limit)
	for _, repository := range selected[:shown] {
		lines = append(lines, "  "+repository)
	}
	if remaining := len(selected) - shown; remaining > 0 {
		lines = append(lines, fmt.Sprintf("  ... and %d more", remaining))
	}
	return lines
}

func (m Model) batchResultsView() string {
	successes := 0
	failures := 0
	for _, item := range m.batch {
		if item.Status == batchSuccess {
			successes++
		} else if item.Status == batchFailure {
			failures++
		}
	}
	complete := successes+failures == len(m.batch)
	progress := successes + failures
	if !complete && len(m.batch) > 0 {
		progress++
	}
	if progress > len(m.batch) {
		progress = len(m.batch)
	}
	lines := []string{
		"Action: " + m.batchLabel,
		fmt.Sprintf("Progress: %d/%d  Success: %d  Failed: %d", progress, len(m.batch), successes, failures),
	}

	capacity := m.resultListCapacity(complete)
	offset := m.actionResultOffset
	maxOffset := len(m.batch) - capacity
	if maxOffset < 0 {
		maxOffset = 0
	}
	if offset < 0 {
		offset = 0
	}
	if offset > maxOffset {
		offset = maxOffset
	}
	end := offset + capacity
	if end > len(m.batch) {
		end = len(m.batch)
	}
	for _, item := range m.batch[offset:end] {
		line := item.Repository + "  " + string(item.Status)
		if item.Error != "" {
			line += "  " + item.Error
		} else if item.Detail != "" {
			line += "  " + item.Detail
		}
		lines = append(lines, line)
	}
	if complete {
		lines = append(lines, "[enter/esc] return  [j/k pgup/pgdown home/end] scroll")
	}
	return m.modalView("Batch Results", lines)
}

func (m Model) modalView(title string, lines []string) string {
	width := 96
	if effective := m.effectiveWidth(); width > effective-4 {
		width = effective - 4
	}
	if width < 30 {
		width = 30
	}
	inner := width - 2
	wrapped := make([]string, 0, len(lines))
	for _, line := range lines {
		if displayWidth(line) <= inner-2 {
			wrapped = append(wrapped, line)
			continue
		}
		wrapped = append(wrapped, wrapDisplay(line, inner-2)...)
	}
	if capacity := m.modalCapacity(); len(wrapped) > capacity {
		wrapped = wrapped[:capacity]
	}

	dangerModal := strings.Contains(strings.ToLower(title), "destructive")
	borderStyle := m.theme.modalBorder
	titleStyle := m.theme.modalTitle
	if dangerModal {
		borderStyle = m.theme.dangerBorder
		titleStyle = m.theme.danger
	}
	border := strings.Repeat("─", width-2)
	result := []string{
		borderStyle.Render("┌" + border + "┐"),
		borderStyle.Render("│") + padDisplay(" "+titleStyle.Render(title), inner) + borderStyle.Render("│"),
	}
	for _, line := range wrapped {
		var content string
		if strings.HasPrefix(line, "> ") {
			content = m.theme.focusedRow.Render(padDisplay(" "+line, inner))
		} else {
			content = padDisplay(" "+m.styleModalLine(title, line), inner)
		}
		result = append(result, borderStyle.Render("│")+content+borderStyle.Render("│"))
	}
	result = append(result, borderStyle.Render("└"+border+"┘"))
	prefix := strings.Repeat(" ", maxInt(0, (m.effectiveWidth()-width)/2))
	for i := range result {
		result[i] = prefix + result[i]
	}
	return strings.Join(result, "\n")
}

func (m Model) styleModalLine(title, line string) string {
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(line, "\x1b["):
		return line
	case title == "Help" && line == "Getting started":
		return m.theme.accent.Render(line)
	case strings.HasPrefix(line, "Safety:"):
		return m.theme.warning.Render(line)
	case strings.HasPrefix(line, "[!]"):
		return m.theme.danger.Render(line)
	case strings.Contains(lower, "permanently") || strings.Contains(lower, "cannot be undone"):
		return m.theme.danger.Render(line)
	case strings.Contains(lower, "no new backup"):
		return m.theme.warning.Render(line)
	case strings.Contains(line, "  success"):
		return m.theme.success.Render(line)
	case strings.Contains(line, "  failure"):
		return m.theme.danger.Render(line)
	case strings.Contains(line, "  running"):
		return m.theme.warning.Render(line)
	case strings.Contains(line, "  queued"):
		return m.theme.muted.Render(line)
	case strings.HasPrefix(line, "[") || strings.HasPrefix(line, "About:") || strings.HasPrefix(line, "Command:"):
		return m.theme.muted.Render(line)
	case strings.Contains(strings.ToLower(title), "destructive") && strings.HasPrefix(line, "Action:"):
		return m.theme.danger.Render(line)
	default:
		return m.theme.text.Render(line)
	}
}
