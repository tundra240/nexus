package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tuiapp/internal/config"
	"tuiapp/internal/theme"
)

type memoryStore struct {
	value config.Config
	err   error
	saves int
}

func (s *memoryStore) Save(c config.Config) error {
	s.saves++
	if s.err == nil {
		s.value = c
	}
	return s.err
}
func newTestModel(t *testing.T, modules ...Screen) (*Model, *memoryStore) {
	t.Helper()
	cfg := config.Default()
	cfg.StartupAnimation = false
	s := &memoryStore{}
	m, err := New(cfg, s, "test-config.toml", modules...)
	if err != nil {
		t.Fatal(err)
	}
	m.Init()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	press(m, tea.KeyEnter)
	return m, s
}
func press(m *Model, code rune, mods ...tea.KeyMod) tea.Cmd {
	k := tea.Key{Code: code}
	if len(mods) > 0 {
		k.Mod = mods[0]
	}
	_, cmd := m.Update(tea.KeyPressMsg(k))
	return cmd
}
func deliver(m *Model, cmd tea.Cmd) {
	if cmd != nil {
		m.Update(cmd())
	}
}

func TestNavigationAndHelp(t *testing.T) {
	m, _ := newTestModel(t)
	press(m, tea.KeyTab, tea.ModShift)
	if m.active != 2 {
		t.Fatal("reverse wrap")
	}
	press(m, tea.KeyTab)
	if m.active != 0 {
		t.Fatal("forward wrap")
	}
	press(m, '2')
	if m.active != 1 {
		t.Fatal("direct navigation")
	}
	press(m, '?')
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	press(m, tea.KeyTab)
	if !m.help || m.active != 1 {
		t.Fatal("help must capture navigation")
	}
	press(m, tea.KeyPgDown)
	if m.offsets["help"] == 0 {
		t.Fatal("help did not scroll")
	}
	press(m, tea.KeyEscape)
	if m.help || m.active != 1 {
		t.Fatal("escape should close help first")
	}
	press(m, tea.KeyEscape)
	if m.active != 0 {
		t.Fatal("escape should open dashboard")
	}
	cmd := press(m, 'q')
	if cmd == nil {
		t.Fatal("quit missing")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("expected quit")
	}
}

func TestSettingsPersistenceAndQuitGuard(t *testing.T) {
	m, s := newTestModel(t)
	press(m, '3')
	deliver(m, press(m, tea.KeyRight))
	if m.config.Theme != "dusk" || !m.dirty() {
		t.Fatal("theme preview not applied")
	}
	press(m, tea.KeyDown)
	deliver(m, press(m, tea.KeyEnter))
	if !m.config.StartupAnimation {
		t.Fatal("animation toggle")
	}
	press(m, tea.KeyDown)
	deliver(m, press(m, tea.KeyRight))
	if m.config.StartScreen != "modules" {
		t.Fatal("start screen cycle")
	}
	if cmd := press(m, 'q'); cmd != nil || !m.confirmingQuit {
		t.Fatal("unsaved settings must block quit")
	}
	press(m, 'n')
	if m.confirmingQuit {
		t.Fatal("cancel quit")
	}
	cmd := press(m, 's')
	if !m.saving || s.saves != 0 {
		t.Fatal("save must run as a command")
	}
	if again := press(m, 's'); again != nil {
		t.Fatal("duplicate concurrent save")
	}
	deliver(m, cmd)
	if m.saving || m.dirty() || s.value != m.config {
		t.Fatal("save did not settle")
	}
	// An edit while a save is in flight must remain dirty after its old snapshot completes.
	deliver(m, press(m, tea.KeyRight))
	pending := press(m, 's')
	deliver(m, press(m, tea.KeyRight))
	deliver(m, pending)
	if !m.dirty() {
		t.Fatal("new edits incorrectly marked saved")
	}
	press(m, 'q')
	cmd = press(m, 'y')
	if cmd == nil {
		t.Fatal("discard quit missing")
	}
}

func TestSaveFailureCanRetry(t *testing.T) {
	m, s := newTestModel(t)
	press(m, '3')
	deliver(m, press(m, tea.KeyRight))
	s.err = errors.New("disk unavailable")
	deliver(m, press(m, 's'))
	if !m.dirty() || !m.statusError || !strings.Contains(m.status, "disk unavailable") {
		t.Fatal("save failure hidden or changes lost")
	}
	s.err = nil
	deliver(m, press(m, 's'))
	if m.dirty() || m.statusError {
		t.Fatal("retry failed")
	}
}

