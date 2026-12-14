package connectivityui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"context"
	"net/netip"
	"strings"
	"testing"
	"time"
	"tuiapp/internal/connectivity"
	"tuiapp/internal/theme"
	"tuiapp/internal/ui"
)

func TestLifecycle(t *testing.T) {
	s := New()
	defer s.Close()
	s.fields[2].Set("1")
	s.probe = func(context.Context, netip.Addr) connectivity.Reply {
		return connectivity.Reply{RTT: 12 * time.Millisecond}
	}
	cmd := s.start()
	if cmd == nil || !s.running {
		t.Fatal("did not start")
	}
	for cmd != nil {
		_, cmd = s.Update(cmd(), ui.Context{})
	}
	if s.running || s.stats.Sent != 1 || s.stats.Received != 1 || s.status != "Complete" {
		t.Fatalf("%+v", s)
	}
	_, cmd = s.Update(eventMsg{id: s.id - 1, event: connectivity.Event{Sending: true}}, ui.Context{})
	if cmd != nil || s.stats.Sent != 1 {
		t.Fatal("stale result")
	}
}
func TestStopAndClose(t *testing.T) {
	s := New()
	started := make(chan struct{})
	s.probe = func(ctx context.Context, _ netip.Addr) connectivity.Reply {
		close(started)
		<-ctx.Done()
		return connectivity.Reply{Err: ctx.Err()}
	}
	cmd := s.start()
	<-started
	s.Update(tea.KeyPressMsg{Code: tea.KeyEscape}, ui.Context{})
	for cmd != nil {
		_, cmd = s.Update(cmd(), ui.Context{})
	}
	if s.running || s.status != "Stopped" {
		t.Fatal("stop failed")
	}
	s.Close()
	if s.start() != nil {
		t.Fatal("started after close")
	}
}
func TestResponsiveView(t *testing.T) {
	s := New()
	p, _ := theme.Lookup("neon")
	for _, size := range [][2]int{{32, 6}, {56, 12}, {96, 20}, {156, 35}} {
		v := s.View(ui.Context{Width: size[0], Height: size[1], Theme: p})
		if lipgloss.Height(v) != size[1] {
			t.Fatal("height")
		}
		for _, line := range strings.Split(v, "\n") {
			if lipgloss.Width(line) != size[0] {
				t.Fatal("width")
			}
		}
	}
}
