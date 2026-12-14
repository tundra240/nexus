package connectivityui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"tuiapp/internal/connectivity"
	"tuiapp/internal/ipintel"
	"tuiapp/internal/rdap"
	"tuiapp/internal/ui"
)

type eventMsg struct {
	id     uint64
	event  connectivity.Event
	closed bool
}
type Screen struct {
	fields  [3]ui.LineInput
	focus   int
	running bool
	id      uint64
	cancel  context.CancelFunc
	done    chan struct{}
	events  chan connectivity.Event
	probe   connectivity.Probe
	stats   connectivity.Stats
	logs    []string
	samples []rune
	status  string
	request connectivity.Request
	mu      sync.Mutex
	closed  bool
}

func New() *Screen {
	s := &Screen{probe: connectivity.Echo, status: "Ready — use a device you own or have permission to test."}
	s.fields[0].Set("127.0.0.1")
	s.fields[1].Set("1000")
	s.fields[2].Set("20")
	return s
}
func (*Screen) ID() string    { return "connectivity" }
func (*Screen) Title() string { return "Network Connectivity" }
func (*Screen) Init() tea.Cmd { return nil }
func (s *Screen) Close() {
	s.mu.Lock()
	s.closed = true
	if s.cancel != nil {
		s.cancel()
	}
	done := s.done
	s.mu.Unlock()
	if done != nil {
		<-done
	}
}
func (s *Screen) Footer() string {
	return "↑↓ select · Enter Start/Stop · F5 start · Esc stop · Tab screens"
}
func (s *Screen) CaptureKey(k tea.KeyPressMsg) bool {
	switch k.String() {
	case "tab", "shift+tab", "ctrl+c", "ctrl+s", "f1":
		return false
	}
	return true
}
func (s *Screen) wait() tea.Cmd {
	id, ch := s.id, s.events
	return func() tea.Msg { e, ok := <-ch; return eventMsg{id, e, !ok} }
}
func (s *Screen) start() tea.Cmd {
	if s.running {
		return nil
	}
	interval, err := strconv.Atoi(s.fields[1].Value())
	if err != nil {
		s.status = "Enter an interval in whole milliseconds."
		return nil
	}
	count, err := strconv.Atoi(s.fields[2].Value())
	if err != nil {
		s.status = "Enter a whole packet count."
		return nil
	}
	if interval < 1 || interval > 10000 {
		s.status = "Interval must be 250–10000 ms."
		return nil
	}
	r, err := connectivity.Validate(s.fields[0].Value(), time.Duration(interval)*time.Millisecond, count)
	if err != nil {
		s.status = err.Error()
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.done = make(chan struct{})
	s.events = make(chan connectivity.Event, 16)
	s.id++
	s.running = true
	s.focus = 3
	s.request = r
	s.stats = connectivity.Stats{}
	s.logs = nil
	s.samples = nil
	s.status = "Running"
	ch, done, probe := s.events, s.done, s.probe
	go func() {
		defer close(done)
		defer close(ch)
		defer cancel()
		connectivity.Run(ctx, r, probe, func(e connectivity.Event) {
			select {
			case ch <- e:
			case <-ctx.Done():
			}
		})
	}()
	return s.wait()
}
func (s *Screen) Update(msg tea.Msg, c ui.Context) (ui.Screen, tea.Cmd) {
	switch m := msg.(type) {
	case eventMsg:
		if m.id != s.id {
			return s, nil
		}
		if m.closed {
			s.running = false
			if s.status == "Stopping…" {
				s.status = "Stopped"
			}
			return s, nil
		}
		e := m.event
		if e.Done {
			s.status = "Complete"
		} else if e.Sending {
			s.stats.Sent++
			s.logs = append(s.logs, fmt.Sprintf("%s #%03d → echo request", e.At.Format("15:04:05.000"), e.Sequence))
		} else {
			s.stats.Add(e.Reply)
			label := fmt.Sprintf("← reply %d ms", e.Reply.RTT.Milliseconds())
			sample := '▁'
			if e.Reply.Err != nil {
				label = "× " + rdap.SafeText(e.Reply.Err.Error())
				sample = '×'
			} else {
				bars := []rune("▁▂▃▄▅▆▇█")
				sample = bars[min(7, int(e.Reply.RTT.Milliseconds()/25))]
			}
			s.samples = append(s.samples, sample)
			if len(s.samples) > 80 {
				s.samples = s.samples[1:]
			}
			s.logs = append(s.logs, fmt.Sprintf("%s #%03d %s", e.At.Format("15:04:05.000"), e.Sequence, label))
		}
		if len(s.logs) > 300 {
			s.logs = s.logs[len(s.logs)-300:]
		}
		return s, s.wait()
	case tea.PasteMsg:
		if !s.running && s.focus < 3 {
			s.fields[s.focus].Insert(m.Content)
		}
	case tea.KeyPressMsg:
		key := m.String()
		if s.running {
			if key == "esc" || key == "ctrl+x" || key == "enter" || key == " " {
				s.cancel()
				s.status = "Stopping…"
			}
			return s, nil
		}
		switch key {
		case "up":
			s.focus = (s.focus + 3) % 4
		case "down":
			s.focus = (s.focus + 1) % 4
		case "enter":
			if s.focus == 3 {
				return s, s.start()
			}
			s.focus++
		case "f5":
			return s, s.start()
		case " ":
			if s.focus == 3 {
				return s, s.start()
			}
			s.fields[s.focus].Update(m)
		default:
			if s.focus < 3 {
				s.fields[s.focus].Update(m)
			}
		}
	}
	return s, nil
}
func (s *Screen) View(c ui.Context) string {
	accent := lipgloss.NewStyle().Foreground(lipgloss.Color(c.Theme.Accent))
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color(c.Theme.Muted))
	rows := []string{accent.Bold(true).Render("NETWORK CONNECTIVITY / ICMP")}
	labels := []string{"IP", "Interval ms", "Packets"}
	for i, label := range labels {
		prefix := "  "
		if s.focus == i {
			prefix = "> "
		}
		rows = append(rows, fmt.Sprintf("%s%-11s %s", prefix, label, s.fields[i].View(max(1, c.Width-15), s.focus == i && !s.running)))
	}
	button := "[ Start ]"
	if s.running {
		button = "[ Stop ]"
	}
	rows = append(rows, accent.Render(button)+"  "+s.status)
	target := s.fields[0].Value()
	if s.running {
		target = s.request.Address.String()
	}
	if a, err := ipintel.Parse(target); err == nil {
		rows = append(rows, muted.Render(fmt.Sprintf("IPv%d · %s", ipintel.Classify(a).Version, ipintel.Classify(a).Label)))
	}
	st := s.stats
	rows = append(rows, fmt.Sprintf("Sent %d  Replies %d  Failed %d  Loss %.1f%%", st.Sent, st.Received, st.Failed, st.Loss()))
	rows = append(rows, fmt.Sprintf("RTT ms min/avg/max %.0f/%.1f/%.0f · σ %.1f", st.Min, st.Mean, st.Max, st.Deviation()))
	rows = append(rows, accent.Render(string(s.samples))+muted.Render("  RTT: ▁ 0–24ms · █ ≥175ms · × failed"))
	if c.Height < 12 && (s.running || s.stats.Sent > 0) {
		rows = []string{
			accent.Render("ICMP / " + s.status + "  " + button),
			target,
			fmt.Sprintf("Sent %d  Reply %d  Loss %.1f%%", st.Sent, st.Received, st.Loss()),
			fmt.Sprintf("RTT avg %.1f ms  max %.0f ms", st.Mean, st.Max),
			accent.Render(string(s.samples)),
		}
	}
	if c.Height >= 14 {
		if a, err := ipintel.Parse(target); err == nil {
			rows = append(rows, muted.Render("Wireshark: "+connectivity.Filter(a)))
		}
		rows = append(rows, muted.Render("Capture on your network adapter; loopback for 127.0.0.1 / ::1."))
	}
	available := max(0, c.Height-len(rows))
	if available > 0 {
		rows = append(rows, s.logs[max(0, len(s.logs)-available):]...)
	}
	return ui.Fit(strings.Join(rows, "\n"), c.Width, c.Height)
}
