package ui

import (
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// LineInput is a bounded single-line editor for native module query fields.
type LineInput struct {
	// MaxLength overrides the default 254-rune limit (for example, file paths).
	MaxLength int
	value     []rune
	caret     int
}

func (i *LineInput) Value() string    { return string(i.value) }
func (i *LineInput) Set(value string) { i.value = nil; i.caret = 0; i.Insert(value) }

// DeletePreviousWord removes the word before the caret, including intervening
// spaces or punctuation. Text to the right of the caret stays untouched.
func DeletePreviousWord(value []rune, caret int) ([]rune, int) {
	caret = min(max(0, caret), len(value))
	start := caret
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }
	for start > 0 && !word(value[start-1]) {
		start--
	}
	for start > 0 && word(value[start-1]) {
		start--
	}
	return append(value[:start], value[caret:]...), start
}
func (i *LineInput) Insert(value string) {
	for _, r := range value {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			continue
		}
		limit := i.MaxLength
		if limit <= 0 {
			limit = 254
		}
		if len(i.value) >= limit {
			break
		}
		i.value = append(i.value, 0)
		copy(i.value[i.caret+1:], i.value[i.caret:])
		i.value[i.caret] = r
		i.caret++
	}
}
func (i *LineInput) Update(k tea.KeyPressMsg) {
	switch k.String() {
	case "left":
		i.caret = max(0, i.caret-1)
	case "right":
		i.caret = min(len(i.value), i.caret+1)
	case "home", "ctrl+a":
		i.caret = 0
	case "end", "ctrl+e":
		i.caret = len(i.value)
	case "ctrl+u":
		i.Set("")
	case "ctrl+backspace", "ctrl+w", "ctrl+h":
		i.value, i.caret = DeletePreviousWord(i.value, i.caret)
	case "backspace":
		if i.caret > 0 {
			i.value = append(i.value[:i.caret-1], i.value[i.caret:]...)
			i.caret--
		}
	case "delete":
		if i.caret < len(i.value) {
			i.value = append(i.value[:i.caret], i.value[i.caret+1:]...)
		}
	default:
		if k.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			text := k.Text
			if text == "" && k.Code >= 32 && k.Code <= unicode.MaxRune {
				text = string(k.Code)
			}
			i.Insert(text)
		}
	}
}
func (i LineInput) View(width int, editing bool) string {
	value := string(i.value)
	if editing {
		start := i.caret
		for start > 0 && lipgloss.Width(string(i.value[start-1:i.caret])) < width-1 {
			start--
		}
		value = string(i.value[start:i.caret]) + "▏" + string(i.value[i.caret:])
	}
	return ansi.Truncate(value, max(1, width), "")
}
