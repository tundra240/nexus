// Package ui implements the reusable application shell and screen lifecycle.
package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"tuiapp/internal/config"
	"tuiapp/internal/theme"
)

type SettingsStore interface{ Save(config.Config) error }
type bindings struct{ quit, next, previous, help, back key.Binding }

func defaultBindings() bindings {
	return bindings{
		key.NewBinding(key.WithKeys("q", "ctrl+c")),
		key.NewBinding(key.WithKeys("tab")),
		key.NewBinding(key.WithKeys("shift+tab")),
		key.NewBinding(key.WithKeys("?", "f1")),
		key.NewBinding(key.WithKeys("esc")),
	}
}

type frameMsg struct{}
type savedMsg struct {
	config config.Config
	err    error
}

// Model owns shared state. Screens own their local state; commands own I/O.
type Model struct {
	config, saved                config.Config
	store                        SettingsStore
	configPath                   string
	screens                      []Screen
	initialized                  []bool
	active                       int
	layout                       Layout
	keys                         bindings
	offsets                      map[string]int
	help, confirmingQuit, saving bool
	animating                    bool
	splash                       bool
	splashFocus                  int
	frame                        int
	status                       string
	statusError                  bool
}

// New validates the complete registry before starting the event loop.
func New(cfg config.Config, store SettingsStore, path string, modules ...Screen) (*Model, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if store == nil {
		return nil, fmt.Errorf("settings store is required")
	}
	m := &Model{config: cfg, saved: cfg, store: store, configPath: path, keys: defaultBindings(), offsets: make(map[string]int), animating: cfg.StartupAnimation, status: "Ready / local workspace"}
	m.splash = true
	m.screens = []Screen{dashboardScreen{}, modulesScreen{}, settingsScreen{}}
	m.screens = append(m.screens, modules...)
	seen := make(map[string]bool)
	found := false
	for i, s := range m.screens {
		if s == nil || strings.TrimSpace(s.ID()) == "" || strings.TrimSpace(s.Title()) == "" {
			return nil, fmt.Errorf("screens require an ID and title")
		}
		if seen[s.ID()] {
			return nil, fmt.Errorf("duplicate screen ID %q", s.ID())
		}
		seen[s.ID()] = true
		if s.ID() == cfg.StartScreen {
			m.active, found = i, true
		}
	}
	if !found {
		return nil, fmt.Errorf("start_screen %q is not registered; update %s", cfg.StartScreen, path)
	}
	m.initialized = make([]bool, len(m.screens))
	return m, nil
}

