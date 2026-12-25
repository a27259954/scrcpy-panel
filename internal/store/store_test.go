package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Data().Presets != nil {
		t.Error("first run must have nil presets")
	}
	if err := s.Update(func(d *Data) {
		d.Settings.Language = "ja"
		d.Presets = []Preset{}
	}); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if d := s.Data(); d.Settings.Language != "ja" || d.Presets == nil {
		t.Errorf("got %+v", d)
	}
}

func TestDamagedFileIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(path, []byte("{"), 0o600)
	if _, err := Open(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Error(err)
	}
}
