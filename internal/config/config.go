// Package config owns versioned, validated TOML settings and filesystem storage.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
	"tuiapp/internal/theme"
)

type Config struct {
	Version          int    `toml:"version"`
	Theme            string `toml:"theme"`
	StartupAnimation bool   `toml:"startup_animation"`
	StartScreen      string `toml:"start_screen"`
	BackgroundColour string `toml:"background_colour"`
	BackgroundStyle  string `toml:"background_style"`
}

func Default() Config {
	return Config{Version: 1, Theme: "neon", StartupAnimation: true, StartScreen: "dashboard", BackgroundColour: "theme", BackgroundStyle: "solid"}
}

func (c Config) Validate() error {
	if c.Version != 1 {
		return fmt.Errorf("unsupported configuration version %d (expected 1)", c.Version)
	}
	if _, ok := theme.Lookup(c.Theme); !ok {
		return fmt.Errorf("unknown theme %q; use neon, dusk or ice", c.Theme)
	}
	if c.StartScreen == "" {
		return errors.New("start_screen must not be empty")
	}
	if !theme.ValidBackgroundColour(c.BackgroundColour) {
		return errors.New("background_colour must be theme or a #RRGGBB colour")
	}
	if !theme.ValidBackgroundStyle(c.BackgroundStyle) {
		return errors.New("background_style must be solid, gradient or terminal")
	}
	return nil
}

type Store struct{ Path string }

func DefaultPath() (string, error) {
	if path := os.Getenv("TUIAPP_CONFIG"); path != "" {
		return filepath.Abs(path)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tuiapp", "config.toml"), nil
}

// Load uses defaults for missing keys or a missing file, but never discards an
// invalid document. Unknown keys are rejected to catch typos and future schemas.
func (s Store) Load() (Config, error) {
	c := Default()
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read configuration %s: %w", s.Path, err)
	}
	meta, err := toml.Decode(string(data), &c)
	if err != nil {
		return Config{}, fmt.Errorf("parse configuration %s: %w", s.Path, err)
	}
	if keys := meta.Undecoded(); len(keys) > 0 {
		return Config{}, fmt.Errorf("configuration %s: unknown key %s", s.Path, keys[0])
	}
	if err := c.Validate(); err != nil {
		return Config{}, fmt.Errorf("configuration %s: %w", s.Path, err)
	}
	return c, nil
}

// Save writes and syncs a temporary sibling before replacing the destination.
// A failed write leaves the existing settings intact. No credentials are stored.
func (s Store) Save(c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	var data bytes.Buffer
	if err := toml.NewEncoder(&data).Encode(c); err != nil {
		return err
	}
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".config-*.toml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data.Bytes()); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), s.Path); err != nil {
		return fmt.Errorf("replace configuration: %w", err)
	}
	return nil
}
