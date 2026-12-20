<p align="center">
  <img src="logo.png" alt="AShot logo" width="140">
</p>

<h1 align="center">AShot</h1>

<p align="center">
  A light-weight screenshot tool for Windows 10 and 11.<br>
  Capture, annotate and share in a few keystrokes.
</p>

<p align="center">
  <img alt="Platform" src="https://img.shields.io/badge/platform-Windows%2010%20%7C%2011-0078D6">
  <img alt="Language" src="https://img.shields.io/badge/language-Go-00ADD8">
  <img alt="Dependencies" src="https://img.shields.io/badge/dependencies-none-8B5CF6">
  <img alt="License" src="https://img.shields.io/badge/license-MIT-22C55E">
</p>

---

## Screenshots

<p align="center">
  <img src="docs/screenshots/settings-general.png" alt="AShot settings, General page" width="46%">
  &nbsp;
  <img src="docs/screenshots/settings-options.png" alt="AShot settings, Options page" width="46%">
</p>

<p align="center"><sub>Settings: the General page (save folder and hotkeys) and the Options page (output, startup and theme).</sub></p>

## Features

- **Three capture modes:** full screen across all monitors, a selected region, or the active window.
- **Region editor** with a glass-style toolbar:
  - Brushes: pen, calligraphy, highlighter, airbrush, spray and dashed.
  - Shapes: line, arrow, rectangle and ellipse, outlined or filled.
  - Text that can be typed, edited, moved, resized, nudged and restyled afterwards (font, bold, shadow, size, colour, opacity). Ctrl+V pastes text.
  - Blur and mosaic, an eraser, and undo and redo.
  - **Copy text (OCR):** press `X` or the toolbar button to copy the text in the screenshot to the clipboard. It uses the text recognition built into Windows 10 and 11, so no extra files are needed.
  - A colour wheel, quick swatches and an eyedropper that picks a colour from the screenshot.
- **Output your way:** save PNG files to a folder of your choice, copy to the clipboard, or both.
- **Your hotkeys:** nothing is bound by default. Record any shortcut in Settings.
- **Neon or White theme**, switchable in Settings.
- **Start with Windows**, optional.
- **Small and fast:** a single native executable with no dependencies and no installer required. It sits in the system tray and uses almost no resources while idle.
- **Updates:** Check for updates from the tray menu or Settings. The new version is downloaded from this project's GitHub releases.
- **Private:** AShot collects no data. Its only network use is the update check, which contacts GitHub shortly after start and then once a day.

## Installation

**Option 1: installer.** Run `AShot-Setup-<version>.exe`. It installs for your user account only (no administrator rights needed) to `%LocalAppData%\Programs\AShot`, adds Start Menu and optional desktop shortcuts, and removes the app cleanly.

**Option 2: portable.** Copy `AShot.exe` anywhere and run it.

On first launch, the Settings window opens so you can pick a save folder and hotkeys.

## Usage

1. Choose a save folder and record your hotkeys in **Settings**.
2. Press a capture hotkey, or use the tray menu (right-click the tray icon).
3. For a region, drag an area. Then annotate it with the toolbar, or save, copy or close it.

Saved screenshots are numbered in the save folder: `screenshot01.png`, `screenshot02.png`, and so on. Each new one takes the next number after the highest already in the folder, so existing files are never overwritten.

Tray icon: right-click for the menu, double-click to open Settings.

### Region editor shortcuts

| Key | Action |
| --- | --- |
| `V` `B` `L` `A` `R` `O` `T` `M` `E` `I` | Select, brush, line, arrow, rectangle, ellipse, text, mosaic, eraser, eyedropper |
| `X` | Copy the text in the screenshot (OCR) |
| Enter | Done (does what Settings say) |
| Ctrl+C / Ctrl+S | Copy / save |
| Ctrl+Z / Ctrl+Y | Undo / redo |
| Mouse wheel | Change the size of the current tool |
| Esc or right-click | Cancel |

Inside text: Enter starts a new line, Ctrl+Enter or Esc finishes, Delete removes the selected text, and the arrow keys nudge it (Shift moves 10 px).

## Updates

There are two ways to update:

- **Update file.** Download `AShot-Update v<version>.exe` from the latest GitHub release and run it. It replaces the installed AShot with that version and starts it. AShot must be installed first with `AShot-Setup`.
- **In the app.** Right-click the tray icon and choose **Check for updates**, or use the button in **Settings**. AShot looks for the newest `AShot-Update v<version>.exe` on the latest release, asks before downloading it, replaces the running file, and restarts itself.

AShot also checks shortly after it starts and then once a day. When a newer version is out, a tray notification appears once for that version.

If AShot is installed somewhere that needs administrator rights, it can't replace itself. It saves the new version to your Downloads folder instead, and you run that file to update.

## Configuration

Settings are stored in `%AppData%\AShot\config.json`. Settings saved by earlier builds under the ShotLite name are read automatically.

## Building from source

Requirements: [Go](https://go.dev/dl/) 1.24 or newer. Nothing else is needed for the app itself.

```bat
go build -trimpath -ldflags="-s -w -H=windowsgui" -o AShot.exe .
```

Run the tests on Linux or macOS with `go test .`, since the UI test suite is portable and the Windows layer is not.

To build the release files, install [Inno Setup 6](https://jrsoftware.org/isinfo.php), then run `installer\build_installer.bat`. It reads the version from `version.go` and writes two files to `installer\Output`:

- `AShot-Setup-<version>.exe`: the installer.
- `AShot-Update v<version>.exe`: the app itself, named for the updater.

## Releasing

1. Set `appVersion` in `version.go` (for example `2.1.0`).
2. Run `installer\build_installer.bat`.
3. Create a GitHub release with tag `v<version>` and upload both files from `installer\Output`. The updater only looks for the `AShot-Update v<version>.exe` file.

## Project layout

| Path | Contents |
| --- | --- |
| `main.go`, `region.go`, `settings.go` | Windows app: tray, hotkeys, region overlay and the settings window |
| `win32.go`, `capture.go`, `clipboard_win.go`, `wintext.go` | Win32 bindings, screen capture, clipboard and GDI text |
| `editor.go`, `annot.go`, `eyedrop.go`, `clip_text.go` | Region editor logic (portable) |
| `ui.go`, `gfx.go`, `theme.go` | Software rendering of the editor and the glass UI (portable) |
| `settingsui.go` | Settings window layout and drawing (portable) |
| `version.go`, `update.go`, `update_win.go` | App version, update check and download, and self-update on Windows |
| `*_test.go` | Tests for the portable editor, settings and eyedropper code |
| `installer/` | Inno Setup script and build script |

## Contributing

Issues and pull requests are welcome. Please keep changes small and tested, and keep the portable code free of Windows-specific calls, so the test suite can run on any platform.

## License

Released under the [MIT License](LICENSE).
