package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Layout allocates terminal cells, not bytes. Screens receive the interior size.
type Layout struct {
	Width, Height, BodyWidth, BodyHeight int
	Compact, Tiny                        bool
	LargeTitle                           bool
}

func Measure(width, height int) Layout {
	width, height = max(0, width), max(0, height)
	l := Layout{Width: width, Height: height, Compact: width < 80 || height < 28, Tiny: width < 36 || height < 16}
	l.LargeTitle = width >= bannerWidth && height >= bannerHeight+16
	header := 2
	if l.LargeTitle {
		header = bannerHeight + 2
	}
	l.BodyWidth = max(0, width-4)
	l.BodyHeight = max(0, height-header-6)
	l.Compact = l.Compact || l.BodyHeight < 17
	return l
}

// Fit is the final boundary for every view, including tiny terminal windows.
func Fit(content string, width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	lines := strings.Split(content, "\n")
	lines = lines[:min(len(lines), height)]
	for i, line := range lines {
		line = ansi.Truncate(line, width, "")
		lines[i] = line + strings.Repeat(" ", max(0, width-lipgloss.Width(line)))
	}
	for len(lines) < height {
		lines = append(lines, strings.Repeat(" ", width))
	}
	return strings.Join(lines, "\n")
}
