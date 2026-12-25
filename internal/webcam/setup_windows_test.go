package webcam

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// TestDiscard makes sure that a component in use does not keep its name, as
// Windows deletes it by name at the next restart.
func TestDiscard(t *testing.T) {
	if component() == nil {
		t.Skip("built without the component")
	}
	dir := t.TempDir()
	used, unused, kept := filepath.Join(dir, "camera-1.dll"), filepath.Join(dir, "camera-2.dll"), filepath.Join(dir, "camera-3.dll")
	for _, path := range []string{used, unused, kept} {
		if err := os.WriteFile(path, component(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	module, err := windows.LoadLibrary(used)
	if err != nil {
		t.Skip(err)
	}
	defer windows.FreeLibrary(module)

	discard(dir, kept)
	for path, want := range map[string]bool{used: false, unused: false, kept: true} {
		if _, err := os.Stat(path); (err == nil) != want {
			t.Errorf("%s exists: %t, want %t", filepath.Base(path), err == nil, want)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "camera-old-*.dll")); len(left) != 1 {
		t.Errorf("%d renamed files, want 1", len(left))
	}
}
