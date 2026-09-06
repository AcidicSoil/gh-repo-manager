package app

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/AcidicSoil/gh-repo-manager/internal/github"
)

func TestDisplayHelpersIgnoreANSISequences(t *testing.T) {
	styled := "\x1b[38;2;124;92;252mrepo-界-name\x1b[0m"
	plain := "repo-界-name"
	if got, want := displayWidth(styled), displayWidth(plain); got != want {
		t.Fatalf("styled width = %d, want %d", got, want)
	}
	clipped := clipDisplay(styled, 8)
	if got := displayWidth(clipped); got > 8 {
		t.Fatalf("styled clipped width = %d > 8: %q", got, clipped)
	}
	padded := padDisplay(styled, 16)
	if got := displayWidth(padded); got != 16 {
		t.Fatalf("styled padded width = %d, want 16: %q", got, padded)
	}
}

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

func TestPadDisplayHonorsTerminalCellWidth(t *testing.T) {
	for _, tc := range []struct {
		value string
		width int
	}{
		{"abcdef", 4},
		{"界界界", 4},
		{"repo-界-name", 8},
	} {
		got := padDisplay(tc.value, tc.width)
		if displayWidth(got) != tc.width {
			t.Fatalf("padDisplay(%q, %d) width = %d, value %q", tc.value, tc.width, displayWidth(got), got)
		}
	}
}

func TestWrapDisplayHonorsTerminalCellWidth(t *testing.T) {
	for _, line := range wrapDisplay("repo 界界界 description", 8) {
		if displayWidth(line) > 8 {
			t.Fatalf("wrapDisplay line width = %d > 8: %q", displayWidth(line), line)
		}
	}
}

func TestViewportBoundsStayWithinCollection(t *testing.T) {
	for _, tc := range []struct {
		total    int
		focus    int
		capacity int
	}{
		{0, 0, 5},
		{10, 0, 3},
		{10, 5, 3},
		{10, 9, 3},
		{10, 4, 20},
	} {
		start, end := viewportBounds(tc.total, tc.focus, tc.capacity)
		if start < 0 || end < start || end > tc.total || end-start > tc.capacity {
			t.Fatalf("viewportBounds(%d, %d, %d) = (%d, %d)", tc.total, tc.focus, tc.capacity, start, end)
		}
		if tc.total > 0 && tc.capacity > 0 && (tc.focus < start || tc.focus >= end) {
			t.Fatalf("viewportBounds(%d, %d, %d) does not contain focus: (%d, %d)", tc.total, tc.focus, tc.capacity, start, end)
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
		if metrics.ListStartY < 0 || metrics.ListCapacity < 0 || metrics.LeftWidth < 0 || metrics.RightWidth < 0 || metrics.FooterRows < 0 {
			t.Fatalf("layout(%dx%d) has negative bounds: %#v", size.Width, size.Height, metrics)
		}
		if metrics.Wide != (size.Width >= wideLayoutMinWidth) {
			t.Fatalf("layout(%dx%d).Wide = %t", size.Width, size.Height, metrics.Wide)
		}
		if got := metrics.ListStartY + metrics.ListCapacity + metrics.FooterRows; got > metrics.Height {
			t.Fatalf("layout(%dx%d) consumes %d rows: %#v", size.Width, size.Height, got, metrics)
		}
		if metrics.Wide {
			if got := metrics.LeftWidth + 3 + metrics.RightWidth; got > metrics.Width {
				t.Fatalf("layout(%dx%d) consumes %d columns: %#v", size.Width, size.Height, got, metrics)
			}
		} else if metrics.LeftWidth > metrics.Width {
			t.Fatalf("narrow layout left width = %d > %d", metrics.LeftWidth, metrics.Width)
		}
	}
}

func TestLayoutMarksUndersizedWindow(t *testing.T) {
	model := NewModel(browserFixture())
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 39, Height: 11})
	metrics := updated.(Model).layout()
	if !metrics.TooSmall || metrics.Width != 39 || metrics.Height != 11 {
		t.Fatalf("undersized layout = %#v", metrics)
	}
	if metrics.ListCapacity != 0 {
		t.Fatalf("undersized list capacity = %d, want 0", metrics.ListCapacity)
	}
}

