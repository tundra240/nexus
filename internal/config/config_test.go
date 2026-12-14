package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMissingAndPartial(t *testing.T) {
	s := Store{filepath.Join(t.TempDir(), "config.toml")}
	got, err := s.Load()
	if err != nil || got != Default() {
		t.Fatalf("missing: %+v, %v", got, err)
	}
	if _, err := os.Stat(s.Path); !os.IsNotExist(err) {
		t.Fatal("load must not create a file")
	}
	if err := os.WriteFile(s.Path, []byte("# personal settings\ntheme = 'ice'\nstartup_animation = false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = s.Load()
	if err != nil || got.Theme != "ice" || got.StartupAnimation || got.StartScreen != "dashboard" {
		t.Fatalf("partial: %+v, %v", got, err)
	}
}

func TestRoundTripAndReplace(t *testing.T) {
	s := Store{filepath.Join(t.TempDir(), "nested", "config.toml")}
	c := Default()
	for _, id := range []string{"neon", "ice", "dusk"} {
		c.Theme, c.StartScreen, c.StartupAnimation = id, "settings", false
		c.BackgroundColour, c.BackgroundStyle = "#13243A", "gradient"
		if err := s.Save(c); err != nil {
			t.Fatal(err)
		}
		got, err := s.Load()
		if err != nil || got != c {
			t.Fatalf("round trip: %+v %v", got, err)
		}
	}
	files, err := filepath.Glob(filepath.Join(filepath.Dir(s.Path), ".config-*"))
	if err != nil || len(files) != 0 {
		t.Fatalf("temporary files remain: %v %v", files, err)
	}
}

func TestInvalidDocumentsPreserved(t *testing.T) {
	for _, input := range []string{"theme = [", "theme = 'missing'", "version = 2", "startup_animation = 'yes'", "start_screen = ''", "unknown = true", "theme = 'ice'\ntheme = 'dusk'"} {
		t.Run(input, func(t *testing.T) {
			s := Store{filepath.Join(t.TempDir(), "config.toml")}
			if err := os.WriteFile(s.Path, []byte(input), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Load(); err == nil {
				t.Fatal("expected validation failure")
			}
			data, err := os.ReadFile(s.Path)
			if err != nil || string(data) != input {
				t.Fatal("invalid source was changed")
			}
		})
	}
}

func TestFailedSavePreservesExistingFile(t *testing.T) {
	s := Store{filepath.Join(t.TempDir(), "config.toml")}
	if err := s.Save(Default()); err != nil {
		t.Fatal(err)
	}
	c := Default()
	c.Theme = "bad"
	if err := s.Save(c); err == nil {
		t.Fatal("invalid configuration saved")
	}
	got, err := s.Load()
	if err != nil || got != Default() {
		t.Fatal("existing settings lost")
	}
	// A regular file cannot be used as the parent directory.
	blocked := Store{filepath.Join(s.Path, "child.toml")}
	if err := blocked.Save(Default()); err == nil {
		t.Fatal("expected filesystem failure")
	}
	// Replacing a directory must fail and clean up the temporary sibling.
	dir := filepath.Join(t.TempDir(), "directory")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := (Store{dir}).Save(Default()); err == nil {
		t.Fatal("replaced directory")
	}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(dir), ".config-*"))
	if len(files) != 0 {
		t.Fatal("temporary file leaked")
	}
}

func TestPathOverride(t *testing.T) {
	t.Setenv("TUIAPP_CONFIG", filepath.Join(t.TempDir(), "custom.toml"))
	path, err := DefaultPath()
	if err != nil || !filepath.IsAbs(path) || !strings.HasSuffix(path, "custom.toml") {
		t.Fatalf("%q %v", path, err)
	}
}
