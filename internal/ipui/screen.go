// Package ipui presents OSINT-02 as a native screen in the application shell.
package ipui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tuiapp/internal/ipintel"
	"tuiapp/internal/rdap"
	"tuiapp/internal/ui"
)

type LookupService interface {
	Lookup(context.Context, string) (ipintel.Report, error)
}
type resultMsg struct {
	id     uint64
	report ipintel.Report
	err    error
}
type exportMsg struct {
	ip, path string
	err      error
}
type Screen struct {
	client                      LookupService
	input                       ui.LineInput
	editing, loading, exporting bool
	spinner                     spinner.Model
	request                     uint64
	cancel                      context.CancelFunc
	report                      *ipintel.Report
	err, notice, reportDir      string
	scroll                      int
}

func New(client LookupService, reportDir string) *Screen {
	return &Screen{client: client, editing: true, reportDir: reportDir, spinner: spinner.New(spinner.WithSpinner(spinner.Dot))}
}
func (*Screen) ID() string    { return "ip-intelligence" }
func (*Screen) Title() string { return "IP Intelligence" }
func (*Screen) Init() tea.Cmd { return nil }
func (s *Screen) Close() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}
func (s *Screen) Footer() string {
	if s.loading {
		return "Esc cancel · Tab screens"
	}
	if s.editing {
		return "Enter lookup · Esc done · Tab screens"
	}
	return "Enter edit · e JSON · t text · ↑↓ scroll"
}
func (s *Screen) CaptureKey(k tea.KeyPressMsg) bool {
	switch k.String() {
	case "tab", "shift+tab", "ctrl+c", "ctrl+s", "f1":
		return false
	}
	if s.editing {
		return true
	}
	if s.loading {
		return k.String() == "esc" || k.String() == "ctrl+x"
	}
	switch k.String() {
	case "enter", "r", "/", "e", "t", "up", "down", "j", "k", "pgup", "pgdown", "home", "end":
		return true
	}
	return false
}
func (s *Screen) start() tea.Cmd {
	a, err := ipintel.Parse(s.input.Value())
	if err != nil {
		s.err = err.Error()
		s.report = nil
		s.scroll = 0
		return nil
	}
	s.Close()
	s.input.Set(a.String())
	s.request++
	id := s.request
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.editing, s.loading, s.err, s.notice, s.report, s.scroll = false, true, "", "", nil, 0
	client := s.client
	input := a.String()
	return tea.Batch(func() tea.Msg { defer cancel(); r, err := client.Lookup(ctx, input); return resultMsg{id, r, err} }, s.spinner.Tick)
}
func (s *Screen) export(format string) tea.Cmd {
	if s.report == nil || s.exporting {
		return nil
	}
	s.exporting = true
	s.notice = "Exporting report…"
	s.scroll = 0
	r, dir := *s.report, s.reportDir
	return func() tea.Msg { path, err := ipintel.Export(r, dir, format); return exportMsg{r.IP, path, err} }
}
func (s *Screen) Update(msg tea.Msg, c ui.Context) (ui.Screen, tea.Cmd) {
	switch msg := msg.(type) {
	case resultMsg:
		if msg.id != s.request {
			return s, nil
		}
		s.Close()
		s.loading = false
		s.scroll = 0
		if msg.err != nil {
			s.err = rdap.SafeText(msg.err.Error())
			s.editing = true
		} else {
			s.report = &msg.report
			s.err = ""
		}
		return s, nil
	case exportMsg:
		s.exporting = false
		s.scroll = 0
		if msg.err != nil {
			s.notice = "Export failed: " + rdap.SafeText(msg.err.Error())
		} else {
			s.notice = "Exported " + msg.ip + " to " + msg.path
		}
		return s, nil
	case spinner.TickMsg:
		if s.loading {
			var cmd tea.Cmd
			s.spinner, cmd = s.spinner.Update(msg)
			return s, cmd
		}
		return s, nil
	case tea.PasteMsg:
		if s.editing {
			s.input.Insert(msg.Content)
		}
		return s, nil
	case tea.KeyPressMsg:
		key := msg.String()
		if s.loading {
			if key == "esc" || key == "ctrl+x" {
				s.Close()
				s.request++
				s.loading = false
				s.editing = true
				s.err = "Lookup cancelled."
			}
			return s, nil
		}
		if key == "pgdown" {
			s.scroll += max(1, c.Height-6)
		} else if key == "pgup" {
			s.scroll -= max(1, c.Height-6)
		} else if s.editing {
			switch key {
			case "enter":
				return s, s.start()
			case "esc":
				s.editing = false
			default:
				s.input.Update(msg)
			}
		} else {
			switch key {
			case "enter", "r", "/":
				s.editing = true
				s.scroll = 0
			case "e":
				return s, s.export("json")
			case "t":
				return s, s.export("txt")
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
	s.scroll = min(max(0, s.scroll), max(0, len(s.lines(c))-max(1, c.Height-5)))
	return s, nil
}
func paint(colour, text string) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(colour)).Render(text)
}
func (s *Screen) lines(c ui.Context) []string {
	var raw []string
	if s.notice != "" {
		raw = append(raw, s.notice, "")
	}
	switch {
	case s.err != "":
		raw = append(raw, s.err)
	case s.loading:
		raw = append(raw, "Retrieving registry, routing and configured reputation data…", "Esc cancels. Switching screens keeps the lookup running.")
	case s.report != nil:
		raw = append(raw, s.report.Lines()...)
	default:
		raw = append(raw, "Enter an IPv4 or IPv6 address, for example 1.1.1.1 or 2606:4700:4700::1111.", "", "Public queries use IANA/RIR RDAP and RIPEstat. AbuseIPDB is used only when NEXUS_ABUSEIPDB_KEY is configured.", "", "Private and reserved addresses are classified locally. No active scanning is performed.", "", "After lookup: e exports JSON; t exports text.")
	}
	var lines []string
	for _, line := range raw {
		line = rdap.SafeText(line)
		style := lipgloss.NewStyle().Width(max(1, c.Width))
		if strings.HasPrefix(line, "# ") {
			line = strings.TrimPrefix(line, "# ")
			style = style.Foreground(lipgloss.Color(c.Theme.Primary)).Bold(true)
		}
		lines = append(lines, strings.Split(style.Render(line), "\n")...)
	}
	return lines
}
func (s *Screen) View(c ui.Context) string {
	header := paint(c.Theme.Primary, "OSINT-02 / IP INTELLIGENCE") + "\n" + paint(c.Theme.Accent, "> "+s.input.View(max(1, c.Width-3), s.editing)) + "\n"
	state := "Enter an IP address · Enter to look up"
	if s.loading {
		state = s.spinner.View() + " Looking up network information…"
	} else if s.err != "" {
		state = "Lookup not completed · edit and retry"
	} else if s.report != nil {
		state = "Report ready · e JSON · t text"
		if len(s.report.Warnings) > 0 {
			state = "Partial/local report · see lookup notes"
		}
	}
	header += paint(c.Theme.Muted, ansi.Truncate(state, max(1, c.Width), "")) + "\n\n"
	lines := s.lines(c)
	visible := max(1, c.Height-5)
	offset := min(max(0, s.scroll), max(0, len(lines)-visible))
	footer := fmt.Sprintf("%d–%d / %d · PgUp/PgDn · F1 help", offset+1, min(offset+visible, len(lines)), len(lines))
	return header + ui.Fit(strings.Join(lines[offset:], "\n"), c.Width, visible) + "\n" + paint(c.Theme.Muted, ansi.Truncate(footer, max(1, c.Width), ""))
}
