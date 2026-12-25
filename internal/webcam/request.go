// Package webcam makes the phone's camera a camera of the computer.
//
// A worker process (Run) asks scrcpy's server on the phone for camera video,
// decodes it and hands the frames to a small component in native/. Windows
// loads that component into its camera service, which offers the video to every
// application. The component has to be registered once with administrator
// rights, see setup_windows.go.
package webcam

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// request is a parsed worker command line.
type request struct {
	serial string
	params []string // key=value pairs for the server
	fps    int
}

type translation func(value string) (string, error)

func same(v string) (string, error) { return v, nil }

// translations maps the scrcpy flags a webcam supports to what scrcpy sends to
// its server for them.
var translations = map[string]struct {
	key  string
	flag bool
	to   translation
}{
	"camera-id":                        {key: "camera_id", to: same},
	"camera-facing":                    {key: "camera_facing", to: same},
	"camera-size":                      {key: "camera_size", to: same},
	"camera-ar":                        {key: "camera_ar", to: same},
	"camera-fps":                       {key: "camera_fps", to: same},
	"camera-zoom":                      {key: "camera_zoom", to: same},
	"camera-torch":                     {key: "camera_torch=true", flag: true},
	"camera-high-speed":                {key: "camera_high_speed=true", flag: true},
	"video-bit-rate":                   {key: "video_bit_rate", to: bitRate},
	"max-size":                         {key: "max_size", to: same},
	"capture-orientation":              {key: "capture_orientation", to: same},
	"angle":                            {key: "angle", to: same},
	"crop":                             {key: "crop", to: same},
	"video-encoder":                    {key: "video_encoder", to: same},
	"video-codec-options":              {key: "video_codec_options", to: same},
	"min-size-alignment":               {key: "min_size_alignment", to: same},
	"verbosity":                        {key: "log_level", to: same},
	"no-downsize-on-error":             {key: "downsize_on_error=false", flag: true},
	"ignore-video-encoder-constraints": {key: "ignore_video_encoder_constraints=true", flag: true},
}

const defaultFPS = 30

func parse(args []string) (request, error) {
	r := request{fps: defaultFPS}
	sized := false
	for _, arg := range args {
		name, value, hasValue := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
		if name == "serial" && hasValue {
			r.serial = value
			continue
		}
		t, known := translations[name]
		if !known || !strings.HasPrefix(arg, "--") || hasValue == t.flag {
			return r, fmt.Errorf("unrecognized option '%s'", arg)
		}
		if t.flag {
			r.params = append(r.params, t.key)
			continue
		}
		v, err := t.to(value)
		if err != nil {
			return r, fmt.Errorf("Unsupported value: %s", arg)
		}
		r.params = append(r.params, t.key+"="+v)
		switch name {
		case "camera-size", "camera-ar", "max-size":
			sized = true
		case "camera-fps":
			if r.fps, err = strconv.Atoi(v); err != nil || r.fps < 1 || r.fps > 240 {
				return r, fmt.Errorf("Unsupported value: %s", arg)
			}
		}
	}
	if !sized {
		// What applications expect of a webcam, rather than the largest 4:3
		// picture the sensor can produce.
		r.params = append(r.params, "camera_ar=16:9", "max_size=1920")
	}
	return r, nil
}

// bitRate resolves scrcpy's K and M suffixes.
func bitRate(v string) (string, error) {
	factor := 1.0
	switch {
	case strings.HasSuffix(v, "K"), strings.HasSuffix(v, "k"):
		factor = 1e3
	case strings.HasSuffix(v, "M"), strings.HasSuffix(v, "m"):
		factor = 1e6
	}
	if factor != 1 {
		v = v[:len(v)-1]
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || n <= 0 || n*factor > 1<<31-1 {
		return "", errors.New("invalid bit rate")
	}
	return strconv.Itoa(int(n * factor)), nil
}
