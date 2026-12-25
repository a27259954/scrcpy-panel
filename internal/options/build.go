package options

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// Problem reports an option whose value cannot be used.
type Problem struct {
	Key  string `json:"key"`
	Code string `json:"code"` // "format", "range" or "quotes"
}

// Result is the outcome of Build.
type Result struct {
	Args     []string  `json:"args"`
	Problems []Problem `json:"problems"`
}

// Active reports whether o has an effect given c.
func Active(o Option, c Config) bool {
	if !contains(o.Modes, c.Mode) {
		return false
	}
	for _, key := range o.Excludes {
		if c.Values[key] != "" {
			return false
		}
	}
	for _, cond := range o.Needs {
		v := c.Values[cond.Key]
		if v == "" || (len(cond.Values) > 0 && !contains(cond.Values, v)) {
			return false
		}
	}
	return true
}

// Inactive returns the options of c's mode that other options disable.
func Inactive(c Config) []string {
	keys := []string{}
	for _, o := range All() {
		if contains(o.Modes, c.Mode) && !Active(o, c) {
			keys = append(keys, o.Key)
		}
	}
	return keys
}

// Build turns c into arguments for scrcpy, or for the webcam worker. Options that do not apply are skipped
// rather than rejected, so switching modes never invalidates a config.
func Build(c Config) Result {
	r := Result{Args: modeArgs(c), Problems: []Problem{}}
	for _, o := range All() {
		v := strings.TrimSpace(c.Values[o.Key])
		if v == "" || !Active(o, c) {
			continue
		}
		if code := check(o, v); code != "" {
			r.Problems = append(r.Problems, Problem{o.Key, code})
			continue
		}
		switch {
		case o.Key == "vd-size" || o.Key == "vd-dpi":
			// Part of --new-display, see modeArgs.
		case o.Kind == KindFlag:
			r.Args = append(r.Args, "--"+o.Key)
		default:
			r.Args = append(r.Args, "--"+o.Key+"="+v)
		}
	}
	if c.Mode == ModeWebcam {
		return r // there is no scrcpy to pass more to
	}
	extra, err := Split(c.Extra)
	if err != nil {
		r.Problems = append(r.Problems, Problem{"extra", "quotes"})
	}
	r.Args = append(r.Args, extra...)
	return r
}

func modeArgs(c Config) []string {
	switch c.Mode {
	case ModeCamera:
		return []string{"--video-source=camera"}
	case ModeOTG:
		return []string{"--otg"}
	case ModeApp:
		spec := strings.TrimSpace(c.Values["vd-size"])
		if dpi := strings.TrimSpace(c.Values["vd-dpi"]); dpi != "" {
			spec += "/" + dpi
		}
		if spec == "" {
			return []string{"--new-display"}
		}
		return []string{"--new-display=" + spec}
	}
	return []string{}
}

func check(o Option, v string) string {
	switch o.Kind {
	case KindNumber:
		n, err := strconv.Atoi(v)
		if err != nil {
			return "format"
		}
		if n < o.Min || (o.Max != 0 && n > o.Max) {
			return "range"
		}
	case KindEnum:
		if o.Lookup == "" && !contains(o.Values, v) {
			return "format"
		}
	case KindText:
		if o.Pattern != "" && !regexp.MustCompile(o.Pattern).MatchString(v) {
			return "format"
		}
	}
	return ""
}

var errQuotes = errors.New("unbalanced quotes")

// Split breaks a command line into arguments, honouring single and double
// quotes. Backslashes are literal because Windows paths contain them.
func Split(s string) ([]string, error) {
	var (
		out   []string
		cur   strings.Builder
		quote rune
		inArg bool
	)
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, inArg = r, true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if inArg {
				out = append(out, cur.String())
				cur.Reset()
				inArg = false
			}
		default:
			cur.WriteRune(r)
			inArg = true
		}
	}
	if quote != 0 {
		return nil, errQuotes
	}
	if inArg {
		out = append(out, cur.String())
	}
	return out, nil
}

// Join renders args as a command line that can be pasted into a terminal.
func Join(args []string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\"'&|<>^;()#$`@,") {
			a = `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
		}
		quoted[i] = a
	}
	return strings.Join(quoted, " ")
}

var helpFlag = regexp.MustCompile(`(?m)^ {4}(?:-[A-Za-z], )?--([a-z0-9][a-z0-9-]*)`)

// ParseHelp returns the flags listed by `scrcpy --help`, without dashes.
func ParseHelp(help string) []string {
	var flags []string
	for _, m := range helpFlag.FindAllStringSubmatch(help, -1) {
		flags = append(flags, m[1])
	}
	return flags
}
