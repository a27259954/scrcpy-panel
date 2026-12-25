package scrcpy

import (
	"context"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"scrcpy-panel/internal/proc"
)

type Camera struct {
	ID        string   `json:"id"`
	Facing    string   `json:"facing"`
	Size      string   `json:"size"` // sensor size
	FPS       []int    `json:"fps"`
	MinZoom   float64  `json:"minZoom"`
	MaxZoom   float64  `json:"maxZoom"`
	Sizes     []string `json:"sizes"`
	HighSpeed []Speed  `json:"highSpeed"`
}

// Speed is a size usable with --camera-high-speed.
type Speed struct {
	Size string `json:"size"`
	FPS  []int  `json:"fps"`
}

type App struct {
	Name    string `json:"name"`
	Package string `json:"package"`
	System  bool   `json:"system"`
}

type Display struct {
	ID   string `json:"id"`
	Info string `json:"info"`
}

type Encoder struct {
	Codec    string `json:"codec"`
	Name     string `json:"name"`
	Hardware bool   `json:"hardware"`
}

type Encoders struct {
	Video []Encoder `json:"video"`
	Audio []Encoder `json:"audio"`
}

var (
	cameraPattern  = regexp.MustCompile(`^--camera-id=(\S+)\s+\(([a-z]+), (\d+x\d+)(.*)\)`)
	fpsPattern     = regexp.MustCompile(`fps=[{\[]([\d, ]+)[}\]]`)
	zoomPattern    = regexp.MustCompile(`zoom-range=\[([\d.]+), ([\d.]+)\]`)
	sizePattern    = regexp.MustCompile(`^- (\d+x\d+)`)
	displayPattern = regexp.MustCompile(`^--display-id=(\d+)\s+\((.*)\)`)
	encoderPattern = regexp.MustCompile(`^--(video|audio)-codec=(\S+) --(?:video|audio)-encoder=(\S+)\s*(.*)`)
	packagePattern = regexp.MustCompile(`^([*-]) (.*?)\s+([A-Za-z][\w]*(?:\.\w+)+)$`)
)

// List runs one of scrcpy's --list-… commands.
func (in Install) List(ctx context.Context, serial, flag string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := proc.Command(ctx, in.Path, "--serial="+serial, flag)
	cmd.Env = in.Env()
	out, err := cmd.CombinedOutput()
	text := strings.ReplaceAll(string(out), "\r\n", "\n")
	if err != nil {
		if line := firstError(text); line != "" {
			err = errors.New(line)
		}
		return "", err
	}
	return text, nil
}

// Env makes scrcpy use the same adb as the application.
func (in Install) Env() []string {
	env := os.Environ()
	if in.ADB != "" {
		env = append(env, "ADB="+in.ADB)
	}
	return env
}

func firstError(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if _, msg, ok := strings.Cut(line, "ERROR: "); ok {
			return strings.TrimSpace(msg)
		}
	}
	return ""
}

func ParseCameras(out string) []Camera {
	cameras := []Camera{}
	highSpeed := false
	seen := map[string]bool{}
	for _, line := range lines(out) {
		if m := cameraPattern.FindStringSubmatch(line); m != nil {
			c := Camera{ID: m[1], Facing: m[2], Size: m[3], FPS: []int{}, Sizes: []string{}, HighSpeed: []Speed{}}
			if f := fpsPattern.FindStringSubmatch(m[4]); f != nil {
				c.FPS = ints(f[1])
			}
			if z := zoomPattern.FindStringSubmatch(m[4]); z != nil {
				c.MinZoom, _ = strconv.ParseFloat(z[1], 64)
				c.MaxZoom, _ = strconv.ParseFloat(z[2], 64)
			}
			cameras = append(cameras, c)
			highSpeed, seen = false, map[string]bool{}
			continue
		}
		if strings.HasPrefix(line, "High speed") {
			highSpeed = true
			continue
		}
		m := sizePattern.FindStringSubmatch(line)
		if m == nil || len(cameras) == 0 {
			continue
		}
		c := &cameras[len(cameras)-1]
		if highSpeed {
			s := Speed{Size: m[1], FPS: []int{}}
			if f := fpsPattern.FindStringSubmatch(line); f != nil {
				s.FPS = ints(f[1])
			}
			c.HighSpeed = append(c.HighSpeed, s)
		} else if !seen[m[1]] { // some devices repeat sizes
			seen[m[1]] = true
			c.Sizes = append(c.Sizes, m[1])
		}
	}
	return cameras
}

func ParseApps(out string) []App {
	apps := []App{}
	for _, line := range lines(out) {
		if m := packagePattern.FindStringSubmatch(line); m != nil {
			apps = append(apps, App{Name: m[2], Package: m[3], System: m[1] == "*"})
		}
	}
	return apps
}

func ParseDisplays(out string) []Display {
	displays := []Display{}
	for _, line := range lines(out) {
		if m := displayPattern.FindStringSubmatch(line); m != nil {
			displays = append(displays, Display{ID: m[1], Info: m[2]})
		}
	}
	return displays
}

func ParseEncoders(out string) Encoders {
	e := Encoders{Video: []Encoder{}, Audio: []Encoder{}}
	for _, line := range lines(out) {
		m := encoderPattern.FindStringSubmatch(line)
		if m == nil || strings.Contains(m[4], "alias for") {
			continue
		}
		enc := Encoder{Codec: m[2], Name: m[3], Hardware: strings.Contains(m[4], "(hw)")}
		if m[1] == "video" {
			e.Video = append(e.Video, enc)
		} else {
			e.Audio = append(e.Audio, enc)
		}
	}
	return e
}

func lines(s string) []string {
	out := strings.Split(s, "\n")
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return out
}

func ints(s string) []int {
	out := []int{}
	for _, f := range strings.Split(s, ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(f)); err == nil {
			out = append(out, n)
		}
	}
	return out
}
