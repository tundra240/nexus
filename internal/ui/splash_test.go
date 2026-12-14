package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tuiapp/internal/config"
)

func TestSplashLaunchAndPlaceholder(t *testing.T) {
	cfg := config.Default()
	cfg.StartupAnimation = false
	cfg.StartScreen = "example"
	screen := &testScreen{id: "example"}
	m, err := New(cfg, &memoryStore{}, "test.toml", screen)
	if err != nil {
		t.Fatal(err)
	}
	if m.Init() != nil || screen.inits != 0 {
		t.Fatal("workspace initialized before Launch")
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	press(m, tea.KeyTab)
	if m.splashFocus != 1 {
		t.Fatal("button navigation")
	}
	press(m, tea.KeyEnter)
	if !m.splash || screen.inits != 0 {
		t.Fatal("Noob Mode must be inert")
	}
	press(m, '4')
	m.Update(tea.PasteMsg{Content: "ignored"})
	if !m.splash {
		t.Fatal("shell shortcut escaped splash")
	}
	press(m, tea.KeyTab, tea.ModShift)
	press(m, tea.KeyEnter)
	if m.splash || screen.inits != 1 || m.screens[m.active].ID() != "example" {
		t.Fatal("Launch must open configured startup screen")
	}
	if m.View().MouseMode != tea.MouseModeNone {
		t.Fatal("splash mouse capture remained active")
	}
}

func TestSplashMouseAndBounds(t *testing.T) {
	for _, size := range [][2]int{{1, 1}, {36, 16}, {79, 23}, {80, 24}, {100, 30}, {160, 48}} {
		cfg := config.Default()
		cfg.StartupAnimation = false
		m, err := New(cfg, &memoryStore{}, "test.toml")
		if err != nil {
			t.Fatal(err)
		}
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		v := m.View()
		if lipgloss.Width(v.Content) != size[0] || lipgloss.Height(v.Content) != size[1] {
			t.Fatalf("overflow %v", size)
		}
		if m.layout.Tiny {
			continue
		}
		text := ansi.Strip(v.Content)
		if !strings.Contains(text, "Launch") || !strings.Contains(text, "Noob Mode") {
			t.Fatalf("missing buttons %v", size)
		}
		layout := m.splashLayout()
		if layout.x != (size[0]-24)/2 {
			t.Fatal("buttons not centred")
		}
		m.Update(tea.MouseClickMsg{X: layout.x + 5, Y: layout.y + 5, Button: tea.MouseLeft})
		if !m.splash || m.splashFocus != 1 {
			t.Fatal("Noob click should remain on splash")
		}
		m.Update(tea.MouseClickMsg{X: layout.x - 1, Y: layout.y + 1, Button: tea.MouseLeft})
		if !m.splash {
			t.Fatal("outside click launched")
		}
		m.Update(tea.MouseClickMsg{X: layout.x + 5, Y: layout.y + 1, Button: tea.MouseLeft})
		if m.splash {
			t.Fatal("Launch click failed")
		}
	}
}
