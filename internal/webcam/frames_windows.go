package webcam

import (
	"encoding/binary"
	"fmt"
	"net"
	"sync"
	"sync/atomic"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

const (
	pipePrefix = `\\.\pipe\scrcpy-panel-` // checked by the component
	headerSize = 16
	frameMagic = 0x31465053
)

func nv12Size(width, height int) int { return width * height * 3 / 2 }

// frame is a header followed by NV12 pixels, as sent over the pipe. See
// FrameHeader in native/frames.h.
type frame struct {
	bytes []byte
	refs  atomic.Int32
	pool  *sync.Pool
}

func (f *frame) pixels() []byte { return f.bytes[headerSize:] }

func (f *frame) release() {
	if f.refs.Add(-1) == 0 {
		f.pool.Put(f)
	}
}

// broadcaster serves the latest frame to every reader of a named pipe. Readers
// that are too slow miss frames instead of delaying others.
type broadcaster struct {
	path     string
	listener net.Listener
	pool     sync.Pool

	mu     sync.Mutex
	fresh  *sync.Cond
	latest *frame
	count  uint64
	closed bool
}

func newBroadcaster(name string) (*broadcaster, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	b := &broadcaster{path: pipePrefix + name}
	b.fresh = sync.NewCond(&b.mu)
	// Only this user, and the accounts the camera service runs as, may watch.
	acl := fmt.Sprintf("D:P(A;;GA;;;%s)(A;;GR;;;LS)(A;;GR;;;SY)", user.User.Sid)
	b.listener, err = winio.ListenPipe(b.path, &winio.PipeConfig{SecurityDescriptor: acl, OutputBufferSize: 64 << 10})
	if err != nil {
		return nil, err
	}
	go b.accept()
	return b, nil
}

func (b *broadcaster) accept() {
	for {
		conn, err := b.listener.Accept()
		if err != nil {
			return
		}
		go b.serve(conn)
	}
}

func (b *broadcaster) serve(conn net.Conn) {
	defer conn.Close()
	var seen uint64
	for {
		b.mu.Lock()
		for !b.closed && (b.latest == nil || b.count == seen) {
			b.fresh.Wait()
		}
		if b.closed {
			b.mu.Unlock()
			return
		}
		f := b.latest
		f.refs.Add(1)
		seen = b.count
		b.mu.Unlock()
		_, err := conn.Write(f.bytes)
		f.release()
		if err != nil {
			return
		}
	}
}

// newFrame returns a frame to fill and publish.
func (b *broadcaster) newFrame(width, height int) *frame {
	size := headerSize + nv12Size(width, height)
	f, _ := b.pool.Get().(*frame)
	if f == nil || cap(f.bytes) < size {
		f = &frame{bytes: make([]byte, size), pool: &b.pool}
	}
	f.bytes = f.bytes[:size]
	f.refs.Store(1)
	binary.LittleEndian.PutUint32(f.bytes[0:], frameMagic)
	binary.LittleEndian.PutUint32(f.bytes[4:], uint32(width))
	binary.LittleEndian.PutUint32(f.bytes[8:], uint32(height))
	binary.LittleEndian.PutUint32(f.bytes[12:], uint32(size-headerSize))
	return f
}

// publish makes f the latest frame and takes ownership of it.
func (b *broadcaster) publish(f *frame) {
	b.mu.Lock()
	old := b.latest
	b.latest = f
	b.count++
	b.mu.Unlock()
	b.fresh.Broadcast()
	if old != nil {
		old.release()
	}
}

func (b *broadcaster) close() {
	b.mu.Lock()
	b.closed = true
	b.mu.Unlock()
	b.fresh.Broadcast()
	b.listener.Close()
}