func assertViewFits(t *testing.T, model Model, width, height int) {
	t.Helper()
	updated, _ := model.Update(tea.WindowSizeMsg{Width: width, Height: height})
	view := updated.(Model).View().Content
	lines := strings.Split(strings.TrimSuffix(view, "\n"), "\n")
	if len(lines) > height {
		t.Fatalf("rendered %d rows into height %d\n%s", len(lines), height, view)
	}
	for i, line := range lines {
		if got := displayWidth(line); got > width {
			t.Fatalf("line %d width = %d > %d: %q", i, got, width, line)
		}
	}
}

func TestViewFitsNormalAndUndersizedWindows(t *testing.T) {
	model := NewModel(browserFixture())
	for _, size := range []struct {
		width  int
		height int
	}{
		{120, 40},
		{80, 24},
		{50, 16},
		{39, 11},
	} {
		assertViewFits(t, model, size.width, size.height)
	}
}

func TestWrapDisplayHandlesWideRuneNarrowCell(t *testing.T) {
	for _, line := range wrapDisplay("界", 1) {
		if displayWidth(line) > 1 {
			t.Fatalf("wrapDisplay line width = %d > 1: %q", displayWidth(line), line)
		}
	}
}

func TestSearchDialogPreservesInputThatFitsInnerWidth(t *testing.T) {
	model := NewModel(browserFixture())
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 50, Height: 16})
	model = updated.(Model)
	model.dialog = dialogPlainSearch
	model.input = strings.Repeat("a", 41)

	view := model.View().Content
	if !strings.Contains(view, "> "+model.input) {
		t.Fatalf("search input was clipped despite fitting: %q", view)
	}
	if strings.Contains(view, "> "+strings.Repeat("a", 40)+"…") {
		t.Fatalf("search input ended in unexpected ellipsis: %q", view)
	}
}

func TestSplitDisplayChunksConsumesMalformedUTF8(t *testing.T) {
	malformed := string([]byte{0xff, 'a'})
	done := make(chan []string, 1)
	go func() {
		done <- splitDisplayChunks(malformed, 1)
	}()

	select {
	case chunks := <-done:
		if len(chunks) == 0 {
			t.Fatal("splitDisplayChunks returned no chunks")
		}
		for _, chunk := range chunks {
			if got := displayWidth(chunk); got > 1 {
				t.Fatalf("malformed chunk width = %d > 1: %q", got, chunk)
			}
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("splitDisplayChunks did not make progress on malformed UTF-8")
	}
}

func TestOwnerLoadValidationStaysWithinOneRenderedRow(t *testing.T) {
	model := NewModel(browserFixture())
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 50, Height: 12})
	model = updated.(Model)
	updated, _ = model.Update(OwnerLoadFailedMsg{
		Owner: "acme",
		Err:   errors.New("first line\nsecond line"),
	})
	model = updated.(Model)

	assertViewFits(t, model, 50, 12)
	if strings.Contains(model.View().Content, "first line\nsecond line") {
		t.Fatalf("validation preserved a physical newline: %q", model.View().Content)
	}
}

func TestUndersizedViewKeepsMinimumSizeVisible(t *testing.T) {
	model := NewModel(browserFixture())
	updated, _ := model.Update(tea.WindowSizeMsg{Width: 39, Height: 11})
	view := updated.(Model).View().Content
	if !strings.Contains(view, "40x12") {
		t.Fatalf("undersized view hides required minimum size: %q", view)
	}
	assertViewFits(t, model, 39, 11)
}

func TestLargeUnicodeRepositoryListFitsConstrainedView(t *testing.T) {
	data := browserFixture()
	data.Repositories = nil
	for i := 0; i < 40; i++ {
		data.Repositories = append(data.Repositories, github.Repository{
			Owner:       "alice",
			Name:        fmt.Sprintf("界界-repo-%02d", i),
			Description: "説明界界界",
		})
	}
	model := NewModel(data)
	model.cursor = len(data.Repositories) - 1
	assertViewFits(t, model, 50, 16)
	if !strings.Contains(model.View().Content, "界界-repo-39") {
		t.Fatalf("focused unicode repository is not visible: %q", model.View().Content)
	}
}
