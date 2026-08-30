package app

import (
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

const (
	minTerminalWidth   = 40
	minTerminalHeight  = 12
	wideLayoutMinWidth = 72
)

type layoutMetrics struct {
	Width        int
	Height       int
	ListStartY   int
	ListCapacity int
	LeftWidth    int
	RightWidth   int
	FooterRows   int
	Wide         bool
	TooSmall     bool
}

func (m Model) layout() layoutMetrics {
	width, height := m.width, m.height
	if width <= 0 {
		width = 100
	}
	if height <= 0 {
		height = 24
	}
	metrics := layoutMetrics{Width: width, Height: height}
	if width < minTerminalWidth || height < minTerminalHeight {
		metrics.TooSmall = true
		return metrics
	}

	metrics.Wide = width >= wideLayoutMinWidth
	metrics.ListStartY = 2
	metrics.FooterRows = m.statusRowCount()
	if m.validation != "" {
		metrics.FooterRows++
	}
	if m.dialog != dialogNone {
		metrics.FooterRows += 6
	}
	if m.actionStage != actionNone {
		metrics.FooterRows += m.actionReservedRows()
	}
	metrics.ListCapacity = height - metrics.ListStartY - metrics.FooterRows
	if metrics.ListCapacity < 0 {
		metrics.ListCapacity = 0
	}
	if metrics.Wide {
		metrics.LeftWidth = width * 52 / 100
		metrics.RightWidth = width - metrics.LeftWidth - 3
		if metrics.RightWidth < 0 {
			metrics.RightWidth = 0
		}
	} else {
		metrics.LeftWidth = width
	}
	return metrics
}

func displayWidth(value string) int {
	return runewidth.StringWidth(value)
}

func displayPrefix(value string, width int) string {
	if width <= 0 {
		return ""
	}
	var result strings.Builder
	used := 0
	for _, r := range value {
		runeWidth := runewidth.RuneWidth(r)
		if runeWidth < 0 {
			runeWidth = 0
		}
		if used+runeWidth > width {
			break
		}
		result.WriteRune(r)
		used += runeWidth
	}
	return result.String()
}

func clipDisplay(value string, width int) string {
	if width <= 0 {
		return ""
	}
	if displayWidth(value) <= width {
		return value
	}
	if width == 1 {
		return "…"
	}
	return displayPrefix(value, width-1) + "…"
}

func padDisplay(value string, width int) string {
	clipped := clipDisplay(value, width)
	padding := width - displayWidth(clipped)
	if padding <= 0 {
		return clipped
	}
	return clipped + strings.Repeat(" ", padding)
}

func splitDisplayChunks(value string, width int) []string {
	if width <= 0 || value == "" {
		return nil
	}
	chunks := []string{}
	for len(value) > 0 {
		var chunk strings.Builder
		used := 0
		consumed := 0
		for consumed < len(value) {
			r, size := utf8.DecodeRuneInString(value[consumed:])
			runeWidth := runewidth.RuneWidth(r)
			if runeWidth < 0 {
				runeWidth = 0
			}
			if used+runeWidth > width {
				if used == 0 {
					chunk.WriteRune('…')
					consumed += size
				}
				break
			}
			chunk.WriteRune(r)
			used += runeWidth
			consumed += size
		}
		if consumed == 0 {
			break
		}
		chunks = append(chunks, chunk.String())
		value = value[consumed:]
	}
	return chunks
}
func wrapDisplay(value string, width int) []string {
	if width <= 0 {
		return []string{""}
	}
	words := strings.Fields(value)
	if len(words) == 0 {
		return []string{""}
	}
	lines := []string{}
	current := ""
	for _, word := range words {
		if current != "" && displayWidth(current)+1+displayWidth(word) <= width {
			current += " " + word
			continue
		}
		if current != "" {
			lines = append(lines, current)
			current = ""
		}
		chunks := splitDisplayChunks(word, width)
		if len(chunks) == 0 {
			continue
		}
		lines = append(lines, chunks[:len(chunks)-1]...)
		current = chunks[len(chunks)-1]
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}

func viewportBounds(total, focus, capacity int) (start, end int) {
	if total <= 0 || capacity <= 0 {
		return 0, 0
	}
	if focus < 0 {
		focus = 0
	}
	if focus >= total {
		focus = total - 1
	}
	if capacity >= total {
		return 0, total
	}
	if focus >= capacity {
		start = focus - capacity + 1
	}
	end = start + capacity
	if end > total {
		end = total
		start = end - capacity
	}
	return start, end
}
