package ui

import (
	"fmt"
	"strings"

	"tuiapp/internal/theme"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func (m *Model) View() tea.View {
	c, l := m.context(), m.layout
	if l.Width == 0 || l.Height == 0 {
		v := tea.NewView("")
		v.AltScreen = true
		return v
	}
	var content string
	if l.Tiny {
		content = "NEXUS\n\nResize to at least 36 × 16.\nq quit"
		if m.confirmingQuit {
			content = "Unsaved changes.\nQuit? y=yes n=no"
		}
	} else if m.splash {
		content = m.splashView()
	} else if m.animating {
		progress := min(24, m.frame*24/30)
		text := startupTitle(c, l.Width, l.Height) + "\n\n" + ink(c.Theme.Accent, strings.Repeat("━", progress)) + ink(c.Theme.Border, strings.Repeat("─", 24-progress)) + "\n\nPreparing your workspace\n\n" + ink(c.Theme.Muted, "Any key to skip / q to quit")
		content = lipgloss.Place(l.Width, l.Height, lipgloss.Center, lipgloss.Center, text)
	} else {
		header := banner + "\n" + ink(c.Theme.Muted, "made by nofo22") + "\n"
		if !l.LargeTitle {
			header = heading(c, "NEXUS") + ink(c.Theme.Muted, " / workspace") + "\n"
		}
		var tabs []string
		for i, s := range m.screens {
			label := fmt.Sprintf(" %d %s ", i+1, s.Title())
			if i == m.active {
				label = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(c.Theme.Background)).Background(lipgloss.Color(c.Theme.Primary)).Render(label)
			} else {
				label = ink(c.Theme.Muted, label)
			}
			tabs = append(tabs, label)
		}
		navigation := strings.Join(tabs, " ")
		if lipgloss.Width(navigation) > l.Width {
			navigation = heading(c, fmt.Sprintf("%02d / %02d  %s", m.active+1, len(m.screens), m.screens[m.active].Title())) + ink(c.Theme.Muted, "  Tab ›")
		}
		lines := strings.Split(m.body(), "\n")
		offset := min(m.offsets[m.offsetKey()], max(0, len(lines)-l.BodyHeight))
		body := Fit(strings.Join(lines[offset:], "\n"), l.BodyWidth, l.BodyHeight)
		panel := lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(lipgloss.Color(c.Theme.Border)).Padding(0, 1).Render(body)
		status := m.status
		if m.dirty() {
			status = "* Unsaved settings / " + status
		}
		if len(lines) > l.BodyHeight {
			status += " / PgUp/PgDn scroll"
		}
		colour := c.Theme.Muted
		if m.statusError {
			colour = c.Theme.Error
		}
		footer := "Tab screens  ·  ? help  ·  q quit"
		if provider, ok := m.screens[m.active].(FooterProvider); ok {
			footer = provider.Footer()
		}
		if m.screens[m.active].ID() == "settings" {
			footer = "↑↓ select  ·  ←→ change  ·  s save"
		}
		if m.help {
			footer = "PgUp/PgDn scroll  ·  Esc close"
		}
		if m.confirmingQuit {
			footer = "y discard and quit  ·  n keep editing"
		}
		content = strings.Join([]string{header, navigation, "", panel, ink(colour, status), ink(c.Theme.Accent, footer)}, "\n")
	}
	lines := strings.Split(Fit(content, l.Width, l.Height), "\n")
	for row, line := range lines {
		style := lipgloss.NewStyle().Foreground(lipgloss.Color(c.Theme.Text))
		if colour := theme.BackgroundAt(c.Theme, c.Config.BackgroundColour, c.Config.BackgroundStyle, row, l.Height); colour != "" {
			style = style.Background(lipgloss.Color(colour))
		}
		lines[row] = style.Render(line)
	}
	v := tea.NewView(strings.Join(lines, "\n"))
	// Set the terminal's default background as well as painting content cells.
	// Bubble Tea resets this on exit; nil restores it for the Terminal style.
	if colour := theme.BackgroundAt(c.Theme, c.Config.BackgroundColour, c.Config.BackgroundStyle, 0, l.Height); colour != "" {
		v.BackgroundColor = lipgloss.Color(colour)
	}
	v.AltScreen = true
	if m.splash && !m.layout.Tiny {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}
