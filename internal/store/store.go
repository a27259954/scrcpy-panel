// Package store persists settings and presets as one JSON file.
package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"scrcpy-panel/internal/options"
)

type Settings struct {
	Language   string `json:"language"` // BCP 47 tag, empty until chosen
	Theme      string `json:"theme"`    // "light" or "dark", empty until chosen
	ScrcpyPath string `json:"scrcpyPath"`
	ADBPath    string `json:"adbPath"`
	StopOnExit bool   `json:"stopOnExit"`
}

type Preset struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Config options.Config `json:"config"`
}

// Data is the content of the file.
type Data struct {
	Settings Settings `json:"settings"`
	// Presets is nil on first run, so that defaults can be offered once.
	Presets []Preset       `json:"presets"`
	Draft   options.Config `json:"draft"` // the form as it was left
}

// Store is safe for concurrent use.
type Store struct {
	path string
	mu   sync.Mutex
	data Data
}

// DefaultPath is the per-user location of the file.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "scrcpy-panel", "config.json"), nil
}

// Open loads the file at path. A damaged file is kept aside as ".bak" and
// replaced by defaults.
func Open(path string) (*Store, error) {
	s := &Store{path: path, data: Data{Draft: options.Config{Mode: options.ModeScreen, Values: map[string]string{}}}}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	data := s.data
	if json.Unmarshal(raw, &data) != nil {
		return s, os.Rename(path, path+".bak")
	}
	if data.Draft.Values == nil {
		data.Draft.Values = map[string]string{}
	}
	s.data = data
	return s, nil
}

func (s *Store) Data() Data {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data
}

// Update applies change and writes the file.
func (s *Store) Update(change func(*Data)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(&s.data)
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	// Write and rename, so that a crash cannot leave half a file.
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
