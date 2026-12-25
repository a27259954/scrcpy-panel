// Package scrcpy finds or downloads scrcpy and reads device values through it.
package scrcpy

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"scrcpy-panel/internal/options"
	"scrcpy-panel/internal/proc"
)

// Install describes a usable scrcpy installation.
type Install struct {
	Path    string `json:"path"`
	ADB     string `json:"adb"`
	Version string `json:"version"`
	// Flags lists the options this version understands.
	Flags []string `json:"flags"`
}

var versionPattern = regexp.MustCompile(`(?m)^scrcpy (\S+)`)

// Find returns the installation to use. Explicit paths win over detection. The
// result has an empty Path if scrcpy was not found.
func Find(ctx context.Context, scrcpyPath, adbPath string) Install {
	in := Install{Flags: []string{}}
	candidates := []string{scrcpyPath}
	if scrcpyPath == "" {
		candidates = search()
	}
	for _, path := range candidates {
		version := versionPattern.FindStringSubmatch(output(ctx, path, "--version"))
		if version == nil {
			continue
		}
		in.Path, in.Version = path, version[1]
		in.Flags = append(in.Flags, options.ParseHelp(output(ctx, path, "--help"))...)
		break
	}
	in.ADB = findADB(in.Path, adbPath)
	return in
}

func output(ctx context.Context, path string, args ...string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, _ := proc.Command(ctx, path, args...).CombinedOutput()
	return strings.ReplaceAll(string(out), "\r\n", "\n")
}

// search lists the places package managers and archives put scrcpy in, followed
// by our own.
func search() []string {
	var found []string
	add := func(paths ...string) {
		for _, p := range paths {
			if real, err := filepath.EvalSymlinks(p); err == nil {
				p = real // the bundled adb sits next to the real file
			}
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				found = append(found, p)
			}
		}
	}
	name := exe("scrcpy")
	if self, err := os.Executable(); err == nil {
		dir := filepath.Dir(self)
		add(filepath.Join(dir, name))
		add(glob(dir, "scrcpy*", name)...)
	}
	if p, err := exec.LookPath("scrcpy"); err == nil {
		add(p)
	}
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		add(glob(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Packages", "Genymobile.scrcpy*", "scrcpy*", name)...)
		add(filepath.Join(home, "scoop", "apps", "scrcpy", "current", name))
		add(glob(os.Getenv("ProgramData"), "chocolatey", "lib", "scrcpy", "tools", "scrcpy*", name)...)
		add(glob(managedDir(), "scrcpy-*", name)...)
	} else {
		add("/opt/homebrew/bin/scrcpy", "/usr/local/bin/scrcpy", "/usr/bin/scrcpy", "/snap/bin/scrcpy")
	}
	return found
}

// findADB prefers the adb shipped with scrcpy: mixing versions makes the adb
// servers kill each other.
func findADB(scrcpyPath, explicit string) string {
	if explicit != "" {
		return explicit
	}
	if scrcpyPath != "" {
		bundled := filepath.Join(filepath.Dir(scrcpyPath), exe("adb"))
		if _, err := os.Stat(bundled); err == nil {
			return bundled
		}
	}
	if p, err := exec.LookPath("adb"); err == nil {
		return p
	}
	return ""
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// glob returns the matches newest version first.
func glob(parts ...string) []string {
	if parts[0] == "" {
		return nil
	}
	m, _ := filepath.Glob(filepath.Join(parts...))
	sort.Sort(sort.Reverse(sort.StringSlice(m)))
	return m
}
