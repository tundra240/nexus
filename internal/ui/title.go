package ui

import (
	_ "embed"
	"fmt"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Style 3 from asciiart.md with a purple-to-pink gradient and lilac highlights.
// Embedding preserves the artwork's spacing and bevels in a standalone binary.
//
//go:embed assets/title.ansi
var bannerArtwork string

var banner = colourTitle(bannerArtwork)

func colourTitle(art string) string {
	lines := strings.Split(ansi.Strip(art), "\n")
	width := lipgloss.Width(art)
	var out strings.Builder
	for y, line := range lines {
		for x, ch := range []rune(line) {
			if ch == ' ' {
				out.WriteRune(ch)
				continue
			}
			t := .72*float64(x)/float64(max(1, width-1)) + .28*float64(y)/float64(max(1, len(lines)-1))
			base := [3]float64{151 + 97*t, 65 + 14*t, 232 - 51*t}
			// A soft diagonal sheen adds pink highlights to the purple gradient.
			sheen := .65 * math.Exp(-math.Pow((float64(y)-3.5+.018*float64(x))/1.15, 2))
			light := [3]float64{255, 207, 245}
			for i := range base {
				base[i] += (light[i] - base[i]) * sheen
				if ch == '▓' || ch == '▒' || ch == '░' {
					base[i] *= .82
				}
			}
			fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm%c\x1b[0m", int(base[0]), int(base[1]), int(base[2]), ch)
		}
		if y < len(lines)-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

var bannerWidth = lipgloss.Width(banner)
var bannerHeight = lipgloss.Height(banner)

func startupTitle(c Context, width, height int) string {
	if width >= bannerWidth && height >= bannerHeight+6 {
		return banner
	}
	return heading(c, "NEXUS")
}