func TestAnimationLifecycle(t *testing.T) {
	for _, skip := range []bool{false, true} {
		cfg := config.Default()
		m, err := New(cfg, &memoryStore{}, "test.toml")
		if err != nil {
			t.Fatal(err)
		}
		if m.Init() == nil || m.initialized[0] {
			t.Fatal("startup should precede screen init")
		}
		if skip {
			press(m, tea.KeyEnter)
		} else {
			for i := 0; i < 30; i++ {
				m.Update(frameMsg{})
			}
			if !m.splash || m.initialized[0] {
				t.Fatal("animation must wait for Launch")
			}
			press(m, tea.KeyEnter)
		}
		if m.animating || !m.initialized[0] {
			t.Fatal("startup did not finish")
		}
		_, cmd := m.Update(frameMsg{})
		if cmd != nil {
			t.Fatal("stale frame restarted animation")
		}
	}
}

type testScreen struct {
	id                  string
	inits, keys, events int
	width               int
}

func (s *testScreen) ID() string    { return s.id }
func (s *testScreen) Title() string { return "Example module" }
func (s *testScreen) Init() tea.Cmd { s.inits++; return nil }
func (s *testScreen) Update(msg tea.Msg, c Context) (Screen, tea.Cmd) {
	s.width = c.Width
	switch msg.(type) {
	case tea.KeyPressMsg:
		s.keys++
	case moduleEvent:
		s.events++
	}
	return s, nil
}
func (s *testScreen) View(c Context) string {
	return strings.Repeat("界", c.Width) + "\n" + strings.Repeat("line\n", 80)
}

type moduleEvent struct{}

func TestModuleLifecycleAndRegistry(t *testing.T) {
	s := &testScreen{id: "example"}
	m, _ := newTestModel(t, s)
	if s.inits != 0 {
		t.Fatal("module initialized before activation")
	}
	press(m, '2')
	if !strings.Contains(ansi.Strip(m.body()), "Example module") {
		t.Fatal("module absent from library")
	}
	deliver(m, press(m, tea.KeyEnter))
	if m.active != 3 || s.inits != 1 {
		t.Fatal("module did not open")
	}
	press(m, 'x')
	if s.keys != 1 {
		t.Fatal("active key not delivered")
	}
	press(m, '1')
	press(m, 'x')
	m.Update(moduleEvent{})
	if s.keys != 1 || s.events != 1 {
		t.Fatal("inactive module event routing")
	}
	press(m, '4')
	if s.inits != 1 {
		t.Fatal("module reinitialized")
	}
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	if s.width != 56 {
		t.Fatal("module resize context")
	}
	press(m, tea.KeyPgDown)
	if m.offsets["example"] == 0 {
		t.Fatal("module content inaccessible")
	}
	if _, err := New(config.Default(), &memoryStore{}, "x", &testScreen{id: "dashboard"}); err == nil {
		t.Fatal("duplicate accepted")
	}
	if _, err := New(config.Default(), &memoryStore{}, "x", nil); err == nil {
		t.Fatal("nil accepted")
	}
	cfg := config.Default()
	cfg.StartScreen = "missing"
	if _, err := New(cfg, &memoryStore{}, "x"); err == nil {
		t.Fatal("unknown start screen accepted")
	}
}

func TestViewsFitTerminal(t *testing.T) {
	m, _ := newTestModel(t, &testScreen{id: "wide"})
	for _, p := range theme.All() {
		m.config.Theme = p.ID
		for _, size := range [][2]int{{0, 0}, {1, 1}, {20, 8}, {35, 15}, {36, 16}, {60, 20}, {79, 24}, {80, 24}, {100, 30}, {160, 48}} {
			m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			for screen := 0; screen < len(m.screens); screen++ {
				m.activate(screen)
				for state := 0; state < 4; state++ {
					m.help, m.animating, m.confirmingQuit = state == 1, state == 2, state == 3
					v := m.View()
					if !v.AltScreen {
						t.Fatal("alternate screen disabled")
					}
					if size[0] == 0 || size[1] == 0 {
						if v.Content != "" {
							t.Fatal("nonempty zero view")
						}
						continue
					}
					if lipgloss.Height(v.Content) != size[1] {
						t.Fatalf("height %v state %d: %d", size, state, lipgloss.Height(v.Content))
					}
					for _, line := range strings.Split(v.Content, "\n") {
						if lipgloss.Width(line) != size[0] {
							t.Fatalf("width %v state %d: %d", size, state, lipgloss.Width(line))
						}
					}
					if !m.layout.Tiny && state == 0 && !strings.Contains(ansi.Strip(v.Content), "·") {
						t.Fatalf("footer missing at %v", size)
					}
				}
			}
		}
	}
}

func TestFitWideCharacters(t *testing.T) {
	got := Fit("\x1b[35m界界界\x1b[0m\nsecond\nthird", 5, 2)
	if lipgloss.Height(got) != 2 || lipgloss.Width(got) != 5 || strings.Contains(got, "third") {
		t.Fatalf("bad clipping: %q", got)
	}
}

func TestRenderPreview(t *testing.T) {
	m, _ := newTestModel(t)
	for _, size := range [][2]int{{100, 30}, {36, 16}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		t.Log(fmt.Sprintf("\n%d x %d\n%s", size[0], size[1], ansi.Strip(m.View().Content)))
	}
}
