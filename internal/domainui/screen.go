// Package domainui adapts the RDAP client to the application's screen contract.
package domainui

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"tuiapp/internal/rdap"
	"tuiapp/internal/ui"
)

type LookupService interface {
	Lookup(context.Context, string) (rdap.Result, error)
}
type resultMsg struct {
	id     uint64
	result rdap.Result
	err    error
}

type Screen struct {
	client           LookupService
	input            []rune
	caret            int
	editing, loading bool
	spinner          spinner.Model
	cancel           context.CancelFunc
	request          uint64
	result           *rdap.Result
	err              string
	scroll           int
}

func New(client LookupService) *Screen {
	return &Screen{client: client, editing: true, spinner: spinner.New(spinner.WithSpinner(spinner.Dot))}
}
func (*Screen) ID() string    { return "domain-intelligence" }
func (*Screen) Title() string { return "Domain Intelligence" }
func (*Screen) Init() tea.Cmd { return nil }
func (s *Screen) Close() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}
func (s *Screen) Footer() string {
	if s.loading {
		return "Esc cancel · Tab screens · F1 help"
	}
	if s.editing {
		return "Enter lookup · Esc done · Tab screens"
	}
	return "Enter edit · ↑↓ scroll · F1 help"
}
func (s *Screen) CaptureKey(k tea.KeyPressMsg) bool {
	switch k.String() {
	case "tab", "shift+tab", "f1", "ctrl+c", "ctrl+s":
		return false
	}
	if s.editing {
		return true
	}
	if s.loading {
		return k.String() == "esc" || k.String() == "ctrl+x"
	}
	switch k.String() {
	case "enter", "/", "r", "up", "down", "j", "k", "pgup", "pgdown", "home", "end":
		return true
	}
	return false
}

func (s *Screen) insert(text string) {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return -1
		}
		return r
	}, text)
	chars := []rune(text)
	chars = chars[:min(len(chars), max(0, 254-len(s.input)))]
	next := make([]rune, 0, len(s.input)+len(chars))
	next = append(next, s.input[:s.caret]...)
	next = append(next, chars...)
	next = append(next, s.input[s.caret:]...)
	s.input = next
	s.caret += len(chars)
}
func (s *Screen) start() tea.Cmd {
	domain, err := rdap.Normalize(string(s.input))
	if err != nil {
		s.err = err.Error()
		s.result = nil
		return nil
	}
	s.Close()
	s.input = []rune(domain)
	s.caret = len(s.input)
	s.request++
	id := s.request
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.loading, s.editing, s.err, s.result, s.scroll = true, false, "", nil, 0
	client := s.client
	lookup := func() tea.Msg {
		defer cancel()
		result, err := client.Lookup(ctx, domain)
		return resultMsg{id, result, err}
	}
	return tea.Batch(lookup, s.spinner.Tick)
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
			var timeout net.Error
			if errors.Is(msg.err, context.DeadlineExceeded) || (errors.As(msg.err, &timeout) && timeout.Timeout()) {
				s.err = "The RDAP request timed out. Check your connection and try again."
			}
			s.editing = true
		} else {
			s.result = &msg.result
			s.err = ""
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
			s.insert(msg.Content)
		}
		return s, nil
	case tea.KeyPressMsg:
		k := msg.String()
		if s.loading {
			if k == "esc" || k == "ctrl+x" {
				s.Close()
				s.request++
				s.loading = false
				s.editing = true
				s.err = "Lookup cancelled."
			}
			return s, nil
		}
		if s.editing {
			switch k {
			case "enter":
				return s, s.start()
			case "esc":
				s.editing = false
			case "left":
				s.caret = max(0, s.caret-1)
			case "right":
				s.caret = min(len(s.input), s.caret+1)
			case "home", "ctrl+a":
				s.caret = 0
			case "end", "ctrl+e":
				s.caret = len(s.input)
			case "ctrl+u":
				s.input = nil
				s.caret = 0
			case "ctrl+backspace", "ctrl+w", "ctrl+h":
				s.input, s.caret = ui.DeletePreviousWord(s.input, s.caret)
			case "backspace":
				if s.caret > 0 {
					s.input = append(s.input[:s.caret-1], s.input[s.caret:]...)
					s.caret--
				}
			case "delete":
				if s.caret < len(s.input) {
					s.input = append(s.input[:s.caret], s.input[s.caret+1:]...)
				}
			default:
				if msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
					text := msg.Text
					if text == "" && msg.Code >= 32 && msg.Code <= unicode.MaxRune {
						text = string(msg.Code)
					}
					s.insert(text)
				}
			}
			return s, nil
		}
		switch k {
		case "enter", "/", "r":
			s.editing = true
			s.scroll = 0
		case "down", "j":
			s.scroll++
		case "up", "k":
			s.scroll--
		case "pgdown":
			s.scroll += max(1, c.Height-6)
		case "pgup":
			s.scroll -= max(1, c.Height-6)
		case "home":
			s.scroll = 0
		case "end":
			s.scroll = len(s.resultLines(c))
		}
	}
	s.scroll = min(max(0, s.scroll), max(0, len(s.resultLines(c))-max(1, c.Height-5)))
	return s, nil
}

