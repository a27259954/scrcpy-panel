package options

import (
	"os"
	"reflect"
	"regexp"
	"testing"
)

// TestCatalogueCoversHelp fails when scrcpy has a flag the application neither
// exposes nor deliberately handles, and when an entry is not a real flag.
func TestCatalogueCoversHelp(t *testing.T) {
	help, err := os.ReadFile("testdata/help-5.2.txt")
	if err != nil {
		t.Fatal(err)
	}
	real := map[string]bool{}
	for _, f := range ParseHelp(string(help)) {
		real[f] = true
	}
	if len(real) < 100 {
		t.Fatalf("only %d flags parsed from help", len(real))
	}
	known := map[string]bool{}
	for _, o := range catalogue {
		if known[o.Key] {
			t.Errorf("duplicate option %q", o.Key)
		}
		known[o.Key] = true
		if !real[o.Key] && o.Key != "vd-size" && o.Key != "vd-dpi" {
			t.Errorf("%q is not a scrcpy flag", o.Key)
		}
	}
	for f := range real {
		if !known[f] && Handled[f] == "" {
			t.Errorf("--%s is not covered", f)
		}
	}
}

func TestCatalogueIsConsistent(t *testing.T) {
	keys := map[string]bool{}
	for _, o := range catalogue {
		keys[o.Key] = true
	}
	for _, o := range catalogue {
		if o.Kind == KindEnum && len(o.Values) == 0 && o.Lookup == "" {
			t.Errorf("%s: enum without values", o.Key)
		}
		if !contains(Sections, o.Section) {
			t.Errorf("%s: unknown section %q", o.Key, o.Section)
		}
		for _, k := range o.Excludes {
			if !keys[k] {
				t.Errorf("%s excludes unknown %q", o.Key, k)
			}
		}
		for _, c := range o.Needs {
			if !keys[c.Key] {
				t.Errorf("%s needs unknown %q", o.Key, c.Key)
			}
		}
		if o.Pattern != "" {
			re := regexp.MustCompile(o.Pattern)
			for _, v := range append(o.Values, o.Default) {
				if v != "" && !re.MatchString(v) {
					t.Errorf("%s: %q does not match its own pattern", o.Key, v)
				}
			}
		}
	}
}

func TestBuild(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want []string
	}{
		{"empty screen", Config{Mode: ModeScreen}, []string{}},
		{"camera", Config{Mode: ModeCamera, Values: map[string]string{
			"camera-id": "0", "camera-facing": "back", "camera-size": "1920x1080", "camera-ar": "16:9",
			"max-size": "1920", "camera-fps": "60", "video-bit-rate": "30M", "no-audio": "true",
			"audio-codec": "aac", "window-title": "Phone Cam", "turn-screen-off": "true",
		}}, []string{"--video-source=camera", "--camera-id=0", "--camera-size=1920x1080", "--camera-fps=60",
			"--video-bit-rate=30M", "--no-audio", "--window-title=Phone Cam"}},
		{"app", Config{Mode: ModeApp, Values: map[string]string{
			"vd-size": "1920x1080", "vd-dpi": "240", "start-app": "com.android.chrome",
		}}, []string{"--new-display=1920x1080/240", "--start-app=com.android.chrome"}},
		{"app with density only", Config{Mode: ModeApp, Values: map[string]string{"vd-dpi": "240"}}, []string{"--new-display=/240"}},
		{"otg ignores video", Config{Mode: ModeOTG, Values: map[string]string{
			"video-codec": "h265", "keyboard": "disabled",
		}}, []string{"--otg", "--keyboard=disabled"}},
		{"webcam", Config{Mode: ModeWebcam, Extra: "--fullscreen", Values: map[string]string{
			"camera-facing": "back", "camera-torch": "true", "video-bit-rate": "16M", "window-title": "x",
		}}, []string{"--camera-facing=back", "--camera-torch", "--video-bit-rate=16M"}},
		{"unmet need", Config{Mode: ModeScreen, Values: map[string]string{
			"record-format": "mkv", "audio-dup": "true", "audio-source": "mic",
		}}, []string{"--audio-source=mic"}},
		{"extra", Config{Mode: ModeScreen, Extra: `--new-flag="a b" -x`}, []string{"--new-flag=a b", "-x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Build(tt.cfg)
			if len(got.Problems) > 0 {
				t.Fatalf("problems: %v", got.Problems)
			}
			if !reflect.DeepEqual(got.Args, tt.want) {
				t.Errorf("got  %q\nwant %q", got.Args, tt.want)
			}
		})
	}
}

func TestBuildReportsProblems(t *testing.T) {
	got := Build(Config{Mode: ModeScreen, Extra: `"open`, Values: map[string]string{
		"video-bit-rate": "fast", "tunnel-port": "70000", "video-codec": "mpeg2",
	}})
	want := []Problem{{"video-bit-rate", "format"}, {"video-codec", "format"}, {"tunnel-port", "range"}, {"extra", "quotes"}}
	if !reflect.DeepEqual(got.Problems, want) {
		t.Errorf("got %v, want %v", got.Problems, want)
	}
}

func TestJoinQuotes(t *testing.T) {
	got := Join([]string{"--window-title=Phone Cam", `--record=C:\a b\x.mp4`, "--no-audio"})
	want := `"--window-title=Phone Cam" "--record=C:\a b\x.mp4" --no-audio`
	if got != want {
		t.Errorf("got %s", got)
	}
}

// TestOptionsAreTranslated checks the reference locale. TypeScript makes sure
// that the others have the same keys.
func TestOptionsAreTranslated(t *testing.T) {
	src, err := os.ReadFile("../../frontend/src/i18n/en.ts")
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range catalogue {
		if !regexp.MustCompile(`(?m)^    "` + o.Key + `": ["\[]`).Match(src) {
			t.Errorf("%s has no label", o.Key)
		}
	}
}
