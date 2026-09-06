package app

import (
	"os"
	"strings"

	"charm.land/lipgloss/v2"
)

type theme struct {
	accent       lipgloss.Style
	text         lipgloss.Style
	muted        lipgloss.Style
	subtle       lipgloss.Style
	success      lipgloss.Style
	warning      lipgloss.Style
	danger       lipgloss.Style
	header       lipgloss.Style
	paneTitle    lipgloss.Style
	key          lipgloss.Style
	focusedRow   lipgloss.Style
	selectedMark lipgloss.Style
	modalTitle   lipgloss.Style
	modalBorder  lipgloss.Style
	dangerBorder lipgloss.Style
}

func colorEnabledFromEnvironment() bool {
	return strings.TrimSpace(os.Getenv("NO_COLOR")) == "" && os.Getenv("TERM") != "dumb"
}
func newTheme(dark, colorEnabled bool) theme {
	base := theme{
		accent:       lipgloss.NewStyle().Bold(true),
		text:         lipgloss.NewStyle(),
		muted:        lipgloss.NewStyle().Faint(true),
		subtle:       lipgloss.NewStyle().Faint(true),
		success:      lipgloss.NewStyle().Bold(true),
		warning:      lipgloss.NewStyle().Bold(true),
		danger:       lipgloss.NewStyle().Bold(true),
		header:       lipgloss.NewStyle().Bold(true),
		paneTitle:    lipgloss.NewStyle().Bold(true),
		key:          lipgloss.NewStyle().Bold(true),
		focusedRow:   lipgloss.NewStyle().Bold(true),
		selectedMark: lipgloss.NewStyle().Bold(true),
		modalTitle:   lipgloss.NewStyle().Bold(true),
		modalBorder:  lipgloss.NewStyle(),
		dangerBorder: lipgloss.NewStyle().Bold(true),
	}
	if !colorEnabled {
		return base
	}

	pick := lipgloss.LightDark(dark)
	accent := pick(lipgloss.Color("#5B3FD6"), lipgloss.Color("#8B7CFF"))
	text := pick(lipgloss.Color("#20242C"), lipgloss.Color("#E8ECF4"))
	muted := pick(lipgloss.Color("#667085"), lipgloss.Color("#8F9BAD"))
	border := pick(lipgloss.Color("#C9D1DD"), lipgloss.Color("#3D4656"))
	success := pick(lipgloss.Color("#167A55"), lipgloss.Color("#45D19A"))
	warning := pick(lipgloss.Color("#9A5B00"), lipgloss.Color("#F2C14E"))
	danger := pick(lipgloss.Color("#B4233D"), lipgloss.Color("#FF7185"))
	focusBG := pick(lipgloss.Color("#E8E3FF"), lipgloss.Color("#2B2548"))
	focusFG := pick(lipgloss.Color("#241B55"), lipgloss.Color("#F7F5FF"))

	base.accent = base.accent.Foreground(accent)
	base.text = base.text.Foreground(text)
	base.muted = lipgloss.NewStyle().Foreground(muted)
	base.subtle = lipgloss.NewStyle().Foreground(border)
	base.success = base.success.Foreground(success)
	base.warning = base.warning.Foreground(warning)
	base.danger = base.danger.Foreground(danger)
	base.header = base.header.Foreground(accent)
	base.paneTitle = base.paneTitle.Foreground(accent)
	base.key = base.key.Foreground(accent)
	base.focusedRow = base.focusedRow.Foreground(focusFG).Background(focusBG)
	base.selectedMark = base.selectedMark.Foreground(accent)
	base.modalTitle = base.modalTitle.Foreground(accent)
	base.modalBorder = base.modalBorder.Foreground(border)
	base.dangerBorder = base.dangerBorder.Foreground(danger)
	return base
}
func (t theme) detail(label, value string) string {
	return t.muted.Render(label+":") + " " + t.text.Render(value)
}

func (t theme) shortcut(key, label string) string {
	return t.key.Render(key) + "  " + t.muted.Render(label)
}

func (t theme) statusKey(label string) string {
	return t.muted.Render(label + ":")
}

func (t theme) stateStyle(state string) lipgloss.Style {
	switch state {
	case "success":
		return t.success
	case "failure":
		return t.danger
	case "running":
		return t.warning
	default:
		return t.muted
	}
}
func (t theme) compactShortcut(key, label string) string {
	return t.key.Render(key) + t.muted.Render(" "+label)
}
