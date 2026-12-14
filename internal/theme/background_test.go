package theme

import "testing"

func TestBackgroundStyles(t *testing.T) {
	p, _ := Lookup("neon")
	if got := BackgroundAt(p, "theme", "solid", 4, 20); got != p.Background {
		t.Fatal(got)
	}
	if got := BackgroundAt(p, "#123456", "solid", 4, 20); got != "#123456" {
		t.Fatal(got)
	}
	if got := BackgroundAt(p, "theme", "terminal", 4, 20); got != "" {
		t.Fatal("terminal background must not be painted")
	}
	if got := BackgroundAt(p, "#808080", "gradient", 0, 20); got != "#808080" {
		t.Fatal(got)
	}
	if got := BackgroundAt(p, "#808080", "gradient", 19, 20); got != "#262626" {
		t.Fatal(got)
	}
	if got := BackgroundAt(p, "#808080", "gradient", 0, 1); got != "#808080" {
		t.Fatal("single-row gradient", got)
	}
	for _, value := range []string{"", "#abc", "123456", "#gg0000", "#1234567"} {
		if ValidBackgroundColour(value) {
			t.Fatalf("accepted invalid colour %q", value)
		}
	}
}
