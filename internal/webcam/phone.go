package webcam

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"scrcpy-panel/internal/proc"
	"scrcpy-panel/internal/scrcpy"
)

const (
	connectTimeout = 15 * time.Second
	maxPacket      = 32 << 20

	streamMetaSince = "4" // the major version that renamed the option

	flagConfig = 1 << 62
	flagKey    = 1 << 61
)

// phone is a running scrcpy server that sends H.264 camera video.
type phone struct {
	install scrcpy.Install
	serial  string
	server  *exec.Cmd
	exited  chan struct{}
	conn    net.Conn
	video   *bufio.Reader
	config  []byte // stream parameters to put in front of the next frame
}

// packet is one encoded frame.
type packet struct {
	data []byte
	time time.Duration
}

// openPhone starts the server and connects to it. The server's messages go to
// log.
func openPhone(ctx context.Context, in scrcpy.Install, r request, log io.Writer) (*phone, error) {
	jar, err := serverFile(in)
	if err != nil {
		return nil, err
	}
	p := &phone{install: in, serial: r.serial, exited: make(chan struct{})}
	id := fmt.Sprintf("%08x", rand.Uint32()>>1)
	remote := "/data/local/tmp/scrcpy-panel-" + id + ".jar"
	if _, err := p.adb(ctx, "push", jar, remote); err != nil {
		return nil, err
	}
	port, err := p.adb(ctx, "forward", "tcp:0", "localabstract:scrcpy_"+id)
	if err != nil {
		p.adb(ctx, "shell", "rm", "-f", remote)
		return nil, err
	}

	command := []string{"CLASSPATH=" + remote, "app_process", "/", "com.genymobile.scrcpy.Server", in.Version}
	fixed := []string{
		"scid=" + id, "tunnel_forward=true", "video_source=camera", "video_codec=h264", "audio=false", "control=false", "cleanup=false",
		"send_device_meta=false", "log_level=info",
	}
	// Only frame headers are wanted, not the header of the whole stream.
	if major, _, _ := strings.Cut(in.Version, "."); len(major) == 1 && major < streamMetaSince {
		fixed = append(fixed, "send_codec_meta=false")
	} else {
		fixed = append(fixed, "send_stream_meta=false")
	}
	for _, param := range append(fixed, r.params...) {
		command = append(command, quote(param))
	}
	p.server = proc.Command(context.Background(), in.ADB, p.args("shell", strings.Join(command, " "))...)
	p.server.Stdout, p.server.Stderr = log, log
	if err := p.server.Start(); err != nil {
		return nil, err
	}
	go func() {
		p.server.Wait()
		close(p.exited)
	}()

	err = p.connect(ctx, "127.0.0.1:"+port)
	// The server has loaded its file and the connection stands, so nothing is
	// left behind on the phone however this process ends.
	cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p.adb(cleanup, "forward", "--remove", "tcp:"+port)
	p.adb(cleanup, "shell", "rm", "-f", remote)
	if err != nil {
		p.close()
		return nil, err
	}
	return p, nil
}

func serverFile(in scrcpy.Install) (string, error) {
	if path := os.Getenv("SCRCPY_SERVER_PATH"); path != "" {
		return path, nil
	}
	path := filepath.Join(filepath.Dir(in.Path), "scrcpy-server")
	_, err := os.Stat(path)
	return path, err
}

// quote protects a word from the shell on the phone.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func (p *phone) args(args ...string) []string {
	if p.serial == "" {
		return args
	}
	return append([]string{"-s", p.serial}, args...)
}

func (p *phone) adb(ctx context.Context, args ...string) (string, error) {
	out, err := proc.Command(ctx, p.install.ADB, p.args(args...)...).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil && text != "" {
		err = errors.New(text)
	}
	return text, err
}

// connect retries until the server listens. adb accepts connections either
// way, so only the byte the server greets with counts.
func (p *phone) connect(ctx context.Context, address string) error {
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	for {
		conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
		if err == nil {
			stop := context.AfterFunc(ctx, func() { conn.Close() })
			_, err = io.ReadFull(conn, make([]byte, 1))
			if stop() && err == nil {
				p.conn, p.video = conn, bufio.NewReaderSize(conn, 256<<10)
				return nil
			}
			conn.Close()
		}
		select {
		case <-ctx.Done():
			return errors.New("Could not connect to the server on the device")
		case <-p.exited:
			return errors.New("Server connection failed")
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// next returns the next frame. The error is io.EOF when the video ended.
func (p *phone) next() (packet, error) {
	for {
		var head [12]byte
		if _, err := io.ReadFull(p.video, head[:]); err != nil {
			return packet{}, io.EOF
		}
		flags := binary.BigEndian.Uint64(head[:])
		size := binary.BigEndian.Uint32(head[8:])
		if size == 0 || size > maxPacket {
			return packet{}, fmt.Errorf("unexpected packet of %d bytes", size)
		}
		isConfig := flags&flagConfig != 0
		if isConfig {
			p.config = nil
		}
		data := make([]byte, len(p.config)+int(size))
		copy(data, p.config)
		if _, err := io.ReadFull(p.video, data[len(p.config):]); err != nil {
			return packet{}, io.EOF
		}
		if isConfig {
			p.config = data
			continue
		}
		p.config = nil
		return packet{data, time.Duration(flags&(flagKey-1)) * time.Microsecond}, nil
	}
}

// close ends the server, which exits when its connection is gone.
func (p *phone) close() {
	if p.conn != nil {
		p.conn.Close()
	}
	select {
	case <-p.exited:
	case <-time.After(3 * time.Second):
		p.server.Process.Kill()
	}
}