func paint(colour, text string) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(colour)).Render(text)
}
func (s *Screen) inputView(c ui.Context) string {
	width := max(1, c.Width-3)
	value := string(s.input)
	if s.editing {
		// Keep the caret visible even when the domain exceeds the input width.
		start := s.caret
		for start > 0 && lipgloss.Width(string(s.input[start-1:s.caret])) < width-1 {
			start--
		}
		value = string(s.input[start:s.caret]) + "▏" + string(s.input[s.caret:])
	} else if value == "" {
		value = "example.com"
	}
	return paint(c.Theme.Accent, "> "+ansi.Truncate(value, width, ""))
}
func (s *Screen) View(c ui.Context) string {
	header := paint(c.Theme.Primary, "DOMAIN INTELLIGENCE") + "\n" + s.inputView(c) + "\n"
	state := "Enter a domain · Enter to look up"
	if s.loading {
		state = s.spinner.View() + " Querying public registration data…"
	} else if s.result != nil {
		state = "Public RDAP record · Enter edit · ↑↓ scroll"
	}
	if s.err != "" {
		state = "Lookup not completed · edit and retry"
	}
	header += paint(c.Theme.Muted, ansi.Truncate(state, max(1, c.Width), "")) + "\n\n"
	lines := s.resultLines(c)
	visible := max(1, c.Height-5)
	offset := min(max(0, s.scroll), max(0, len(lines)-visible))
	footer := "Tab screens · F1 help · Ctrl+C quit"
	if len(lines) > visible {
		footer = fmt.Sprintf("%d–%d / %d lines · PgUp/PgDn", offset+1, min(offset+visible, len(lines)), len(lines))
	}
	return header + ui.Fit(strings.Join(lines[offset:], "\n"), c.Width, visible) + "\n" + paint(c.Theme.Muted, ansi.Truncate(footer, max(1, c.Width), ""))
}
func (s *Screen) resultLines(c ui.Context) []string {
	wrap := func(text string) string { return lipgloss.NewStyle().Width(max(1, c.Width)).Render(text) }
	if s.err != "" {
		return strings.Split(paint(c.Theme.Error, wrap(s.err)), "\n")
	}
	if s.result == nil {
		text := "Discover registrar, dates, status, nameservers and DNSSEC from the public RDAP record.\n\nEnter a domain such as example.com (no URL or path). International domains: use xn-- form.\n\nLookups go to IANA and the registry's RDAP service. Results stay in memory."
		if s.loading {
			text = "Discovering the authoritative registry and retrieving its record.\n\nEsc cancels the lookup. You can switch screens while it runs."
		}
		return strings.Split(wrap(text), "\n")
	}
	r := s.result
	var lines []string
	section := func(title string) { lines = append(lines, "", paint(c.Theme.Primary, title)) }
	field := func(label, value string) {
		if value == "" {
			value = "Not published"
		}
		lines = append(lines, strings.Split(wrap(label+": "+value), "\n")...)
	}
	field("Domain", r.Domain)
	if r.UnicodeName != "" && r.UnicodeName != r.Domain {
		field("Unicode", r.UnicodeName)
	}
	field("Handle", r.Handle)
	field("Registrar", r.Registrar)
	field("IANA registrar ID", r.RegistrarID)
	section("LIFECYCLE")
	if len(r.Events) == 0 {
		field("Dates", "")
	}
	for _, e := range r.Events {
		field(e.Action, e.Date)
	}
	section("STATUS & DNS")
	field("Status", strings.Join(r.Status, ", "))
	field("DNSSEC", r.DNSSEC)
	if len(r.Nameservers) == 0 {
		field("Nameservers", "")
	}
	for _, ns := range r.Nameservers {
		field("Nameserver", ns)
	}
	section("PUBLISHED CONTACTS")
	count := 0
	for _, contact := range r.Contacts {
		if contact.Name == "" && contact.Organization == "" && contact.Email == "" {
			continue
		}
		count++
		field("Role", strings.Join(contact.Roles, ", "))
		if contact.Name != "" {
			field("Name", contact.Name)
		}
		if contact.Organization != "" {
			field("Organization", contact.Organization)
		}
		if contact.Email != "" {
			field("Email", contact.Email)
		}
	}
	if count == 0 {
		lines = append(lines, strings.Split(wrap("No contact details published in this response. They may be redacted or unavailable."), "\n")...)
	}
	if len(r.Notices) > 0 {
		section("NOTICES")
		for _, n := range r.Notices {
			field(n.Title, strings.Join(n.Description, " "))
		}
	}
	section("SOURCE")
	field("RDAP", r.Source)
	field("Retrieved (UTC)", r.Retrieved.Format("2006-01-02 15:04:05"))
	return lines
}
