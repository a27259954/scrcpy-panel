package session

import "strings"

// Issue identifies a known failure the UI can explain.
type Issue string

const (
	IssueNone         Issue = ""
	IssueUnknown      Issue = "unknown"
	IssueCamera       Issue = "camera"       // the device refused the camera configuration
	IssueCameraOld    Issue = "cameraOld"    // Android < 12
	IssueAudioOld     Issue = "audioOld"     // Android < 11
	IssueInput        Issue = "input"        // input injection is blocked (common on Xiaomi)
	IssueUnauthorized Issue = "unauthorized" // USB debugging not accepted
	IssueNoDevice     Issue = "noDevice"
	IssueDisconnected Issue = "disconnected"
	IssueEncoder      Issue = "encoder"
	IssueApp          Issue = "app"
	IssueOption       Issue = "option" // rejected command line
	IssueWebcam       Issue = "webcam" // Windows refused the virtual camera
	IssueWebcamBusy   Issue = "webcamBusy"
)

// rules are ordered from specific to generic; the first match over the whole
// log wins.
var rules = []struct {
	issue Issue
	any   []string
}{
	{IssueUnauthorized, []string{"unauthorized"}},
	{IssueWebcam, []string{"could not create the virtual camera"}},
	{IssueWebcamBusy, []string{"the webcam is already running"}},
	{IssueCameraOld, []string{"Camera mirroring is not supported before Android 12"}},
	{IssueCamera, []string{"CameraAccessException", "Camera configuration error", "Could not open camera", "Camera error:"}},
	{IssueInput, []string{"INJECT_EVENTS"}},
	{IssueApp, []string{"No launchable app", "No app found", "Cannot create launch intent"}},
	{IssueNoDevice, []string{"Could not find any ADB device", "Could not find ADB device", "Could not find USB device", "adb: device '", "error: device '"}},
	{IssueEncoder, []string{"Video encoding error", "Capture/encoding error", "MediaCodec$CodecException", "Encoder '"}},
	{IssueAudioOld, []string{"Audio capture is not supported before Android 11"}},
	{IssueOption, []string{"unrecognized option", "unknown option", "ambiguous option", "Cannot specify", "Unsupported "}},
	{IssueDisconnected, []string{"Device disconnected"}},
}

const exitDisconnected = 2

// Diagnose explains why scrcpy failed. Successful runs can still have an issue,
// such as blocked input.
func Diagnose(log []string, exitCode int) Issue {
	text := strings.Join(log, "\n")
	for _, r := range rules {
		if exitCode == 0 && r.issue != IssueInput && r.issue != IssueAudioOld {
			continue
		}
		for _, s := range r.any {
			if strings.Contains(text, s) {
				return r.issue
			}
		}
	}
	switch exitCode {
	case 0:
		return IssueNone
	case exitDisconnected:
		return IssueDisconnected
	}
	return IssueUnknown
}
