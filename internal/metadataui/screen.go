package metadataui

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"tuiapp/internal/metadata"
	"tuiapp/internal/rdap"
	"tuiapp/internal/ui"
)

type Service interface {
	Read(context.Context, string) (metadata.Report, error)
}
type resultMsg struct {
	id     uint64
	report metadata.Report
	err    error
}
type exportMsg struct {
	path string
	err  error
}
type directoryMsg struct {
	id      uint64
	path    string
	entries []os.DirEntry
	err     error
}
type Screen struct {
	service           Service
	input, filter     ui.LineInput
	mode              string
	busy, exporting   bool
	request           uint64
	cancel            context.CancelFunc
	report            *metadata.Report
	notice, reportDir string
	scroll            int
	spinner           spinner.Model
	directory         string
	entries           []os.DirEntry
	selected          int
	browseID          uint64
}

func New(service Service, reportDir string) *Screen {
	return &Screen{service: service, reportDir: reportDir, mode: "path", input: ui.LineInput{MaxLength: 4096}, spinner: spinner.New(spinner.WithSpinner(spinner.Dot))}
}
func (*Screen) ID() string    { return "metadata-intelligence" }
func (*Screen) Title() string { return "Metadata Intelligence" }
func (*Screen) Init() tea.Cmd { return nil }
func (s *Screen) Close() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}
func (s *Screen) Footer() string {
	if s.busy {
		return "Esc cancel · Tab screens"
	}
	switch s.mode {
	case "browse":
		return "↑↓ select · Enter open · Backspace parent · Esc close"
	case "path":
		return "Enter inspect · F2 browse · Esc results · Tab screens"
	case "filter":
		return "Type to filter · Enter done · Esc clear"
	}
	return "Enter file · / filter · e JSON · t text · ↑↓ scroll · F2 browse"
}
func (s *Screen) CaptureKey(k tea.KeyPressMsg) bool {
	switch k.String() {
	case "tab", "shift+tab", "ctrl+c", "ctrl+s", "f1":
		return false
	}
	if s.busy {
		return k.String() == "esc"
	}
	if s.mode != "results" {
		return true
	}
	switch k.String() {
	case "enter", "/", "e", "t", "up", "down", "pgup", "pgdown", "home", "end", "f2", "f5":
		return true
	}
	return false
}
func (s *Screen) start() tea.Cmd {
	path, err := metadata.Validate(s.input.Value())
	if err != nil {
		s.notice = err.Error()
		return nil
	}
	s.Close()
	s.request++
	id := s.request
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.busy = true
	s.notice = ""
	s.report = nil
	s.scroll = 0
	s.filter.Set("")
	service := s.service
	return tea.Batch(func() tea.Msg { defer cancel(); r, err := service.Read(ctx, path); return resultMsg{id, r, err} }, s.spinner.Tick)
}
func (s *Screen) browse(path string) tea.Cmd {
	s.mode = "browse"
	s.browseID++
	id := s.browseID
	s.entries = nil
	s.selected = 0
	s.notice = "Loading directory…"
	return func() tea.Msg {
		file, err := os.Open(path)
		if err != nil {
			return directoryMsg{id, path, nil, err}
		}
		defer file.Close()
		entries, err := file.ReadDir(2001)
		if len(entries) > 2000 {
			return directoryMsg{id, path, nil, fmt.Errorf("Directory contains more than 2000 entries; paste a file path instead")}
		}
		if len(entries) > 0 || err == io.EOF {
			err = nil
		}
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].IsDir() != entries[j].IsDir() {
				return entries[i].IsDir()
			}
			return strings.ToLower(entries[i].Name()) < strings.ToLower(entries[j].Name())
		})
		return directoryMsg{id, path, entries, err}
	}
}
func (s *Screen) Update(msg tea.Msg, c ui.Context) (ui.Screen, tea.Cmd) {
	switch m := msg.(type) {
	case resultMsg:
		if m.id != s.request {
			return s, nil
		}
		s.Close()
		s.busy = false
		if m.err != nil {
			s.notice = rdap.SafeText(m.err.Error())
			s.mode = "path"
		} else {
			s.report = &m.report
			s.mode = "results"
			s.notice = fmt.Sprintf("%d tags · Metadata can be edited or stripped.", len(m.report.Tags))
		}
		return s, nil
	case exportMsg:
		s.exporting = false
		if m.err != nil {
			s.notice = rdap.SafeText(m.err.Error())
		} else {
			s.notice = "Saved " + m.path
		}
		return s, nil
	case directoryMsg:
		if s.mode == "browse" && m.id == s.browseID {
			s.directory = m.path
			s.entries = m.entries
			s.notice = ""
			if m.err != nil {
				s.notice = rdap.SafeText(m.err.Error())
			}
		}
		return s, nil
	case spinner.TickMsg:
		if s.busy {
			var cmd tea.Cmd
			s.spinner, cmd = s.spinner.Update(m)
			return s, cmd
		}
		return s, nil
	case tea.PasteMsg:
		if !s.busy {
			if s.mode == "path" {
				s.input.Insert(m.Content)
			} else if s.mode == "filter" {
				s.filter.Insert(m.Content)
				s.scroll = 0
			}
		}
		return s, nil
	case tea.KeyPressMsg:
		key := m.String()
		if s.busy {
			if key == "esc" {
				s.Close()
				s.request++
				s.busy = false
				s.notice = "Inspection cancelled."
			}
			return s, nil
		}
		if key == "f2" {
			dir := s.directory
			if dir == "" {
				dir, _ = os.Getwd()
			}
			return s, s.browse(dir)
		}
		if s.mode == "browse" {
			switch key {
			case "esc":
				s.mode = "path"
				s.browseID++
			case "up":
				s.selected = max(0, s.selected-1)
			case "down":
				s.selected = min(max(0, len(s.entries)-1), s.selected+1)
			case "pgup":
				s.selected = max(0, s.selected-max(1, c.Height-4))
			case "pgdown":
				s.selected = min(max(0, len(s.entries)-1), s.selected+max(1, c.Height-4))
			case "backspace", "left":
				if s.directory != "" {
					return s, s.browse(filepath.Dir(s.directory))
				}
			case "enter":
				if len(s.entries) > 0 {
					entry := s.entries[s.selected]
					path := filepath.Join(s.directory, entry.Name())
					if entry.IsDir() {
						return s, s.browse(path)
					}
					s.input.Set(path)
					s.mode = "path"
					return s, s.start()
				}
			}
			return s, nil
		}
		if s.mode == "path" {
			switch key {
			case "enter", "f5":
				return s, s.start()
			case "esc":
				s.mode = "results"
			default:
				s.input.Update(m)
			}
			return s, nil
		}
		if s.mode == "filter" {
			switch key {
			case "enter":
				s.mode = "results"
			case "esc":
				s.filter.Set("")
				s.mode = "results"
			default:
				s.filter.Update(m)
			}
			s.scroll = 0
			return s, nil
		}
		switch key {
		case "enter":
			s.mode = "path"
		case "f5":
			return s, s.start()
		case "/":
			s.mode = "filter"
		case "up":
			s.scroll = max(0, s.scroll-1)
		case "down":
			s.scroll++
		case "pgup":
			s.scroll = max(0, s.scroll-max(1, c.Height-5))
		case "pgdown":
			s.scroll += max(1, c.Height-5)
		case "home":
			s.scroll = 0
		case "end":
			if s.report != nil {
				s.scroll = len(s.resultLines(c.Width))
			}
		case "e", "t":
			if s.report != nil && !s.exporting {
				r, dir := *s.report, s.reportDir
				format := "json"
				if key == "t" {
					format = "txt"
				}
				s.exporting = true
				s.notice = "Exporting…"
				return s, func() tea.Msg { path, err := metadata.Export(r, dir, format); return exportMsg{path, err} }
			}
		}
	}
	if s.report != nil {
		s.scroll = min(s.scroll, max(0, len(s.resultLines(c.Width))-max(0, c.Height-4)))
	}
	return s, nil
}

