// Package nmapui provides the native Nmap scan form and result viewer.
package nmapui

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tuiapp/internal/nmapscan"
	"tuiapp/internal/rdap"
	"tuiapp/internal/ui"
)

type Service interface {
	Available() (string, error)
	Scan(context.Context, nmapscan.Request) (nmapscan.Report, error)
}
type availableMsg struct {
	path string
	err  error
}
type resultMsg struct {
	id     uint64
	report nmapscan.Report
	err    error
}
type Screen struct {
	service           Service
	fields            [2]ui.LineInput
	focus             int
	editing, running  bool
	spinner           spinner.Model
	request           uint64
	cancel            context.CancelFunc
	report            *nmapscan.Report
	err, availability string
	scroll            int
	started           time.Time
}

func New(service Service) *Screen {
	s := &Screen{service: service, editing: true, spinner: spinner.New(spinner.WithSpinner(spinner.Dot)), availability: "Checking Nmap…"}
	s.fields[0].Set("127.0.0.1")
	s.fields[1].Set(nmapscan.DefaultPorts)
	return s
}
func (*Screen) ID() string    { return "nmap-scanner" }
func (*Screen) Title() string { return "Nmap Scanner" }
func (s *Screen) Init() tea.Cmd {
	service := s.service
	return func() tea.Msg { path, err := service.Available(); return availableMsg{path, err} }
}
func (s *Screen) Close() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}
func (s *Screen) Footer() string {
	if s.running {
		return "Esc cancel · Tab screens · F1 help"
	}
	if s.editing {
		return "↑↓ field · Enter next/scan · F5 scan"
	}
	return "Enter edit · ↑↓ scroll · Tab screens"
}
func (s *Screen) CaptureKey(k tea.KeyPressMsg) bool {
	switch k.String() {
	case "tab", "shift+tab", "ctrl+c", "ctrl+s", "f1":
		return false
	}
	if s.running {
		return k.String() == "esc" || k.String() == "ctrl+x"
	}
	if s.editing {
		return true
	}
	switch k.String() {
	case "enter", "r", "f5", "up", "down", "j", "k", "pgup", "pgdown", "home", "end":
		return true
	}
	return false
}
func (s *Screen) start() tea.Cmd {
	req, err := nmapscan.Validate(nmapscan.Request{Target: s.fields[0].Value(), Ports: s.fields[1].Value()})
	if err != nil {
		s.err = err.Error()
		s.report = nil
		s.scroll = 0
		return nil
	}
	s.Close()
	s.fields[0].Set(req.Target)
	s.fields[1].Set(req.Ports)
	s.request++
	id := s.request
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.started = time.Now()
	s.running, s.editing, s.err, s.report, s.scroll = true, false, "", nil, 0
	service := s.service
	return tea.Batch(func() tea.Msg {
		defer cancel()
		report, err := service.Scan(ctx, req)
		return resultMsg{id, report, err}
	}, s.spinner.Tick)
}
func (s *Screen) Update(msg tea.Msg, c ui.Context) (ui.Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case availableMsg:
		if msg.err != nil {
			s.availability = rdap.SafeText(msg.err.Error())
		} else {
			s.availability = "Nmap: " + msg.path
		}
		return s, nil
	case resultMsg:
		if msg.id != s.request {
			return s, nil
		}
		s.Close()
		s.running = false
		s.scroll = 0
		if msg.err != nil {
			s.err = rdap.SafeText(msg.err.Error())
			s.editing = true
		} else {
			s.err = ""
		}
		if msg.err == nil || len(msg.report.Hosts) > 0 {
			s.report = &msg.report
		}
		return s, nil
	case spinner.TickMsg:
		if s.running {
			var cmd tea.Cmd
			s.spinner, cmd = s.spinner.Update(msg)
			return s, cmd
		}
		return s, nil
	case tea.PasteMsg:
		if s.editing {
			s.fields[s.focus].Insert(msg.Content)
		}
		return s, nil
	case tea.KeyPressMsg:
		key := msg.String()
		if s.running {
			if key == "esc" || key == "ctrl+x" {
				s.Close()
				s.request++
				s.running = false
				s.editing = true
				s.err = "Scan cancelled. No complete result is available."
			}
			return s, nil
		}
		if key == "pgup" {
			s.scroll -= max(1, c.Height-7)
		} else if key == "pgdown" {
			s.scroll += max(1, c.Height-7)
		} else if key == "f5" {
			return s, s.start()
		} else if s.editing {
			switch key {
			case "up", "down":
				s.focus = 1 - s.focus
			case "enter":
				if s.focus == 0 {
					s.focus = 1
				} else {
					return s, s.start()
				}
			case "esc":
				s.editing = false
			default:
				s.fields[s.focus].Update(msg)
			}
		} else {
			switch key {
			case "enter", "r":
				s.editing = true
				s.scroll = 0
			case "up", "k":
				s.scroll--
			case "down", "j":
				s.scroll++
			case "home":
				s.scroll = 0
			case "end":
				s.scroll = len(s.lines(c))
			}
		}
	}
	s.scroll = min(max(0, s.scroll), max(0, len(s.lines(c))-max(1, c.Height-6)))
	return s, nil
}
func paint(colour, text string) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(colour)).Render(text)
}
func (s *Screen) lines(c ui.Context) []string {
	var raw []string
	if s.err != "" {
		raw = append(raw, "Error: "+s.err, "")
	}
	if s.running {
		raw = append(raw, "Connecting to the selected TCP ports…", "Esc stops the Nmap process. Switching screens keeps the scan running.")
	} else if s.report != nil {
		r := s.report
		raw = append(raw, fmt.Sprintf("Nmap %s · elapsed %s", r.Version, r.Elapsed.Round(time.Millisecond)), "Target: "+r.Request.Target, "Ports: "+r.Request.Ports, "")
		for _, host := range r.Hosts {
			raw = append(raw, "Host: "+strings.Join(host.Addresses, ", "))
			if host.TimedOut {
				raw = append(raw, "Host timed out — incomplete results")
			}
			if len(host.Ports) > 0 {
				raw = append(raw, fmt.Sprintf("%-9s %-14s %s", "PORT", "STATE", "SERVICE"))
			}
			for _, p := range host.Ports {
				service := p.Service
				if service == "" {
					service = "unknown"
				}
				raw = append(raw, fmt.Sprintf("%-9s %-14s %s", fmt.Sprintf("%d/tcp", p.Number), p.State, service))
			}
			for _, group := range host.OtherPorts {
				raw = append(raw, fmt.Sprintf("%d other TCP ports: %s", group.Count, group.State))
			}
			raw = append(raw, "")
		}
		raw = append(raw, r.Summary, "Service labels are port-name hints; version detection was not performed.")
		for _, note := range r.Notes {
			raw = append(raw, "Note: "+note)
		}
	} else {
		raw = append(raw, s.availability, "", "Enter one hostname, IPv4 or IPv6 address and a comma-separated port list or range (for example 22,80,443 or 8000-8100).", "", "Use on systems you own or have permission to test.", "", "TCP connect scan; host discovery is skipped. Host timeout: 120 seconds. Enter moves from Target to Ports, then starts the scan. F5 starts from either field.")
	}
	var lines []string
	for _, line := range raw {
		style := lipgloss.NewStyle().Width(max(1, c.Width))
		if strings.HasPrefix(line, "Error:") {
			style = style.Foreground(lipgloss.Color(c.Theme.Error))
		} else if strings.HasPrefix(line, "Host:") || strings.HasPrefix(line, "PORT ") {
			style = style.Foreground(lipgloss.Color(c.Theme.Accent)).Bold(true)
		}
		line = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
				return ' '
			}
			return r
		}, ansi.Strip(line))
		lines = append(lines, strings.Split(style.Render(line), "\n")...)
	}
	return lines
}
func (s *Screen) View(c ui.Context) string {
	lines := []string{paint(c.Theme.Primary, "NMAP / TCP PORT SCANNER")}
	for i, label := range []string{"Target", "Ports "} {
		prefix := "  "
		colour := c.Theme.Muted
		if s.editing && s.focus == i {
			prefix = "> "
			colour = c.Theme.Accent
		}
		lines = append(lines, paint(colour, prefix+label+" "+s.fields[i].View(max(1, c.Width-9), s.editing && s.focus == i)))
	}
	state := "Ready · TCP connect scan"
	if s.running {
		state = fmt.Sprintf("%s Scanning · elapsed %s", s.spinner.View(), time.Since(s.started).Round(time.Second))
	} else if s.err != "" {
		state = "Scan not completed · edit and retry"
	} else if s.report != nil {
		state = "Scan finished · scroll for results"
	}
	lines = append(lines, paint(c.Theme.Muted, ansi.Truncate(state, max(1, c.Width), "")), "")
	body := s.lines(c)
	visible := max(1, c.Height-6)
	offset := min(max(0, s.scroll), max(0, len(body)-visible))
	lines = append(lines, ui.Fit(strings.Join(body[offset:], "\n"), c.Width, visible), paint(c.Theme.Muted, ansi.Truncate(fmt.Sprintf("%d–%d / %d · PgUp/PgDn · F1 help", offset+1, min(offset+visible, len(body)), len(body)), max(1, c.Width), "")))
	return strings.Join(lines, "\n")
}
