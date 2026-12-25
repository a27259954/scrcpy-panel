// Package adb wraps the parts of the Android Debug Bridge the application needs.
package adb

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"scrcpy-panel/internal/proc"
)

const wirelessPort = "5555"

// Device is one entry of `adb devices -l`.
type Device struct {
	Serial   string `json:"serial"`
	Model    string `json:"model"`
	State    string `json:"state"` // "device", "unauthorized", "offline", …
	Wireless bool   `json:"wireless"`
}

// Client runs adb commands.
type Client struct{ Path string }

var (
	ErrAddress = errors.New("invalid address")
	ErrNoIP    = errors.New("device has no Wi-Fi address")

	hostPattern = regexp.MustCompile(`^[A-Za-z0-9\[][A-Za-z0-9.:\-\[\]%]*$`)
	codePattern = regexp.MustCompile(`^\d{6}$`)
	srcPattern  = regexp.MustCompile(`\bwlan\d+\b.*\bsrc (\d+\.\d+\.\d+\.\d+)`)
)

func (c Client) run(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := proc.Command(ctx, c.Path, args...).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil && text != "" {
		err = errors.New(text)
	}
	return text, err
}

// Devices lists the connected devices once.
func (c Client) Devices(ctx context.Context) ([]Device, error) {
	out, err := c.run(ctx, "devices", "-l")
	if err != nil {
		return nil, err
	}
	return ParseDevices(out), nil
}

// Track calls onChange with the device list now and on every change, until ctx
// is done or adb stops.
func (c Client) Track(ctx context.Context, onChange func([]Device)) error {
	cmd := proc.Command(ctx, c.Path, "track-devices", "-l")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	readErr := readFrames(stdout, func(s string) { onChange(ParseDevices(s)) })
	return errors.Join(readErr, cmd.Wait())
}

// readFrames decodes adb's protocol: four hex digits of length, then payload.
func readFrames(r io.Reader, onFrame func(string)) error {
	br := bufio.NewReader(r)
	for {
		head := make([]byte, 4)
		if _, err := io.ReadFull(br, head); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		n, err := strconv.ParseUint(string(head), 16, 16)
		if err != nil {
			return err
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(br, body); err != nil {
			return err
		}
		onFrame(string(body))
	}
}

// ParseDevices parses the output of `adb devices -l`.
func ParseDevices(out string) []Device {
	devices := []Device{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		d := Device{Serial: f[0], State: f[1]}
		if f[1] == "no" { // "no permissions (…)"
			d.State = "unauthorized"
		}
		_, _, err := net.SplitHostPort(d.Serial)
		d.Wireless = err == nil || strings.Contains(d.Serial, "._adb-tls-connect.")
		for _, kv := range f[2:] {
			if v, ok := strings.CutPrefix(kv, "model:"); ok {
				d.Model = strings.ReplaceAll(v, "_", " ")
			}
		}
		devices = append(devices, d)
	}
	return devices
}

// Connect attaches a device over TCP/IP. The port defaults to 5555.
func (c Client) Connect(ctx context.Context, address string) error {
	address, err := normalize(address)
	if err != nil {
		return err
	}
	out, err := c.run(ctx, "connect", address)
	return expect(out, err, "connected to")
}

// Pair performs the wireless debugging pairing of Android 11 and later.
func (c Client) Pair(ctx context.Context, address, code string) error {
	address = strings.TrimSpace(address)
	if _, _, err := net.SplitHostPort(address); err != nil || !hostPattern.MatchString(address) {
		return ErrAddress
	}
	if code = strings.TrimSpace(code); !codePattern.MatchString(code) {
		return errors.New("invalid pairing code")
	}
	out, err := c.run(ctx, "pair", address, code)
	return expect(out, err, "Successfully paired")
}

// Disconnect detaches a TCP/IP device.
func (c Client) Disconnect(ctx context.Context, serial string) error {
	_, err := c.run(ctx, "disconnect", serial)
	return err
}

// EnableWireless switches a USB device to TCP/IP and connects to it.
func (c Client) EnableWireless(ctx context.Context, serial string) error {
	routes, err := c.run(ctx, "-s", serial, "shell", "ip", "route")
	if err != nil {
		return err
	}
	ip := wifiAddress(routes)
	if ip == "" {
		return ErrNoIP
	}
	if _, err := c.run(ctx, "-s", serial, "tcpip", wirelessPort); err != nil {
		return err
	}
	// adbd restarts on the device; retry until it listens again.
	for attempt := 0; ; attempt++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
		err = c.Connect(ctx, net.JoinHostPort(ip, wirelessPort))
		if err == nil || attempt == 5 {
			return err
		}
	}
}

// Restart restarts the adb server.
func (c Client) Restart(ctx context.Context) error {
	c.run(ctx, "kill-server") // fails when no server is running
	_, err := c.run(ctx, "start-server")
	return err
}

func wifiAddress(routes string) string {
	if m := srcPattern.FindStringSubmatch(routes); m != nil {
		return m[1]
	}
	return ""
}

func normalize(address string) (string, error) {
	address = strings.TrimSpace(address)
	if !hostPattern.MatchString(address) {
		return "", ErrAddress
	}
	if _, _, err := net.SplitHostPort(address); err != nil {
		address = net.JoinHostPort(strings.Trim(address, "[]"), wirelessPort)
	}
	return address, nil
}

// expect turns adb's habit of exiting with 0 on failure into an error.
func expect(out string, err error, success string) error {
	if err != nil {
		return err
	}
	if !strings.Contains(out, success) {
		return errors.New(out)
	}
	return nil
}
