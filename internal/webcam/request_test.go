package webcam

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"slices"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	r, err := parse([]string{"--serial=abc", "--camera-facing=front", "--camera-size=1280x720", "--camera-fps=60", "--camera-torch", "--video-bit-rate=1.5M", "--no-downsize-on-error"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"camera_facing=front", "camera_size=1280x720", "camera_fps=60", "camera_torch=true", "video_bit_rate=1500000", "downsize_on_error=false"}
	if r.serial != "abc" || r.fps != 60 || !slices.Equal(r.params, want) {
		t.Errorf("got %+v, want params %v", r, want)
	}
}

func TestParseDefaults(t *testing.T) {
	r, err := parse(nil)
	if err != nil || r.fps != 30 || !slices.Equal(r.params, []string{"camera_ar=16:9", "max_size=1920"}) {
		t.Errorf("got %+v, %v", r, err)
	}
}

func TestParseRejects(t *testing.T) {
	for _, arg := range []string{"--fullscreen", "camera-id=0", "--camera-id", "--camera-torch=1", "--camera-fps=x", "--video-bit-rate=8G"} {
		if _, err := parse([]string{arg}); err == nil {
			t.Errorf("%s was accepted", arg)
		}
	}
}

func TestQuote(t *testing.T) {
	if got := quote("a'b;c"); got != `'a'\''b;c'` {
		t.Errorf("got %s", got)
	}
}

func TestPackets(t *testing.T) {
	var stream bytes.Buffer
	send := func(flags uint64, data string) {
		binary.Write(&stream, binary.BigEndian, flags)
		binary.Write(&stream, binary.BigEndian, uint32(len(data)))
		stream.WriteString(data)
	}
	send(flagConfig, "config")
	send(flagKey|1000, "key")
	send(2000, "delta")
	p := &phone{video: bufio.NewReader(&stream)}
	for _, want := range []packet{{[]byte("configkey"), time.Millisecond}, {[]byte("delta"), 2 * time.Millisecond}} {
		got, err := p.next()
		if err != nil || !bytes.Equal(got.data, want.data) || got.time != want.time {
			t.Errorf("got %s at %v (%v), want %s at %v", got.data, got.time, err, want.data, want.time)
		}
	}
	if _, err := p.next(); err != io.EOF {
		t.Errorf("got %v at the end", err)
	}
}
