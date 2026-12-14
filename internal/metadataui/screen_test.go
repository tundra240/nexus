package metadataui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"tuiapp/internal/metadata"
	"tuiapp/internal/theme"
	"tuiapp/internal/ui"
)

type fakeService struct{}

func (fakeService) Read(context.Context, string) (metadata.Report, error) {
	return metadata.Report{Tags: []metadata.Tag{{Group: "GPS", Name: "Latitude", Value: "51"}}}, nil
}
func TestBrowseFilterExportAndStaleResults(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "test.jpg")
	os.WriteFile(file, []byte("test"), 0600)
	s := New(fakeService{}, dir)
	defer s.Close()
	c := ui.Context{Width: 80, Height: 16}
	cmd := s.browse(dir)
	s.Update(cmd(), c)
	if len(s.entries) != 1 {
		t.Fatal(s.notice)
	}
	_, cmd = s.Update(tea.KeyPressMsg{Code: tea.KeyEnter}, c)
	if cmd == nil || !s.busy || s.input.Value() != file {
		t.Fatal("selection did not start")
	}
	// Deliver a completed service result just as Bubble Tea does after the batch.
	s.Update(resultMsg{s.request, metadata.Report{Tags: []metadata.Tag{{Group: "GPS", Name: "Latitude", Value: "51"}}}, nil}, c)
	s.Update(resultMsg{s.request - 1, metadata.Report{}, nil}, c)
	if s.report == nil || len(s.report.Tags) != 1 {
		t.Fatal("stale result applied")
	}
	s.Update(tea.KeyPressMsg{Code: '/', Text: "/"}, c)
	s.Update(tea.PasteMsg{Content: "gps"}, c)
	if s.filter.Value() != "gps" {
		t.Fatal("filter")
	}
	s.Update(tea.KeyPressMsg{Code: tea.KeyEnter}, c)
	_, cmd = s.Update(tea.KeyPressMsg{Code: 'e', Text: "e"}, c)
	if cmd == nil {
		t.Fatal("export not started")
	}
	s.Update(cmd(), c)
	if !strings.Contains(s.notice, "Saved") {
		t.Fatal(s.notice)
	}
}
func TestCancelAndEmptyBrowser(t *testing.T) {
	s := New(fakeService{}, t.TempDir())
	s.busy = true
	s.request = 2
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.Update(tea.KeyPressMsg{Code: tea.KeyEscape}, ui.Context{})
	if s.busy || ctx.Err() == nil || s.request != 3 {
		t.Fatal("cancel failed")
	}
	cmd := s.browse(t.TempDir())
	s.Update(cmd(), ui.Context{})
	if s.notice != "" || len(s.entries) != 0 {
		t.Fatal(s.notice)
	}
}
func TestResponsiveAndEndScroll(t *testing.T) {
	s := New(fakeService{}, t.TempDir())
	p, _ := theme.Lookup("neon")
	s.mode = "results"
	for i := 0; i < 50; i++ {
		if s.report == nil {
			s.report = &metadata.Report{}
		}
		s.report.Tags = append(s.report.Tags, metadata.Tag{Group: "XMP", Name: "Description", Value: strings.Repeat("long value ", 20)})
	}
	for _, size := range [][2]int{{32, 6}, {56, 12}, {96, 20}, {156, 35}} {
		c := ui.Context{Width: size[0], Height: size[1], Theme: p}
		v := s.View(c)
		if lipgloss.Height(v) != size[1] {
			t.Fatal("height")
		}
		for _, line := range strings.Split(v, "\n") {
			if lipgloss.Width(line) != size[0] {
				t.Fatal("width")
			}
		}
	}
	c := ui.Context{Width: 80, Height: 16}
	s.Update(tea.KeyPressMsg{Code: tea.KeyEnd}, c)
	last := s.scroll
	s.Update(tea.KeyPressMsg{Code: tea.KeyUp}, c)
	if s.scroll != last-1 {
		t.Fatal("end followed by up stuck")
	}
}