func animationTick() tea.Cmd {
	return tea.Tick(time.Second/24, func(time.Time) tea.Msg { return frameMsg{} })
}
func (m *Model) Init() tea.Cmd {
	if m.animating {
		return animationTick()
	}
	return nil
}
func (m *Model) activate(index int) tea.Cmd {
	m.active = (index + len(m.screens)) % len(m.screens)
	if m.initialized[m.active] {
		return nil
	}
	m.initialized[m.active] = true
	return m.screens[m.active].Init()
}
func (m *Model) context() Context {
	p, _ := theme.Lookup(m.config.Theme)
	c := Context{Width: m.layout.BodyWidth, Height: m.layout.BodyHeight, Compact: m.layout.Compact, Theme: p, Config: m.config, ConfigPath: m.configPath}
	for _, s := range m.screens {
		c.Screens = append(c.Screens, ScreenInfo{s.ID(), s.Title()})
	}
	return c
}
func (m *Model) dirty() bool { return m.config != m.saved }
func (m *Model) save() tea.Cmd {
	if m.saving {
		return nil
	}
	m.saving, m.status, m.statusError = true, "Saving settings...", false
	cfg, store := m.config, m.store
	return func() tea.Msg { return savedMsg{cfg, store.Save(cfg)} }
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.splash {
		return m.updateSplash(msg)
	}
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
			return m, m.activate(m.active)
		}
		return m, animationTick()
	case savedMsg:
		m.saving = false
		m.statusError = msg.err != nil
		if msg.err != nil {
			m.status = "Save failed: " + msg.err.Error()
		} else {
			m.saved = msg.config
			m.status = "Settings saved"
		}
		return m, nil
	case configChangedMsg:
		cfg := config.Config(msg)
		if err := cfg.Validate(); err != nil {
			m.status, m.statusError = err.Error(), true
			return m, nil
		}
		found := false
		for _, s := range m.screens {
			if s.ID() == cfg.StartScreen {
				found = true
			}
		}
		if !found {
			m.status, m.statusError = "Start screen is not registered", true
			return m, nil
		}
		m.config, m.status, m.statusError = cfg, "Preview applied / s to save", false
		return m, nil
	case navigateMsg:
		for i, s := range m.screens {
			if s.ID() == string(msg) {
				return m, m.activate(i)
			}
		}
		return m, nil
	case tea.KeyPressMsg:
		if !m.confirmingQuit && !m.help && !m.animating && !m.layout.Tiny && msg.String() != "ctrl+c" {
			if capture, ok := m.screens[m.active].(KeyCapture); ok && capture.CaptureKey(msg) {
				var cmd tea.Cmd
				m.offsets[m.offsetKey()] = 0
				m.screens[m.active], cmd = m.screens[m.active].Update(msg, m.context())
				return m, cmd
			}
		}
		if m.confirmingQuit {
			switch msg.String() {
			case "y":
				return m, tea.Quit
			case "n", "esc":
				m.confirmingQuit = false
			}
			return m, nil
		}
		if key.Matches(msg, m.keys.quit) {
			if m.saving {
				m.status = "Wait for settings to finish saving"
				return m, nil
			}
			if m.dirty() {
				m.confirmingQuit = true
				return m, nil
			}
			return m, tea.Quit
		}
		if m.animating {
			m.animating = false
			return m, m.activate(m.active)
		}
		if m.layout.Tiny {
			return m, nil
		}
		if key.Matches(msg, m.keys.help) {
			m.help = !m.help
			m.offsets["help"] = 0
			return m, nil
		}
		if key.Matches(msg, m.keys.back) {
			if m.help {
				m.help = false
				return m, nil
			}
			return m, m.activate(0)
		}
		if msg.String() == "pgdown" || msg.String() == "pgup" {
			delta := max(1, m.layout.BodyHeight-1)
			if msg.String() == "pgup" {
				delta = -delta
			}
			m.scroll(delta)
			return m, nil
		}
		if m.help {
			switch msg.String() {
			case "down", "j":
				m.scroll(1)
			case "up", "k":
				m.scroll(-1)
			}
			return m, nil
		}
		if key.Matches(msg, m.keys.next) {
			return m, m.activate(m.active + 1)
		}
		if key.Matches(msg, m.keys.previous) {
			return m, m.activate(m.active - 1)
		}
		if msg.String() >= "1" && msg.String() <= "9" && len(msg.String()) == 1 {
			i := int(msg.String()[0] - '1')
			if i < len(m.screens) {
				return m, m.activate(i)
			}
		}
		if msg.String() == "ctrl+s" || (m.screens[m.active].ID() == "settings" && msg.String() == "s") {
			return m, m.save()
		}
		var cmd tea.Cmd
		if s, ok := m.screens[m.active].(settingsScreen); ok {
			if cfg, changed := s.edit(msg, m.context()); changed {
				m.offsets["settings"] = 0
				return m.Update(configChangedMsg(cfg))
			}
		}
		m.screens[m.active], cmd = m.screens[m.active].Update(msg, m.context())
		if m.screens[m.active].ID() == "settings" {
			m.offsets["settings"] = 0
		}
		return m, cmd
	}
	// Pasted text belongs only to the visible input, never background screens.
	if _, ok := msg.(tea.PasteMsg); ok {
		if m.help || m.confirmingQuit || m.animating || m.layout.Tiny {
			return m, nil
		}
		var cmd tea.Cmd
		m.screens[m.active], cmd = m.screens[m.active].Update(msg, m.context())
		return m, cmd
	}
	var commands []tea.Cmd
	for i, s := range m.screens {
		if m.initialized[i] {
			var cmd tea.Cmd
			m.screens[i], cmd = s.Update(msg, m.context())
			commands = append(commands, cmd)
		}
	}
	return m, tea.Batch(commands...)
}

func (m *Model) body() string {
	c := m.context()
	if m.confirmingQuit {
		return heading(c, "UNSAVED SETTINGS") + "\n\nDiscard your changes and quit?\n\ny  discard and quit\nn / Esc  keep editing"
	}
	if m.help {
		guide := "Tab / Shift+Tab   Next / previous screen\n1–9               Open screen directly\nEsc               Dashboard / close help\n? / F1            Toggle this guide\nPgUp / PgDn       Scroll content\n\nSETTINGS\nUp/down or j/k    Select setting\nLeft/right        Change value\nEnter / Space     Cycle value\ns / Ctrl+S        Save settings\n\nMODULES\nUp/down or j/k    Select module\nEnter             Open module\n\nq / Ctrl+C        Quit (checks unsaved changes)"
		if m.statusError {
			guide += "\n\nLAST ERROR\n" + m.status
		}
		return heading(c, "KEYBOARD GUIDE") + "\n\n" + paragraph(c, guide)
	}
	return m.screens[m.active].View(c)
}
func (m *Model) offsetKey() string {
	if m.confirmingQuit {
		return "quit"
	}
	if m.help {
		return "help"
	}
	return m.screens[m.active].ID()
}
func (m *Model) scroll(delta int) {
	limit := max(0, len(strings.Split(m.body(), "\n"))-m.layout.BodyHeight)
	k := m.offsetKey()
	m.offsets[k] = min(limit, max(0, m.offsets[k]+delta))
}
