# scrcpy-panel

A desktop panel for [scrcpy](https://github.com/Genymobile/scrcpy): mirror the screen, use the phone as a camera, or open apps on a virtual display, without typing commands.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/camera-dark.png">
  <img src="docs/camera-light.png" alt="Camera mode with a running session" width="840">
</picture>

- Every scrcpy 5.1 option that makes sense in a GUI. Options your version lacks are hidden.
- Presets, started with one click
- Cameras, resolutions, apps, displays and encoders are read from the device
- Failures are explained, with the full log one click away
- Wi-Fi connection and pairing
- English, 简体中文, 繁體中文, Español, 日本語, 한국어
- One executable, no installer

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/app-dark.png">
  <img src="docs/app-light.png" alt="Choosing an app for the virtual display" width="840">
</picture>

This is an unofficial project, not affiliated with scrcpy or Genymobile.

## Use

1. Install scrcpy: `winget install --id Genymobile.scrcpy -e`
2. Enable USB debugging on the phone and connect it.
3. Start `scrcpy-panel.exe`.

Windows needs the WebView2 runtime, which Windows 11 includes. The code also targets macOS and Linux, but only Windows has been tested.

Closing the panel leaves running sessions open. This can be changed in Settings. Settings and presets are stored in `%AppData%\scrcpy-panel\config.json`.

## Build

Requires Go 1.26+, Node.js 22+ and the Wails CLI:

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
| `internal/scrcpy` | Finds scrcpy and parses its `--list-…` output |
| `internal/adb` | Device tracking and wireless connections |
| `internal/session` | Runs scrcpy and explains failures |
| `internal/proc` | Starts and cleanly stops processes |
| `internal/store` | Settings and presets |
| `internal/panel` | API exposed to the frontend |
| `frontend/src` | React interface, using Fluent UI |

**Adding an option:** add an entry to `internal/options/catalogue.go` and its label to each file in `frontend/src/i18n`. When a new scrcpy version is out, save its `--help` output to `internal/options/testdata` and update the test, which lists every flag that is not covered.

**Adding a language:** copy `frontend/src/i18n/en.ts`, translate it and register it in `index.tsx`. Missing keys fail the build.

## License

[MIT](LICENSE). scrcpy is licensed separately under Apache 2.0 and is not included.
