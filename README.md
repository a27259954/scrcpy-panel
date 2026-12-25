# scrcpy-panel

A desktop panel for [scrcpy](https://github.com/Genymobile/scrcpy): use the phone as a webcam, mirror its screen, or open apps on a virtual display, without typing commands.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/webcam-dark.png">
  <img src="docs/webcam-light.png" alt="The phone as a webcam" width="840">
</picture>

- The phone's camera as a webcam for OBS, browsers, Discord and other apps (Windows 11)
- Every scrcpy 5.2 option that makes sense in a GUI. Options your version lacks are hidden.
- Presets, started with one click
- Cameras, resolutions, apps, displays and encoders are read from the device
- Failures are explained, with the full log one click away
- Wi-Fi connection and pairing
- English, 简体中文, 繁體中文, Español, 日本語, 한국어
- One executable, no installer. scrcpy and adb are downloaded on first start if they are missing.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/app-dark.png">
  <img src="docs/app-light.png" alt="Choosing an app for the virtual display" width="840">
</picture>

This is an unofficial project, not affiliated with scrcpy or Genymobile.

## Use

1. Enable USB debugging on the phone and connect it.
2. Start `scrcpy-panel.exe`.

If scrcpy is not installed, the panel downloads the official build from GitHub, checks its hash and keeps it in `%LocalAppData%\scrcpy-panel`. An installed scrcpy is used instead if there is one. On macOS and Linux, install it with your package manager.

Windows needs the WebView2 runtime, which Windows 11 includes. The code also targets macOS and Linux, but only Windows has been tested.

Closing the panel leaves scrcpy windows open, which can be changed in Settings, and ends the webcam. Settings and presets are stored in `%AppData%\scrcpy-panel\config.json`.

## Webcam

Start a webcam session, then choose **scrcpy-panel** as the camera in the other app. The phone needs Android 12 or later, the computer Windows 11 on an x64 processor. There is no sound: use the computer's microphone.

The first time, Windows asks for administrator approval to register the camera component, which is stored in `%ProgramFiles%\scrcpy-panel`. It can be removed in Settings.

Windows gives a camera to one app at a time. Since version 24H2, sharing can be allowed per camera in Windows Settings > Bluetooth & devices > Cameras > the camera > Advanced camera options.

## Build

Requires Go 1.26+, Node.js 22+, [Zig](https://ziglang.org) 0.17 (`winget install --id zig.zig -e`) and the Wails CLI:

```
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
wails3 build
```

The result is `bin/scrcpy-panel.exe`. `wails3 dev` runs it with live reload, and `go test ./internal/...` runs the tests.

## Release

Set the version in `build/config.yml`, run `wails3 task common:update:build-assets`, commit, and push a matching tag such as `v0.1.0`. GitHub Actions builds it and prepares a draft release.

## Structure

| Path | Purpose |
|---|---|
| `internal/options` | Catalogue of all options, and the command line built from it |
| `internal/scrcpy` | Finds or downloads scrcpy and parses its `--list-…` output |
| `internal/adb` | Device tracking and wireless connections |
| `internal/webcam` | Turns the phone's video into a Windows camera |
| `internal/webcam/native` | The C++ component that Windows loads as the camera |
| `internal/session` | Runs scrcpy or the webcam and explains failures |
| `internal/proc` | Starts and cleanly stops processes |
| `internal/store` | Settings and presets |
| `internal/panel` | API exposed to the frontend |
| `frontend/src` | React interface, using Fluent UI |

**Adding an option:** add an entry to `internal/options/catalogue.go` and its label to each file in `frontend/src/i18n`. When a new scrcpy version is out, update the version and hashes in `internal/scrcpy/install.go`, save its `--help` output to `internal/options/testdata` and update the test, which lists every flag that is not covered.

**Adding a language:** copy `frontend/src/i18n/en.ts`, translate it and register it in `index.tsx`. Missing keys fail the build.

## License

[MIT](LICENSE). scrcpy is licensed separately under Apache 2.0 and is not included, but downloaded from its own releases.
