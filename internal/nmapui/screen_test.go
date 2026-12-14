package nmapui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tuiapp/internal/config"
	"tuiapp/internal/nmapscan"
	"tuiapp/internal/theme"
	"tuiapp/internal/ui"
)

type fakeService struct {
	request nmapscan.Request
	ctx     context.Context
	err     error
}

func (f *fakeService) Available() (string, error) { return "nmap.exe", nil }
func (f *fakeService) Scan(ctx context.Context, r nmapscan.Request) (nmapscan.Report, error) {
	f.ctx, f.request = ctx, r
	return nmapscan.Report{Request: r, Version: "test", Summary: "Done", Hosts: []nmapscan.Host{{Addresses: []string{"127.0.0.1"}, Ports: []nmapscan.Port{{Number: 80, Protocol: "tcp", State: "open", Service: "http"}}}}}, f.err
}

type store struct{}

func (store) Save(config.Config) error { return nil }
func key(code rune) tea.KeyPressMsg    { return tea.KeyPressMsg{Code: code} }
func ctx() ui.Context {
	p, _ := theme.Lookup("neon")
	return ui.Context{Width: 60, Height: 16, Theme: p}
}
func scan(t *testing.T, cmd tea.Cmd) tea.Cmd {
	t.Helper()
	if cmd == nil {
		t.Fatal("missing scan")
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatal("expected scan and spinner")
	}
	return batch[0]
}

func TestFormInputAndResults(t *testing.T) {
	f := &fakeService{}
	s := New(f)
	cfg := config.Default()
	cfg.StartupAnimation = false
	m, err := ui.New(cfg, store{}, "unused", s)
	if err != nil {
		t.Fatal(err)
	}
	m.Init()
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.Update(key(tea.KeyEnter))
	_, cmd := m.Update(key('4'))
	m.Update(cmd())
	m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	for _, r := range "q123.example.com" {
		m.Update(key(r))
	}
	if s.fields[0].Value() != "q123.example.com" {
		t.Fatal("shell captured target input")
	}
	m.Update(key(tea.KeyEnter))
	if s.focus != 1 || s.running {
		t.Fatal("first Enter should move to Ports")
	}
	m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	m.Update(tea.PasteMsg{Content: "80,443"})
	_, cmd = m.Update(key(tea.KeyEnter))
	if !s.running {
		t.Fatal("scan did not start")
	}
	m.Update(scan(t, cmd)())
	if s.running || s.report == nil || f.request.Ports != "80,443" {
		t.Fatal("results missing")
	}
	if !strings.Contains(ansi.Strip(s.View(ctx())), "80/tcp") {
		t.Fatal("port table missing")
	}
}
func TestCancelRetryAndMissingDependency(t *testing.T) {
	f := &fakeService{}
	s := New(f)
	c := ctx()
	_, cmd := s.Update(key(tea.KeyF5), c)
	run := scan(t, cmd)
	s.Update(key(tea.KeyEscape), c)
	s.Update(run(), c)
	if s.report != nil || s.running || !s.editing || f.ctx.Err() != context.Canceled {
		t.Fatal("cancel/stale result handling")
	}
	f.err = errors.New("Nmap not found")
	_, cmd = s.Update(key(tea.KeyF5), c)
	s.Update(scan(t, cmd)(), c)
	if !strings.Contains(s.err, "not found") || !s.editing {
		t.Fatal("error cannot be retried")
	}
	s.Update(availableMsg{err: errors.New("Install Nmap")}, c)
	if s.availability != "Install Nmap" {
		t.Fatal("dependency status hidden")
	}
	s.fields[1].Set("--script")
	if _, cmd = s.Update(key(tea.KeyF5), c); cmd != nil {
		t.Fatal("invalid ports launched scan")
	}
}
func TestResponsiveViews(t *testing.T) {
	s := New(&fakeService{})
	c := ctx()
	_, cmd := s.Update(key(tea.KeyF5), c)
	s.Update(scan(t, cmd)(), c)
	for _, size := range [][2]int{{32, 8}, {56, 12}, {96, 19}} {
		c.Width, c.Height = size[0], size[1]
		v := s.View(c)
		if lipgloss.Width(v) > c.Width || lipgloss.Height(v) > c.Height {
			t.Fatalf("overflow %v", size)
		}
		s.Update(key(tea.KeyEnd), c)
		if !strings.Contains(ansi.Strip(s.View(c)), "performed") {
			t.Fatal("bottom of results inaccessible")
		}
		s.Update(key(tea.KeyHome), c)
	}
}
