package domainui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tuiapp/internal/config"
	"tuiapp/internal/rdap"
	"tuiapp/internal/theme"
	"tuiapp/internal/ui"
)

type fakeLookup struct {
	called string
	result rdap.Result
	err    error
	ctx    context.Context
}

func (f *fakeLookup) Lookup(ctx context.Context, domain string) (rdap.Result, error) {
	f.called = domain
	f.ctx = ctx
	return f.result, f.err
}

type store struct{}

func (store) Save(config.Config) error { return nil }
func testContext() ui.Context {
	p, _ := theme.Lookup("neon")
	return ui.Context{Width: 60, Height: 16, Theme: p, Config: config.Default()}
}
func key(code rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: code} }

func TestInputRoutesThroughShell(t *testing.T) {
	s := New(&fakeLookup{})
	cfg := config.Default()
	cfg.StartupAnimation = false
	m, err := ui.New(cfg, store{}, "unused", s)
	if err != nil {
		t.Fatal(err)
	}
	m.Init()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Update(key(tea.KeyEnter))
	m.Update(key('4'))
	for _, r := range "q123.com" {
		if _, cmd := m.Update(key(r)); cmd != nil {
			t.Fatal("typing triggered a shell command")
		}
	}
	if string(s.input) != "q123.com" {
		t.Fatalf("input %q", s.input)
	}
	m.Update(key(tea.KeyTab))
	m.Update(tea.PasteMsg{Content: "hidden"})
	if string(s.input) != "q123.com" {
		t.Fatal("paste reached inactive input")
	}
	m.Update(key('4'))
	m.Update(tea.PasteMsg{Content: ".net"})
	if string(s.input) != "q123.com.net" {
		t.Fatal("active paste lost")
	}
	m.Update(key(tea.KeyF1))
	m.Update(tea.PasteMsg{Content: "hidden"})
	m.Update(key(tea.KeyEscape))
	if string(s.input) != "q123.com.net" {
		t.Fatal("paste leaked through help")
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("Ctrl+C captured by input")
	}
}

func lookupCommand(t *testing.T, cmd tea.Cmd) tea.Cmd {
	t.Helper()
	if cmd == nil {
		t.Fatal("missing command")
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatal("expected lookup and spinner")
	}
	return batch[0]
}

func TestLookupStatesAndStaleResults(t *testing.T) {
	f := &fakeLookup{result: rdap.Result{Domain: "example.com", Registrar: "Example", Retrieved: time.Now()}}
	s := New(f)
	c := testContext()
	s.Update(tea.PasteMsg{Content: "Example.COM."}, c)
	_, cmd := s.Update(key(tea.KeyEnter), c)
	lookup := lookupCommand(t, cmd)
	if !s.loading || s.editing {
		t.Fatal("loading state")
	}
	msg := lookup()
	s.Update(msg, c)
	if s.loading || s.result == nil || s.result.Domain != "example.com" || f.called != "example.com" {
		t.Fatal("result missing")
	}
	s.Update(key(tea.KeyEnter), c)
	_, cmd = s.Update(key(tea.KeyEnter), c)
	lookup = lookupCommand(t, cmd)
	s.Update(key(tea.KeyEscape), c)
	s.Update(lookup(), c)
	if s.loading || s.result != nil || s.err != "Lookup cancelled." {
		t.Fatal("stale result replaced cancellation")
	}
	if f.ctx.Err() != context.Canceled {
		t.Fatal("request not cancelled")
	}
	f.err = errors.New("service unavailable")
	_, cmd = s.Update(key(tea.KeyEnter), c)
	s.Update(lookupCommand(t, cmd)(), c)
	if !s.editing || s.err != "service unavailable" {
		t.Fatal("error is not retryable")
	}
}

func TestInvalidInputAndRendering(t *testing.T) {
	s := New(&fakeLookup{})
	c := testContext()
	s.Update(tea.PasteMsg{Content: "https://example.com"}, c)
	if _, cmd := s.Update(key(tea.KeyEnter), c); cmd != nil || s.err == "" {
		t.Fatal("invalid input started network request")
	}
	s.err = ""
	s.editing = false
	s.result = &rdap.Result{Domain: "example.com", Status: []string{"active"}, Nameservers: []string{"ns1.example.com"}, Retrieved: time.Now()}
	for _, size := range [][2]int{{32, 8}, {56, 12}, {96, 19}} {
		c.Width, c.Height = size[0], size[1]
		v := s.View(c)
		if lipgloss.Height(v) > c.Height || lipgloss.Width(v) > c.Width {
			t.Fatalf("overflow at %v", size)
		}
		s.Update(key(tea.KeyEnd), c)
		if !strings.Contains(ansi.Strip(s.View(c)), "Retrieved (UTC)") {
			t.Fatal("bottom of results unreachable")
		}
		s.Update(key(tea.KeyHome), c)
	}
}
