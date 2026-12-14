package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type splashLayout struct {
	logo      string
	top, x, y int
}

func (m *Model) splashLayout() splashLayout {
	l := m.layout
	logo := heading(m.context(), "NEXUS")
	if l.Width >= bannerWidth && l.Height >= bannerHeight+14 {
		logo = banner
	}
	top := max(1, min(3, l.Height/12))
	y := max(top+lipgloss.Height(logo)+2, (l.Height-7)/2)
	return splashLayout{logo: logo, top: top, x: max(0, (l.Width-24)/2), y: y}
}

func (m *Model) launch() (tea.Model, tea.Cmd) {
	m.splash, m.animating = false, false
	return m, m.activate(m.active)
}

func (m *Model) updateSplash(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.layout = Measure(msg.Width, msg.Height)
	case frameMsg:
		if !m.animating {
			return m, nil
		}
		m.frame++
		if m.frame >= 30 {
			m.animating = false
			return m, nil
		}
		return m, animationTick()
	case tea.KeyPressMsg:
		if msg.String() == "q" || msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.layout.Tiny {
			return m, nil
		}
		switch msg.String() {
		case "tab", "shift+tab", "up", "down", "left", "right":
			m.splashFocus = 1 - m.splashFocus
		case "enter", " ":
			if m.splashFocus == 0 {
				return m.launch()
			}
		}
	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft || m.layout.Tiny {
			return m, nil
		}
		layout := m.splashLayout()
		if msg.X < layout.x || msg.X >= layout.x+24 {
			return m, nil
		}
		for i := 0; i < 2; i++ {
			y := layout.y + i*4
			if msg.Y >= y && msg.Y < y+3 {
				m.splashFocus = i
				if i == 0 {
					return m.launch()
				}
				break
			}
		}
	}
	return m, nil
}

func (m *Model) splashView() string {
	l, c := m.layout, m.context()
	layout := m.splashLayout()
	rows := make([]string, l.Height)
	put := func(y int, text string) {
		for i, line := range strings.Split(text, "\n") {
			if y+i >= 0 && y+i < len(rows) {
				rows[y+i] = line
			}
		}
	}
	put(layout.top, lipgloss.PlaceHorizontal(l.Width, lipgloss.Center, layout.logo))
	for i, label := range []string{"Launch", "Noob Mode"} {
		style := lipgloss.NewStyle().Width(22).Align(lipgloss.Center).Border(lipgloss.RoundedBorder()).Foreground(lipgloss.Color(c.Theme.Text)).BorderForeground(lipgloss.Color(c.Theme.Border))
		if i == 1 {
			style = style.Foreground(lipgloss.Color(c.Theme.Muted))
		}
		if i == m.splashFocus {
			style = style.BorderForeground(lipgloss.Color(c.Theme.Accent)).Bold(true)
			if i == 0 {
				style = style.Background(lipgloss.Color(c.Theme.Primary)).Foreground(lipgloss.Color(c.Theme.Background))
			}
		}
		button := style.Render(label)
		for row, line := range strings.Split(button, "\n") {
			put(layout.y+i*4+row, strings.Repeat(" ", layout.x)+line)
		}
	}
	hint := "Noob Mode · coming soon"
	if m.animating {
		progress := min(18, m.frame*18/30)
		hint = strings.Repeat("━", progress) + strings.Repeat("─", 18-progress)
	}
	put(l.Height-3, lipgloss.PlaceHorizontal(l.Width, lipgloss.Center, ink(c.Theme.Muted, hint)))
	put(l.Height-1, lipgloss.PlaceHorizontal(l.Width, lipgloss.Center, ink(c.Theme.Muted, "Tab / ↑↓ select · Enter / click · q quit")))
	return strings.Join(rows, "\n")
}
