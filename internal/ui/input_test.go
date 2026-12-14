package ui

import (
	tea "charm.land/bubbletea/v2"
	"testing"
)

func TestDeletePreviousWord(t *testing.T) {
	for _, tc := range []struct {
		input    string
		caret    int
		want     string
		position int
	}{
		{"", 0, "", 0}, {"hello world", 0, "hello world", 0}, {"hello world", 11, "hello ", 6},
		{"hello world   ", 14, "hello ", 6}, {"example.com", 11, "example.", 8},
		{"192.168.1.1", 11, "192.168.1.", 10}, {"80,443", 6, "80,", 3},
		{"hello world", 5, " world", 0}, {"你好 世界", 5, "你好 ", 3}, {"...", 3, "", 0},
	} {
		got, position := DeletePreviousWord([]rune(tc.input), tc.caret)
		if string(got) != tc.want || position != tc.position {
			t.Fatalf("%q at %d: got %q at %d", tc.input, tc.caret, string(got), position)
		}
	}
}

func TestWordDeletionKeys(t *testing.T) {
	for _, code := range []rune{tea.KeyBackspace, 'w', 'h'} {
		var input LineInput
		input.Set("example.com")
		input.Update(tea.KeyPressMsg{Code: code, Mod: tea.ModCtrl})
		if input.Value() != "example." {
			t.Fatalf("key %v: %q", code, input.Value())
		}
	}
	var input LineInput
	input.Set("abc")
	input.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	if input.Value() != "ab" {
		t.Fatal("ordinary Backspace changed behaviour")
	}
}
