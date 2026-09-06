package app

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestThemeUsesSemanticColorWithoutChangingContent(t *testing.T) {
	theme := newTheme(true, true)
	focused := theme.focusedRow.Render("> [x] repository")
	if !strings.Contains(focused, "\x1b[") {
		t.Fatalf("focused row has no ANSI styling: %q", focused)
	}
	if got := ansi.Strip(focused); got != "> [x] repository" {
		t.Fatalf("styled row content = %q", got)
	}
	if theme.success.Render("success") == theme.danger.Render("success") {
		t.Fatal("success and danger states render identically")
	}
}

func TestThemeCanDisableColor(t *testing.T) {
	theme := newTheme(true, false)
	for _, rendered := range []string{
		theme.accent.Render("accent"),
		theme.focusedRow.Render("focused"),
		theme.danger.Render("danger"),
	} {
		if strings.Contains(rendered, "38;") || strings.Contains(rendered, "48;") || strings.Contains(rendered, "38:") || strings.Contains(rendered, "48:") {
			t.Fatalf("color-disabled theme emitted color SGR: %q", rendered)
		}
	}
}
func TestBackgroundColorMessageAdaptsTheme(t *testing.T) {
	model := NewModel(browserFixture())
	darkFocused := model.theme.focusedRow.Render("focused")

	updated, _ := model.Update(tea.BackgroundColorMsg{Color: color.White})
	model = updated.(Model)
	lightFocused := model.theme.focusedRow.Render("focused")

	if darkFocused == lightFocused {
		t.Fatal("light terminal background did not change the theme")
	}
}
