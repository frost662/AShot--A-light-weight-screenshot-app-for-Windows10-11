//go:build windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"unsafe"
)

type Config struct {
	Folder    string    `json:"folder"`
	SaveFile  bool      `json:"saveFile"`
	Clipboard bool      `json:"clipboard"`
	Notify    bool      `json:"notify"`
	Keys      [3]Hotkey `json:"keys"`  // full screen, region, active window
	Theme     int       `json:"theme"` // 0 = neon, 1 = white
	// NotifiedVersion is the newest update the user was told about, so the
	// notification is shown once per version.
	NotifiedVersion string `json:"notifiedVersion"`
}

// No folder and no hotkeys are assumed: the user picks both in Settings.
var cfg = Config{SaveFile: true, Clipboard: true, Notify: true}

func configPath() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "AShot", "config.json")
}

// loadConfig reports whether a valid config file was found.
func loadConfig() bool {
	b, err := os.ReadFile(configPath())
	if err != nil {
		// settings saved under the earlier name, ShotLite
		d, derr := os.UserConfigDir()
		if derr != nil {
			return false
		}
		if b, err = os.ReadFile(filepath.Join(d, "ShotLite", "config.json")); err != nil {
			return false
		}
	}
	return json.Unmarshal(b, &cfg) == nil
}

func saveConfig() error {
	p := configPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

const (
	runKey  = `Software\Microsoft\Windows\CurrentVersion\Run`
	runName = "AShot"
)

func startupEnabled() bool {
	var k uintptr
	if call(pRegOpenKeyEx, 0x80000001, uintptr(unsafe.Pointer(u16(runKey))), 0, 0x1, uintptr(unsafe.Pointer(&k))) != 0 {
		return false
	}
	defer call(pRegCloseKey, k)
	var n uint32
	return call(pRegQueryValueEx, k, uintptr(unsafe.Pointer(u16(runName))), 0, 0, 0, uintptr(unsafe.Pointer(&n))) == 0
}

func setStartup(on bool) {
	var k uintptr
	if call(pRegCreateKeyEx, 0x80000001, uintptr(unsafe.Pointer(u16(runKey))), 0, 0, 0, 0x2, 0, uintptr(unsafe.Pointer(&k)), 0) != 0 {
		return
	}
	defer call(pRegCloseKey, k)
	if !on {
		call(pRegDeleteValue, k, uintptr(unsafe.Pointer(u16(runName))))
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	v := u16(`"` + exe + `"`)
	n := 0
	for p := unsafe.Pointer(v); *(*uint16)(p) != 0; p = unsafe.Add(p, 2) {
		n++
	}
	call(pRegSetValueEx, k, uintptr(unsafe.Pointer(u16(runName))), 0, 1, uintptr(unsafe.Pointer(v)), uintptr((n+1)*2))
}
