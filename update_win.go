//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// updateBusy is true while a check or download is running.
var updateBusy atomic.Bool

// checkUpdates starts an update check in the background. The user is told the
// result in a message box, and offered the update if there is one.
func checkUpdates() {
	if !updateBusy.CompareAndSwap(false, true) {
		return
	}
	repaintSettingsIfOpen()
	go runUpdate()
}

func runUpdate() {
	u, found, err := checkForUpdate()
	updateBusy.Store(false)
	repaintSettingsIfOpen()
	switch {
	case err != nil:
		msgBox("Could not check for updates.\n\n" + err.Error())
		return
	case !found:
		msgBox(fmt.Sprintf("AShot v%s is the latest version.", appVersion))
		return
	}
	if !msgBoxYesNo(fmt.Sprintf("AShot v%s is available (you have v%s).\n\nDownload it and restart AShot now?", u.Version, appVersion)) {
		return
	}
	path, err := downloadUpdate(u)
	if err != nil {
		msgBox("The update could not be downloaded.\n\n" + err.Error())
		return
	}
	if err := applyUpdate(path); err != nil {
		// Installed in a folder that needs administrator rights: keep the file for the user.
		dst := filepath.Join(downloadsDir(), "AShot-v"+u.Version+".exe")
		if moveFile(path, dst) == nil {
			msgBox("AShot can't replace itself in its install folder.\n\nThe new version was saved to:\n" + dst + "\n\nRun that file to update.")
		} else {
			msgBox("The update could not be installed.\n\n" + err.Error())
		}
		return
	}
	// Close the app. The new copy starts itself once this one has exited.
	call(pPostMessage, mainWnd, wmClose, 0, 0)
}

// applyUpdate swaps the running exe for newPath. The old file is renamed,
// not deleted, because Windows lets a running exe be renamed but not written.
func applyUpdate(newPath string) error {
	exe, err := currentExe()
	if err != nil {
		return err
	}
	old := exe + ".old"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := moveFile(newPath, exe); err != nil {
		os.Rename(old, exe) // put the old version back
		return err
	}
	// A short delay lets this process release its single-instance lock first.
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
		CmdLine:       `cmd.exe /c ping -n 2 127.0.0.1 >nul & start "" "` + exe + `"`,
	}
	cmd.Start()
	return nil
}

// cleanupOldExe removes the previous version left behind by an update.
func cleanupOldExe() {
	if exe, err := currentExe(); err == nil {
		os.Remove(exe + ".old")
	}
}

func currentExe() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return exe, nil
}

func downloadsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return os.TempDir()
	}
	d := filepath.Join(home, "Downloads")
	if st, err := os.Stat(d); err != nil || !st.IsDir() {
		return home
	}
	return d
}

// msgBoxYesNo shows a question and reports whether Yes was chosen.
func msgBoxYesNo(text string) bool {
	owner := mainWnd
	if setWnd != 0 && call(pIsWindowVisible, setWnd) != 0 {
		owner = setWnd
	}
	const mbYesNo, mbIconQuestion, idYes = 0x4, 0x20, 6
	return call(pMessageBox, owner, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16("AShot"))), mbYesNo|mbIconQuestion) == idYes
}

// repaintSettingsIfOpen refreshes the "Check for updates" button while the
// settings window is visible.
func repaintSettingsIfOpen() {
	if setWnd != 0 && call(pIsWindowVisible, setWnd) != 0 {
		repaintSettings(setWnd)
	}
}

// selfIsUpdater reports whether this file was started as an update file.
func selfIsUpdater() bool {
	exe, err := os.Executable()
	return err == nil && isUpdaterName(filepath.Base(exe))
}

// runUpdater replaces the installed AShot.exe with this file, then starts it.
// Run AShot-Setup first: the installed copy is the one this updates.
func runUpdater() {
	self, err := currentExe()
	if err != nil {
		msgBox("The update could not start.\n\n" + err.Error())
		return
	}
	target := installedExe()
	if target == "" {
		msgBox("AShot is not installed on this PC.\n\nRun AShot-Setup first, then run this update.")
		return
	}
	if sameFile(self, target) {
		msgBox(fmt.Sprintf("AShot v%s is already installed and up to date.", appVersion))
		return
	}
	stopAShot()
	tmp := target + ".new"
	if err := copyFile(self, tmp); err != nil {
		msgBox("The update could not be copied.\n\n" + err.Error())
		return
	}
	if err := os.Rename(tmp, target); err != nil {
		os.Remove(tmp)
		msgBox("The update could not be installed. Is AShot still running?\n\n" + err.Error())
		return
	}
	cmd := exec.Command(target)
	cmd.Dir = filepath.Dir(target)
	cmd.Start()
	msgBox(fmt.Sprintf("AShot has been updated to v%s.", appVersion))
}

// installedExe returns the path of the installed AShot.exe, or "".
func installedExe() string {
	var cands []string
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		cands = append(cands, filepath.Join(la, "Programs", "AShot", "AShot.exe"))
	}
	cands = append(cands, startupPath())
	for _, p := range cands {
		if p == "" {
			continue
		}
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// startupPath returns the exe named by the "Start with Windows" entry, or "".
func startupPath() string {
	var k uintptr
	if call(pRegOpenKeyEx, 0x80000001, uintptr(unsafe.Pointer(u16(runKey))), 0, 0x1, uintptr(unsafe.Pointer(&k))) != 0 {
		return ""
	}
	defer call(pRegCloseKey, k)
	var n uint32
	if call(pRegQueryValueEx, k, uintptr(unsafe.Pointer(u16(runName))), 0, 0, 0, uintptr(unsafe.Pointer(&n))) != 0 || n < 2 {
		return ""
	}
	buf := make([]uint16, n/2+1)
	if call(pRegQueryValueEx, k, uintptr(unsafe.Pointer(u16(runName))), 0, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))) != 0 {
		return ""
	}
	return strings.Trim(syscall.UTF16ToString(buf), `" `)
}

// stopAShot closes a running AShot, and ends it if it does not close in time.
func stopAShot() {
	hiddenCmd("taskkill", "/IM", "AShot.exe").Run()
	time.Sleep(2 * time.Second)
	hiddenCmd("taskkill", "/IM", "AShot.exe", "/F").Run()
}

func hiddenCmd(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd
}

// foundUpdate is the newest version seen by the background check. It is set
// before wmUpdateFound is posted to the main window.
var foundUpdate updateInfo

// autoCheckUpdates checks for a new version shortly after start, then once a
// day. After a failed check (no internet, say) it tries again within an hour.
func autoCheckUpdates() {
	time.Sleep(30 * time.Second)
	for {
		wait := 24 * time.Hour
		u, found, err := checkForUpdate()
		if err != nil {
			wait = time.Hour
		} else if found {
			foundUpdate = u
			call(pPostMessage, mainWnd, wmUpdateFound, 0, 0)
		}
		time.Sleep(wait)
	}
}
