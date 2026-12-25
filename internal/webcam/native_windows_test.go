package webcam

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// 1920x1080, the left half red and the right half blue.
//
//go:embed testdata/halves-1080p.h264
var halves []byte

func loadTestLibrary(t *testing.T) (*library, string) {
	if component() == nil {
		t.Skip("built without the component")
	}
	if windows.NewLazySystemDLL("mfreadwrite.dll").Load() != nil {
		t.Skip("no Media Foundation")
	}
	// The library stays loaded, so t.TempDir could not delete it. The next run does.
	const prefix = "scrcpy-panel-test-"
	old, _ := filepath.Glob(filepath.Join(os.TempDir(), prefix+"*"))
	for _, dir := range old {
		os.RemoveAll(dir)
	}
	dir, err := os.MkdirTemp("", prefix)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "camera.dll")
	if err := os.WriteFile(path, component(), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	return l, path
}

// decodeHalves returns the first decoded frame.
func decodeHalves(t *testing.T, l *library, b *broadcaster) *frame {
	d, err := l.newDecoder()
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	delimiter := []byte{0, 0, 0, 1, 9}
	for i, unit := range bytes.Split(halves, delimiter)[1:] {
		if err := d.push(packet{append(bytes.Clone(delimiter), unit...), time.Duration(i) * time.Second / 30}); err != nil {
			t.Fatal(err)
		}
		w, h, ok, err := d.pull()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			continue
		}
		if i > 0 {
			t.Errorf("the decoder held back %d frames", i)
		}
		if w != 1920 || h != 1080 {
			t.Fatalf("decoded %dx%d", w, h)
		}
		f := b.newFrame(w, h)
		if err := d.copy(f.pixels()); err != nil {
			t.Fatal(err)
		}
		return f
	}
	t.Fatal("no frame")
	return nil
}

func near(a, b byte) bool { return a-b < 4 || b-a < 4 }

// pixel returns Y, U and V.
func pixel(nv12 []byte, width, height, x, y int) [3]byte {
	uv := width*height + y/2*width + x&^1
	return [3]byte{nv12[y*width+x], nv12[uv], nv12[uv+1]}
}

func expectPixel(t *testing.T, what string, got, want [3]byte) {
	t.Helper()
	for i := range got {
		if !near(got[i], want[i]) {
			t.Errorf("%s is %v, want %v", what, got, want)
			return
		}
	}
}

var (
	red   = [3]byte{81, 90, 240}
	blue  = [3]byte{41, 240, 110}
	black = [3]byte{16, 128, 128}
)

func TestDecoder(t *testing.T) {
	l, _ := loadTestLibrary(t)
	defer enter()()
	f := decodeHalves(t, l, &broadcaster{})
	expectPixel(t, "left", pixel(f.pixels(), 1920, 1080, 100, 1078), red)
	expectPixel(t, "right", pixel(f.pixels(), 1920, 1080, 1900, 2), blue)
}

// object calls COM methods by their position in the interface.
type object struct{ p unsafe.Pointer }

func (o object) call(t *testing.T, method int, args ...uintptr) {
	t.Helper()
	if err := check(o.try(method, args...)); err != nil {
		t.Fatalf("method %d: %v", method, err)
	}
}

