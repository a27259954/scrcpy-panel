package scrcpy

import (
	"reflect"
	"testing"
)

func TestParseCameras(t *testing.T) {
	got := ParseCameras(`[server] INFO: Device: [X] Y (Android 16)
[server] List of cameras:
    --camera-id=0    (back, 4096x3072, fps={15, 24, 30, 60}, zoom-range=[0.7, 10])
        - 3840x2160
        - 1920x1080
        - 1920x1080
      High speed capture (--camera-high-speed):
        - 1280x720 (fps={120, 240})
    --camera-id=1    (front, 3264x2448, fps=[15, 30])
        - 1280x720
`)
	want := []Camera{
		{ID: "0", Facing: "back", Size: "4096x3072", FPS: []int{15, 24, 30, 60}, MinZoom: 0.7, MaxZoom: 10,
			Sizes: []string{"3840x2160", "1920x1080"}, HighSpeed: []Speed{{"1280x720", []int{120, 240}}}},
		{ID: "1", Facing: "front", Size: "3264x2448", FPS: []int{15, 30}, Sizes: []string{"1280x720"}, HighSpeed: []Speed{}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestParseApps(t *testing.T) {
	got := ParseApps(`[server] List of apps:
 * Android System Angle           com.android.angle
 - 相機 Pro                       org.example.camera_pro
 - A name longer than the column width of scrcpy org.example.long
`)
	want := []App{
		{"Android System Angle", "com.android.angle", true},
		{"相機 Pro", "org.example.camera_pro", false},
		{"A name longer than the column width of scrcpy", "org.example.long", false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestParseDisplays(t *testing.T) {
	got := ParseDisplays("[server] List of displays:\n    --display-id=0    (1200x2608 480dpi, internal, \"Main (x)\")\n    --display-id=2    (1920x1080)\n")
	want := []Display{{"0", `1200x2608 480dpi, internal, "Main (x)"`}, {"2", "1920x1080"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestParseEncoders(t *testing.T) {
	got := ParseEncoders(`[server] List of video encoders:
    --video-codec=h264 --video-encoder=c2.qti.avc.encoder             (hw) [vendor]
    --video-codec=h264 --video-encoder=OMX.qcom.video.encoder.avc     (hw) [vendor] (alias for c2.qti.avc.encoder)
[server] List of audio encoders:
    --audio-codec=opus --audio-encoder=c2.android.opus.encoder        (sw)
`)
	want := Encoders{Video: []Encoder{{"h264", "c2.qti.avc.encoder", true}}, Audio: []Encoder{{"opus", "c2.android.opus.encoder", false}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}
