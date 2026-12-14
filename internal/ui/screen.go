package ui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"tuiapp/internal/config"
	"tuiapp/internal/theme"
)

// Screen is the extension point for application modules. IDs must be stable and
// unique. Keep business logic outside this package and perform I/O via commands.
// Init runs once on first activation. Keys go only to the active screen; other
// messages go to all initialized screens, which must ignore unrelated types.
type Screen interface {
	ID() string
	Title() string
	Init() tea.Cmd
	Update(tea.Msg, Context) (Screen, tea.Cmd)
	View(Context) string
}

// KeyCapture lets a screen protect focused inputs from printable shell shortcuts.
// Ctrl+C always remains a shell action. Tab and F1 should remain available.
type KeyCapture interface{ CaptureKey(tea.KeyPressMsg) bool }
type FooterProvider interface{ Footer() string }

type Context struct {
	Width, Height int
	Compact       bool
	Theme         theme.Palette
	Config        config.Config
	Screens       []ScreenInfo
	ConfigPath    string
}

type ScreenInfo struct{ ID, Title string }

func ink(colour, text string) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(colour)).Render(text)
}
func heading(c Context, text string) string {
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(c.Theme.Primary)).Render(text)
}
func paragraph(c Context, text string) string {
	return lipgloss.NewStyle().Width(max(1, c.Width)).Render(text)
}

type dashboardScreen struct{}

func (dashboardScreen) ID() string                                  { return "dashboard" }
func (dashboardScreen) Title() string                               { return "Dashboard" }
func (dashboardScreen) Init() tea.Cmd                               { return nil }
func (s dashboardScreen) Update(tea.Msg, Context) (Screen, tea.Cmd) { return s, nil }
func (dashboardScreen) View(c Context) string {
	intro := heading(c, "YOUR TERMINAL. YOUR WORKSPACE.") + "\n\n" + paragraph(c, "A quiet starting point for focused work. Choose a module, or make this space your own in Settings.")
	if c.Compact {
		return intro + "\n\n" + ink(c.Theme.Accent, "READY") + "  " + c.Theme.Name + "\n\nTab  explore screens   /   ?  shortcuts"
	}
	cardWidth := max(1, (c.Width-3)/2)
	card := func(title, body string) string {
		return lipgloss.NewStyle().Border(lipgloss.NormalBorder()).BorderForeground(lipgloss.Color(c.Theme.Border)).Padding(1).Width(max(1, cardWidth-2)).Render(heading(c, title) + "\n\n" + body)
	}
	left := card("01 / EXPLORE", "Open Modules to discover\nyour available workspaces.\n\n[2]  Browse modules")
	right := card("02 / MAKE IT YOURS", "Change the palette and\nchoose your startup screen.\n\n[3]  Open settings")
	return intro + "\n\n" + lipgloss.JoinHorizontal(lipgloss.Top, left, "   ", right) + "\n\n" + ink(c.Theme.Success, "● Ready") + ink(c.Theme.Muted, "  /  Local workspace  /  Keyboard first")
}

type modulesScreen struct{ selected int }

func (modulesScreen) ID() string    { return "modules" }
func (modulesScreen) Title() string { return "Modules" }
func (modulesScreen) Init() tea.Cmd { return nil }

type navigateMsg string

func moduleList(c Context) []ScreenInfo {
	var list []ScreenInfo
	for _, s := range c.Screens {
		if s.ID != "dashboard" && s.ID != "modules" && s.ID != "settings" {
			list = append(list, s)
		}
	}
	return list
}
func (s modulesScreen) Update(msg tea.Msg, c Context) (Screen, tea.Cmd) {
	list := moduleList(c)
	if k, ok := msg.(tea.KeyPressMsg); ok && len(list) > 0 {
		switch k.String() {
		case "up", "k":
			s.selected = (s.selected + len(list) - 1) % len(list)
		case "down", "j":
			s.selected = (s.selected + 1) % len(list)
		case "enter":
			id := list[s.selected].ID
			return s, func() tea.Msg { return navigateMsg(id) }
		}
	}
	return s, nil
}
func (s modulesScreen) View(c Context) string {
	list := moduleList(c)
	text := heading(c, "MODULE LIBRARY") + "\n\n"
	if len(list) == 0 {
		return text + paragraph(c, "Your workspace is ready for its first module.") + "\n\n" + ink(c.Theme.Muted, "No modules installed yet.")
	}
	start := max(0, s.selected-max(1, c.Height-5)+1)
	for i := start; i < len(list) && i < start+max(1, c.Height-5); i++ {
		label := "  " + list[i].Title
		if i == s.selected {
			label = ink(c.Theme.Accent, "> "+list[i].Title)
		}
		text += label + "\n"
	}
	return text + "\nUp/down  select   Enter  open"
}

type settingsScreen struct{ selected int }

func (settingsScreen) ID() string    { return "settings" }
func (settingsScreen) Title() string { return "Settings" }
func (settingsScreen) Init() tea.Cmd { return nil }

type configChangedMsg config.Config

func (s settingsScreen) Update(msg tea.Msg, c Context) (Screen, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return s, nil
	}
	switch k.String() {
	case "up", "k":
		s.selected = (s.selected + 4) % 5
	case "down", "j":
		s.selected = (s.selected + 1) % 5
	}
	return s, nil
}

// Edits are synchronous model transitions; only filesystem saves use commands.
func (s settingsScreen) edit(k tea.KeyPressMsg, c Context) (config.Config, bool) {
	switch k.String() {
	case "left", "right", "enter", " ":
		delta := 1
		if k.String() == "left" {
			delta = -1
		}
		cfg := c.Config
		switch s.selected {
		case 0:
			cfg.Theme = theme.Next(cfg.Theme, delta)
		case 1:
			cfg.StartupAnimation = !cfg.StartupAnimation
		case 3:
			cfg.BackgroundColour = theme.NextBackgroundColour(cfg.BackgroundColour, delta)
			if cfg.BackgroundStyle == "terminal" {
				cfg.BackgroundStyle = "solid"
			}
		case 4:
			cfg.BackgroundStyle = theme.NextBackgroundStyle(cfg.BackgroundStyle, delta)
		case 2:
			for i, screen := range c.Screens {
				if screen.ID == cfg.StartScreen {
					cfg.StartScreen = c.Screens[(i+delta+len(c.Screens))%len(c.Screens)].ID
					break
				}
			}
		}
		return cfg, true
	}
	return c.Config, false
}
func (s settingsScreen) View(c Context) string {
	animation := "Off"
	if c.Config.StartupAnimation {
		animation = "On"
	}
	start := c.Config.StartScreen
	for _, screen := range c.Screens {
		if screen.ID == start {
			start = screen.Title
			break
		}
	}
	colour := theme.BackgroundName(c.Config.BackgroundColour)
	if c.Config.BackgroundStyle == "terminal" {
		colour = "Terminal default"
	}
	rows := []string{"Theme             " + c.Theme.Name, "Startup animation " + animation, "Start screen      " + start, "Background colour " + colour, "Background style  " + c.Config.BackgroundStyle}
	text := heading(c, "MAKE IT YOURS") + "\n\n"
	for i, row := range rows {
		if i == s.selected {
			text += ink(c.Theme.Accent, "> "+row)
		} else {
			text += "  " + row
		}
		text += "\n"
	}
	text += "\n" + paragraph(c, "Up/down select · Left/right change · s save")
	if c.Height >= 13 {
		text += "\n\n" + ink(c.Theme.Muted, paragraph(c, fmt.Sprintf("Saved locally to:\n%s", c.ConfigPath)))
	}
	return text
}