func (o object) try(method int, args ...uintptr) uintptr {
	table := *(*unsafe.Pointer)(o.p)
	f := *(*uintptr)(unsafe.Add(table, uintptr(method)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(f, append([]uintptr{uintptr(o.p)}, args...)...)
	return r
}

func ptr[T any](p *T) uintptr { return uintptr(unsafe.Pointer(p)) }

func guid(s string) *windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return &g
}

const testWidth, testHeight = 640, 480

// openCamera returns a function that reads frames the way applications do,
// without the camera being registered. It has to be used on the same thread.
func openCamera(t *testing.T, path string, b *broadcaster) (read func() (nv12 []byte, at int64)) {
	const (
		setUINT32, setUINT64, setString                     = 21, 22, 25 // IMFAttributes
		activateObject                                      = 33         // IMFActivate
		shutdown                                            = 12         // IMFMediaSource
		getNativeMediaType, setCurrentMediaType, readSample = 5, 7, 9    // IMFSourceReader
		toContiguous                                        = 41         // IMFSample
		lockBuffer, unlockBuffer                            = 3, 4       // IMFMediaBuffer
		firstStream                                         = 0xFFFFFFFC
	)

	mfplat, mfreadwrite := windows.NewLazySystemDLL("mfplat.dll"), windows.NewLazySystemDLL("mfreadwrite.dll")
	mfplat.NewProc("MFStartup").Call(0x20070, 1)
	t.Cleanup(func() { mfplat.NewProc("MFShutdown").Call() })
	must := func(r, _ uintptr, _ error) {
		t.Helper()
		if err := check(r); err != nil {
			t.Fatal(err)
		}
	}

	dll := windows.NewLazyDLL(path)
	var factory, activate, source, reader object
	must(dll.NewProc("DllGetClassObject").Call(ptr(guid("{B9A0C6F1-6B0E-4C63-9C0D-6F5B2E7D41A8}")), ptr(guid("{00000001-0000-0000-C000-000000000046}")), ptr(&factory)))
	factory.call(t, 3, 0, ptr(guid("{7FEE9E9A-4A89-47A6-899C-B6A53A70FB67}")), ptr(&activate))
	pipe, _ := windows.UTF16PtrFromString(b.path)
	activate.call(t, setString, ptr(guid("{4E1B7C52-93D8-4F0A-8A57-0C2D9B6E13F0}")), ptr(pipe))
	activate.call(t, setUINT64, ptr(guid("{4E1B7C52-93D8-4F0A-8A57-0C2D9B6E13F1}")), 1920<<32|1080)
	activate.call(t, setUINT32, ptr(guid("{4E1B7C52-93D8-4F0A-8A57-0C2D9B6E13F2}")), 30)
	activate.call(t, activateObject, ptr(guid("{279A808D-AEC7-40C8-9C6B-A6B492C78A66}")), ptr(&source))
	must(mfreadwrite.NewProc("MFCreateSourceReaderFromMediaSource").Call(uintptr(source.p), 0, ptr(&reader)))

	// The first type is the phone's, one of the others is 640x480.
	var chosen object
	for i := uintptr(0); ; i++ {
		var mediaType object
		reader.call(t, getNativeMediaType, firstStream, i, ptr(&mediaType))
		var size uint64
		mediaType.call(t, 8, ptr(guid("{1652C33D-D6B2-4012-B834-72030849A37D}")), ptr(&size)) // GetUINT64(MF_MT_FRAME_SIZE)
		if i == 0 && size != 1920<<32|1080 {
			t.Errorf("first type is %dx%d", size>>32, uint32(size))
		}
		if size == testWidth<<32|testHeight {
			chosen = mediaType
			break
		}
	}
	reader.call(t, setCurrentMediaType, firstStream, 0, uintptr(chosen.p))

	t.Cleanup(func() {
		reader.try(2)
		source.try(shutdown)
		source.try(2)
	})
	return func() (nv12 []byte, at int64) {
		for {
			var stream, flags uint32
			var sample, buffer object
			reader.call(t, readSample, firstStream, 0, ptr(&stream), ptr(&flags), ptr(&at), ptr(&sample))
			if flags&3 != 0 {
				t.Fatalf("stream flags %x", flags)
			}
			if sample.p == nil {
				continue
			}
			sample.call(t, toContiguous, ptr(&buffer))
			var data unsafe.Pointer
			var length uint32
			buffer.call(t, lockBuffer, ptr(&data), 0, ptr(&length))
			nv12 = bytes.Clone(unsafe.Slice((*byte)(data), length))
			buffer.call(t, unlockBuffer)
			buffer.try(2)
			sample.try(2)
			if len(nv12) != nv12Size(testWidth, testHeight) {
				t.Fatalf("sample of %d bytes", len(nv12))
			}
			return nv12, at
		}
	}
}

func setUpCamera(t *testing.T) (path string, b *broadcaster, halves *frame) {
	l, path := loadTestLibrary(t)
	b, err := newBroadcaster("test-" + filepath.Base(filepath.Dir(path)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.close)
	return path, b, decodeHalves(t, l, b)
}

func TestSource(t *testing.T) {
	t.Cleanup(enter())
	path, b, halves := setUpCamera(t)
	read := openCamera(t, path, b)
	first, _ := read()
	expectPixel(t, "picture before the first frame", pixel(first, testWidth, testHeight, 320, 240), black)

	b.publish(halves)
	var last int64
	deadline := time.Now().Add(5 * time.Second)
	for {
		p, at := read()
		if at <= last {
			t.Fatalf("time went from %d to %d", last, at)
		}
		last = at
		if near(pixel(p, testWidth, testHeight, 100, 240)[0], red[0]) {
			// 16:9 in 4:3 leaves 60 black lines above and below.
			expectPixel(t, "left", pixel(p, testWidth, testHeight, 100, 240), red)
			expectPixel(t, "right", pixel(p, testWidth, testHeight, 600, 240), blue)
			expectPixel(t, "top bar", pixel(p, testWidth, testHeight, 100, 30), black)
			expectPixel(t, "bottom bar", pixel(p, testWidth, testHeight, 100, 450), black)
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the frame did not arrive")
		}
	}

	// Without new frames, the last one is repeated instead of stalling.
	began := time.Now()
	for range 5 {
		read()
	}
	if took := time.Since(began); took > time.Second {
		t.Errorf("5 repetitions took %v", took)
	}
}

// TestSourceStartsWithPicture makes sure that applications do not flash black.
func TestSourceStartsWithPicture(t *testing.T) {
	t.Cleanup(enter())
	path, b, halves := setUpCamera(t)
	b.publish(halves)
	first, _ := openCamera(t, path, b)()
	expectPixel(t, "left", pixel(first, testWidth, testHeight, 100, 240), red)
}

// TestSourceRate makes sure that frames are only dropped when the phone sends
// more than the application asked for, not because they arrive unevenly.
func TestSourceRate(t *testing.T) {
	for name, gaps := range map[string][]time.Duration{
		"uneven 30": {time.Second/30 + 15*time.Millisecond, time.Second/30 - 15*time.Millisecond},
		"even 60":   {time.Second / 60},
	} {
		t.Run(name, func(t *testing.T) {
			t.Cleanup(enter())
			path, b, _ := setUpCamera(t)
			read := openCamera(t, path, b)

			done := make(chan struct{})
			t.Cleanup(func() { close(done) })
			go func() {
				next := time.Now()
				for i := 0; ; i++ {
					select {
					case <-done:
						return
					case <-time.After(time.Until(next)):
					}
					b.publish(b.newFrame(1920, 1080))
					next = next.Add(gaps[i%len(gaps)])
				}
			}()

			for range 10 {
				read()
			}
			began, frames := time.Now(), 0
			for time.Since(began) < 3*time.Second {
				read()
				frames++
			}
			if rate := float64(frames) / time.Since(began).Seconds(); rate < 29 || rate > 31.5 {
				t.Errorf("%.1f frames per second instead of 30", rate)
			}
		})
	}
}