func (s *Screen) resultLines(width int) []string {
	lines := s.report.Lines(s.filter.Value())
	if len(s.report.Warnings) > 0 {
		lines = append([]string{"Warnings: " + strings.Join(s.report.Warnings, "; ")}, lines...)
	}
	var wrapped []string
	for _, line := range lines {
		wrapped = append(wrapped, strings.Split(lipgloss.NewStyle().Width(max(1, width)).Render(line), "\n")...)
	}
	return wrapped
}
func (s *Screen) View(c ui.Context) string {
	accent := lipgloss.NewStyle().Foreground(lipgloss.Color(c.Theme.Accent))
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color(c.Theme.Muted))
	rows := []string{accent.Bold(true).Render("METADATA INTELLIGENCE / EXIFTOOL")}
	if s.mode == "browse" {
		rows = append(rows, rdap.SafeText(s.directory), rdap.SafeText(s.notice))
		height := max(1, c.Height-len(rows))
		start := max(0, s.selected-height+1)
		for i := start; i < len(s.entries) && i < start+height; i++ {
			name := rdap.SafeText(s.entries[i].Name())
			if s.entries[i].IsDir() {
				name += "/"
			}
			if i == s.selected {
				name = accent.Render("> " + name)
			} else {
				name = "  " + name
			}
			rows = append(rows, name)
		}
	} else {
		rows = append(rows, "File: "+s.input.View(max(1, c.Width-6), s.mode == "path" && !s.busy))
		if s.busy {
			rows = append(rows, s.spinner.View()+" Reading metadata… (30s maximum)")
		} else {
			rows = append(rows, muted.Render(rdap.SafeText(s.notice)))
		}
		if s.report != nil {
			rows = append(rows, "Filter: "+s.filter.View(max(1, c.Width-8), s.mode == "filter"))
			lines := s.resultLines(c.Width)
			height := max(0, c.Height-len(rows))
			offset := min(s.scroll, max(0, len(lines)-height))
			for _, line := range lines[offset:min(len(lines), offset+height)] {
				if strings.HasPrefix(line, "[") {
					line = accent.Render(line)
				}
				rows = append(rows, line)
			}
		} else if !s.busy {
			rows = append(rows, "Paste a file path or press F2 to browse.", "Read-only · local processing · originals preserved.")
		}
	}
	return ui.Fit(strings.Join(rows, "\n"), c.Width, c.Height)
}
