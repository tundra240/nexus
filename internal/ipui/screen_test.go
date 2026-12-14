package ipui

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tuiapp/internal/config"
	"tuiapp/internal/ipintel"
	"tuiapp/internal/theme"
	"tuiapp/internal/ui"
)

type fakeClient struct {
	ctx   context.Context
	input string
	err   error
}

func (f *fakeClient) Lookup(ctx context.Context, input string) (ipintel.Report, error) {
	f.ctx = ctx
	f.input = input
	a, _ := ipintel.Parse(input)
	return ipintel.Report{SchemaVersion: 1, IP: input, Classification: ipintel.Classify(a), Retrieved: time.Now().UTC()}, f.err
}

type store struct{}

func (store) Save(config.Config) error { return nil }
func key(code rune) tea.KeyPressMsg    { return tea.KeyPressMsg{Code: code} }
func ctx() ui.Context {
	p, _ := theme.Lookup("neon")
	return ui.Context{Width: 60, Height: 16, Theme: p, Config: config.Default()}
}
func lookup(t *testing.T, cmd tea.Cmd) tea.Cmd {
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

func TestTypingThroughShellAndExport(t *testing.T) {
	f := &fakeClient{}
	s := New(f, t.TempDir())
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
	for _, r := range "2001:db8::1" {
		m.Update(key(r))
	}
	if s.input.Value() != "2001:db8::1" {
		t.Fatal("digit shortcuts captured IP")
	}
	_, cmd := m.Update(key(tea.KeyEnter))
	m.Update(lookup(t, cmd)())
	if s.report == nil || s.loading || s.editing {
		t.Fatal("result state")
	}
	_, cmd = m.Update(key('e'))
	if cmd == nil || !s.exporting {
		t.Fatal("export command missing")
	}
	msg := cmd().(exportMsg)
	m.Update(msg)
	if msg.err != nil || s.exporting {
		t.Fatalf("export: %v", msg.err)
	}
	if _, err = os.Stat(msg.path); err != nil {
		t.Fatal(err)
	}
	_, cmd = m.Update(key('t'))
	msg = cmd().(exportMsg)
	m.Update(msg)
	data, err := os.ReadFile(msg.path)
	if err != nil || !strings.Contains(string(data), "Documentation") {
		t.Fatal("text export missing classification")
	}
	m.Update(key(tea.KeyEnter))
	m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	m.Update(tea.PasteMsg{Content: "1.1.1.1"})
	if s.input.Value() != "1.1.1.1" {
		t.Fatal("paste failed")
	}
	m.Update(key(tea.KeyTab))
	m.Update(tea.PasteMsg{Content: "leak"})
	if s.input.Value() != "1.1.1.1" {
		t.Fatal("inactive paste")
	}
}
func TestCancelValidationRetryAndExportFailure(t *testing.T) {
	f := &fakeClient{}
	s := New(f, t.TempDir())
	c := ctx()
	s.input.Set("bad")
	if _, cmd := s.Update(key(tea.KeyEnter), c); cmd != nil || s.err == "" {
		t.Fatal("invalid input queried")
	}
	s.input.Set("1.1.1.1")
	_, cmd := s.Update(key(tea.KeyEnter), c)
	run := lookup(t, cmd)
	s.Update(key(tea.KeyEscape), c)
	s.Update(run(), c)
	if s.report != nil || s.loading || s.err != "Lookup cancelled." || f.ctx.Err() != context.Canceled {
		t.Fatal("cancelled result applied")
	}
	f.err = errors.New("offline")
	_, cmd = s.Update(key(tea.KeyEnter), c)
	s.Update(lookup(t, cmd)(), c)
	if !s.editing || s.err != "offline" {
		t.Fatal("error not retryable")
	}
	f.err = nil
	_, cmd = s.Update(key(tea.KeyEnter), c)
	s.Update(lookup(t, cmd)(), c)
	file, err := os.CreateTemp(t.TempDir(), "blocked")
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	s.reportDir = file.Name()
	_, cmd = s.Update(key('e'), c)
	s.Update(cmd(), c)
	if !strings.Contains(s.notice, "Export failed") || s.report == nil {
		t.Fatal("export failure lost report")
	}
}
func TestResponsiveReport(t *testing.T) {
	s := New(&fakeClient{}, t.TempDir())
	a, _ := ipintel.Parse("1.1.1.1")
	s.report = &ipintel.Report{IP: a.String(), Classification: ipintel.Classify(a), Warnings: []string{strings.Repeat("Source unavailable ", 20)}, Retrieved: time.Now()}
	s.editing = false
	for _, size := range [][2]int{{32, 8}, {56, 12}, {96, 19}} {
		c := ctx()
		c.Width, c.Height = size[0], size[1]
		v := s.View(c)
		if lipgloss.Width(v) > c.Width || lipgloss.Height(v) > c.Height {
			t.Fatalf("overflow at %v", size)
		}
		s.Update(key(tea.KeyEnd), c)
		if !strings.Contains(strings.Join(strings.Fields(ansi.Strip(s.View(c))), ""), "2026-12-05") {
			t.Fatalf("report bottom inaccessible at %v: %s", size, ansi.Strip(s.View(c)))
		}
		s.Update(key(tea.KeyHome), c)
	}
}
