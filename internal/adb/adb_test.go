package adb

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseDevices(t *testing.T) {
	out := `* daemon started successfully
List of devices attached
0123abcd               device product:foo model:Pixel_9 device:foo transport_id:2
192.168.1.20:5555      offline transport_id:3
adb-XYZ-abc._adb-tls-connect._tcp device model:Pad transport_id:4
ffff                   unauthorized transport_id:5
eeee                   no permissions (missing udev rules?); see [http://example]
`
	want := []Device{
		{"0123abcd", "Pixel 9", "device", false},
		{"192.168.1.20:5555", "", "offline", true},
		{"adb-XYZ-abc._adb-tls-connect._tcp", "Pad", "device", true},
		{"ffff", "", "unauthorized", false},
		{"eeee", "", "unauthorized", false},
	}
	if got := ParseDevices(out); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestReadFrames(t *testing.T) {
	var got []string
	if err := readFrames(strings.NewReader("0003abc0000000aline\nline2"), func(s string) { got = append(got, s) }); err != nil {
		t.Fatal(err)
	}
	if want := []string{"abc", "", "line\nline2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.1.2": "192.168.1.2:5555", " 10.0.0.1:37001 ": "10.0.0.1:37001", "[fe80::1]:5555": "[fe80::1]:5555",
	} {
		if got, err := normalize(in); err != nil || got != want {
			t.Errorf("normalize(%q) = %q, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "-s", "a b", "x;y"} {
		if _, err := normalize(in); err == nil {
			t.Errorf("normalize(%q) accepted", in)
		}
	}
}

func TestWifiAddress(t *testing.T) {
	routes := "10.0.0.0/8 dev rmnet0 proto kernel scope link src 10.1.2.3\n192.168.1.0/24 dev wlan0 proto kernel scope link src 192.168.1.42"
	if got := wifiAddress(routes); got != "192.168.1.42" {
		t.Errorf("got %q", got)
	}
}
