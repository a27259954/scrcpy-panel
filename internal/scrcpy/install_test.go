package scrcpy

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func zipped(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, content := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(content))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func serve(t *testing.T, content []byte) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if content == nil {
			http.NotFound(w, r)
			return
		}
		w.Write(content)
	}))
	t.Cleanup(s.Close)
	return s.URL
}

func hashOf(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestInstall(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "scrcpy-test-v1.0")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	a := archive{platform: "test"}
	content := zipped(t, map[string]string{a.name() + "/": "", a.name() + "/scrcpy.exe": "program", a.name() + "/sub/adb.exe": "adb"})
	a.sha256 = hashOf(content)
	var done, total int64
	if err := a.install(context.Background(), serve(t, content), dir, func(d, n int64) { done, total = d, n }); err != nil {
		t.Fatal(err)
	}
	if done != int64(len(content)) || total != done {
		t.Errorf("progress ended at %d of %d, want %d", done, total, len(content))
	}
	for name, want := range map[string]string{"scrcpy.exe": "program", "sub/adb.exe": "adb"} {
		if got, err := os.ReadFile(filepath.Join(dir, a.name(), name)); string(got) != want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Errorf("left behind: %v", left)
	}
}

func TestInstallRejects(t *testing.T) {
	outside := zipped(t, map[string]string{"../evil.exe": "x"})
	good := zipped(t, map[string]string{"a": "x"})
	for name, tt := range map[string]struct {
		content []byte
		sha256  string
	}{
		"missing":      {nil, ""},
		"wrong hash":   {good, hashOf(outside)},
		"path escapes": {outside, hashOf(outside)},
	} {
		parent := t.TempDir()
		dir := filepath.Join(parent, "scrcpy")
		a := archive{platform: "test", sha256: tt.sha256}
		if a.install(context.Background(), serve(t, tt.content), dir, func(int64, int64) {}) == nil {
			t.Errorf("%s: no error", name)
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("%s: left behind %v", name, left)
		}
		if all, _ := os.ReadDir(parent); len(all) != 1 {
			t.Errorf("%s: wrote outside its folder", name)
		}
	}
}

func TestOutdated(t *testing.T) {
	if !CanDownload() {
		t.Skip("not downloaded on this system")
	}
	for path, want := range map[string]bool{
		"":                                       false,
		filepath.Join(t.TempDir(), "scrcpy.exe"): false,
		filepath.Join(managedDir(), "scrcpy-win64-v1.0", "scrcpy.exe"):                              true,
		filepath.Join(managedDir(), archives[runtime.GOOS+"/"+runtime.GOARCH].name(), "scrcpy.exe"): false,
	} {
		if got := (Install{Path: path}).Outdated(); got != want {
			t.Errorf("%s: %v", path, got)
		}
	}
}
