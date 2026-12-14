package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestBackgroundPreviewSaveAndTerminalDefault(t *testing.T) {
	m, store := newTestModel(t)
	press(m, '3')
	for i := 0; i < 3; i++ {
		press(m, tea.KeyDown)
	}
	press(m, tea.KeyRight)
	if m.config.BackgroundColour != "#000000" || !m.dirty() {
		t.Fatal("colour preview not applied")
	}
	press(m, tea.KeyDown)
	press(m, tea.KeyRight)
	if m.config.BackgroundStyle != "gradient" {
		t.Fatal("style preview not applied")
	}
	deliver(m, press(m, 's'))
	if m.dirty() || store.value.BackgroundStyle != "gradient" {
		t.Fatal("background not saved")
	}
	press(m, tea.KeyRight)
	if m.View().BackgroundColor != nil {
		t.Fatal("terminal style must reset default background")
	}
	press(m, tea.KeyUp)
	press(m, tea.KeyRight)
	if m.config.BackgroundStyle != "solid" || m.View().BackgroundColor == nil {
		t.Fatal("colour must set actual terminal background")
	}
	r, g, b, _ := m.View().BackgroundColor.RGBA()
	if r>>8 != 9 || g>>8 != 20 || b>>8 != 38 {
		t.Fatalf("wrong terminal colour: %x %x %x", r, g, b)
	}
}

func TestBackgroundPreservesContentAndBounds(t *testing.T) {
	m, _ := newTestModel(t)
	for _, size := range [][2]int{{1, 1}, {36, 16}, {80, 25}, {120, 40}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m.config.BackgroundStyle = "solid"
		m.saved = m.config
		original := ansi.Strip(m.View().Content)
		for _, style := range []string{"solid", "gradient", "terminal"} {
			m.config.BackgroundStyle = style
			m.saved = m.config
			view := m.View().Content
			if ansi.Strip(view) != original {
				t.Fatalf("background altered content at %v (%s):\nwant %q\ngot  %q", size, style, original, ansi.Strip(view))
			}
			if lipgloss.Height(view) != size[1] {
				t.Fatal("height changed")
			}
			for _, line := range strings.Split(view, "\n") {
				if lipgloss.Width(line) != size[0] {
					t.Fatal("width changed")
				}
			}
		}
	}
}
