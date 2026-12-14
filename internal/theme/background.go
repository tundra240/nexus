package theme

import (
	"fmt"
	"strconv"
)

var backgroundColours = []string{"theme", "#000000", "#091426", "#24102B", "#202630"}
var backgroundNames = []string{"Theme default", "Black", "Midnight", "Plum", "Slate"}
var backgroundStyles = []string{"solid", "gradient", "terminal"}

func ValidBackgroundColour(value string) bool {
	if value == "theme" {
		return true
	}
	if len(value) != 7 || value[0] != '#' {
		return false
	}
	_, err := strconv.ParseUint(value[1:], 16, 24)
	return err == nil
}

func ValidBackgroundStyle(value string) bool {
	for _, style := range backgroundStyles {
		if style == value {
			return true
		}
	}
	return false
}

func cycle(values []string, value string, delta int) string {
	for i, v := range values {
		if v == value {
			return values[(i+delta%len(values)+len(values))%len(values)]
		}
	}
	return values[0]
}

func NextBackgroundColour(value string, delta int) string {
	return cycle(backgroundColours, value, delta)
}
func NextBackgroundStyle(value string, delta int) string {
	return cycle(backgroundStyles, value, delta)
}
func BackgroundName(value string) string {
	for i, v := range backgroundColours {
		if v == value {
			return backgroundNames[i]
		}
	}
	return value
}

// BackgroundAt returns no colour for the terminal's own background. Gradients
// shade toward black, keeping the existing light foreground text readable.
func BackgroundAt(p Palette, colour, style string, row, height int) string {
	if style == "terminal" {
		return ""
	}
	if colour == "theme" {
		colour = p.Background
	}
	if style != "gradient" {
		return colour
	}
	n, _ := strconv.ParseUint(colour[1:], 16, 24)
	factor := 1.0 - 0.7*float64(min(max(row, 0), max(height-1, 0)))/float64(max(height-1, 1))
	return fmt.Sprintf("#%02X%02X%02X", int(float64((n>>16)&255)*factor), int(float64((n>>8)&255)*factor), int(float64(n&255)*factor))
}
