package scrcpy

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// The version Download fetches. When changing it, take the hashes from the
// SHA256SUMS.txt of the release, and update the help file in
// internal/options/testdata.
const managedVersion = "5.2"

type archive struct {
	platform string
	sha256   string
}

// archives are the official builds that contain everything scrcpy needs,
// including adb. Other systems get scrcpy from their package manager.
var archives = map[string]archive{
	"windows/amd64": {"win64", "f5f70ed1f7fa09577f1b6d79743623bfd52f325c5e4d3c37eec6771d8234e0fa"},
	"windows/arm64": {"winarm64", "c29af4472dc33d1258188de00f576f8237b654a14e32593b04552bfa3b6c97d4"},
}

const (
	releaseURL   = "https://github.com/Genymobile/scrcpy/releases/download/v"
	maxDownload  = 100 << 20
	maxUnpacked  = 400 << 20
	stallTimeout = 30 * time.Second
)

var errStalled = errors.New("the connection stalled")

// name is both the archive's name without its extension and its only folder.
func (a archive) name() string { return "scrcpy-" + a.platform + "-v" + managedVersion }

// managedDir holds the copies of scrcpy this application downloaded.
func managedDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "scrcpy-panel")
}

// CanDownload reports whether there is a build for this system.
func CanDownload() bool {
	_, ok := archives[runtime.GOOS+"/"+runtime.GOARCH]
	return ok && managedDir() != ""
}

// Outdated reports whether in was downloaded by an older version of this
// application.
func (in Install) Outdated() bool {
	a := archives[runtime.GOOS+"/"+runtime.GOARCH]
	dir := managedDir()
	rel, err := filepath.Rel(dir, in.Path)
	return in.Path != "" && dir != "" && err == nil && filepath.IsLocal(rel) && filepath.Dir(rel) != a.name()
}

// Download fetches scrcpy into a folder of this application, where Find finds
// it. progress receives the bytes received so far and in total.
func Download(ctx context.Context, progress func(done, total int64)) error {
	a, ok := archives[runtime.GOOS+"/"+runtime.GOARCH]
	dir := managedDir()
	if !ok || dir == "" {
		return errors.ErrUnsupported
	}
	return a.install(ctx, releaseURL+managedVersion+"/"+a.name()+".zip", dir, progress)
}

func (a archive) install(ctx context.Context, url, dir string, progress func(done, total int64)) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Unpack next to the destination and rename, so that an interruption
	// cannot leave half an installation.
	work, err := os.MkdirTemp(dir, "download-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	file := filepath.Join(work, "scrcpy.zip")
	sum, err := fetch(ctx, url, file, progress)
	if err != nil {
		return err
	}
	if sum != a.sha256 {
		return fmt.Errorf("the downloaded file is damaged (SHA-256 %s)", sum)
	}
	if err := unpack(file, work); err != nil {
		return err
	}
	target := filepath.Join(dir, a.name())
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(work, a.name()), target); err != nil {
		return err
	}
	// Best effort: files of an older version may still be running.
	for _, old := range glob(dir, "scrcpy-*") {
		if old != target {
			os.RemoveAll(old)
		}
	}
	return nil
}

func fetch(ctx context.Context, url, path string, progress func(done, total int64)) (sum string, err error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	watchdog := time.AfterFunc(stallTimeout, func() { cancel(errStalled) })
	defer watchdog.Stop()
	defer func() {
		if cause := context.Cause(ctx); err != nil && cause != nil {
			err = cause
		}
	}()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", errors.New(res.Status)
	}
	out, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer out.Close()

	hash := sha256.New()
	buf := make([]byte, 64<<10)
	var done int64
	for {
		n, readErr := res.Body.Read(buf)
		if done += int64(n); done > maxDownload {
			return "", errors.New("the download is larger than expected")
		}
		hash.Write(buf[:n])
		if _, err := out.Write(buf[:n]); err != nil {
			return "", err
		}
		if n > 0 {
			watchdog.Reset(stallTimeout)
			progress(done, res.ContentLength)
		}
		if readErr == io.EOF {
			return hex.EncodeToString(hash.Sum(nil)), out.Close()
		}
		if readErr != nil {
			return "", readErr
		}
	}
}

func unpack(file, dir string) error {
	r, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer r.Close()
	var total uint64
	for _, f := range r.File {
		name := filepath.FromSlash(f.Name)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("unexpected file %q in the archive", f.Name)
		}
		if total += f.UncompressedSize64; total > maxUnpacked {
			return errors.New("the archive is larger than expected")
		}
		path := filepath.Join(dir, name)
		if strings.HasSuffix(f.Name, "/") {
			err = os.MkdirAll(path, 0o755)
		} else if f.Mode().IsRegular() {
			err = unpackFile(f, path)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func unpackFile(f *zip.File, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	// The reader fails if the content is longer than declared.
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}
