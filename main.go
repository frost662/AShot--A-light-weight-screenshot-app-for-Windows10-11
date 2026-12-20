//go:build windows

// AShot - a tiny screenshot tool for Windows 10/11.
// Lives in the tray, uses almost no memory while idle, no dependencies.
package main

import (
	"image"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	clsMain        = "AShotMain"
	wmTray         = wmApp + 1
	wmShowSettings = wmApp + 2
	wmUpdateFound  = wmApp + 3
	wmOCRDone      = wmApp + 4

	hkBase = 1   // hotkey ids 1..3: full screen, region, active window
	hkEsc  = 100 // temporary Esc hotkey while the region overlay is open

	cmdFull     = 1001
	cmdRegion   = 1002
	cmdActive   = 1003
	cmdOpen     = 1004
	cmdSettings = 1005
	cmdExit     = 1006
	cmdUpdate   = 1007
)

var (
	hInst, mainWnd, fontUI, appIcon uintptr
	dpi                             int32 = 96
	wmTaskbarCreated                uint32
	pendingAct                      = -1
)

func init() {
	// Win32 windows belong to the thread that created them.
	runtime.LockOSThread()
}

func main() {
	if selfIsUpdater() {
		runUpdater()
		return
	}
	setDPIAware()
	hInst = call(pGetModuleHandle, 0)

	// One instance only; a second launch just opens Settings in the first.
	_, e := callErr(pCreateMutex, 0, 0, uintptr(unsafe.Pointer(u16(`Local\AShot.SingleInstance`))))
	if e == syscall.ERROR_ALREADY_EXISTS {
		if w := call(pFindWindow, uintptr(unsafe.Pointer(u16(clsMain))), 0); w != 0 {
			call(pPostMessage, w, wmShowSettings, 0, 0)
		}
		return
	}
	cleanupOldExe()

	call(pCoInitializeEx, 0, 2) // needed by the folder picker
	haveConfig := loadConfig()
	applyTheme(cfg.Theme)
	dpi = systemDPI()
	fontUI = call(pCreateFont, uintptr(-(dpi*9)/72), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(u16("Segoe UI"))))
	appIcon = makeIcon()

	registerClass(clsMain, syscall.NewCallback(mainProc), 0, appIcon)
	mainWnd = call(pCreateWindowEx, 0, uintptr(unsafe.Pointer(u16(clsMain))), uintptr(unsafe.Pointer(u16("AShot"))),
		0, 0, 0, 0, 0, 0, 0, hInst, 0)
	if mainWnd == 0 {
		return
	}
	wmTaskbarCreated = uint32(call(pRegisterWindowMessage, uintptr(unsafe.Pointer(u16("TaskbarCreated")))))

	addTray()
	go autoCheckUpdates()
	if bad := registerHotkeys(); len(bad) > 0 {
		balloon("Shortcut already in use", strings.Join(bad, ", "))
	}
	if !haveConfig {
		showSettings() // first run: pick a folder and hotkeys
	}

	var m msg
	for {
		r := int32(call(pGetMessage, uintptr(unsafe.Pointer(&m)), 0, 0, 0))
		if r <= 0 {
			break
		}
		call(pTranslateMessage, uintptr(unsafe.Pointer(&m)))
		call(pDispatchMessage, uintptr(unsafe.Pointer(&m)))
	}
	removeTray()
}

func mainProc(hwnd, m, wp, lp uintptr) uintptr {
	switch uint32(m) {
	case wmHotkey:
		if wp == hkEsc {
			regionEsc()
		} else if rs == nil && wp >= hkBase && wp < hkBase+3 {
			runAction(int(wp - hkBase))
		}
		return 0
	case wmTray:
		switch uint32(lp & 0xFFFF) {
		case wmRButtonUp:
			showMenu()
		case wmLButtonDbl:
			showSettings()
		}
		return 0
	case wmTimer:
		call(pKillTimer, hwnd, 1)
		if a := pendingAct; a >= 0 {
			pendingAct = -1
			runAction(a)
		}
		return 0
	case wmShowSettings:
		showSettings()
		return 0
	case wmOCRDone:
		finishOCR()
		return 0
	case wmUpdateFound:
		// Tell the user once per version, from the UI thread.
		if v := foundUpdate.Version; v != "" && cfg.NotifiedVersion != v {
			cfg.NotifiedVersion = v
			saveConfig()
			balloon("Update available", "AShot v"+v+" is ready. Right-click the tray icon and choose Check for updates to install it.")
		}
		return 0
	case wmDestroy:
		call(pPostQuitMessage, 0)
		return 0
	}
	if wmTaskbarCreated != 0 && uint32(m) == wmTaskbarCreated {
		addTray() // Explorer restarted
		return 0
	}
	return call(pDefWindowProc, hwnd, m, wp, lp)
}

// ---- actions ----

func runAction(a int) {
	switch a {
	case 0:
		captureFull()
	case 1:
		startRegion()
	case 2:
		captureActive()
	}
}

func schedule(a int, ms uintptr) {
	pendingAct = a
	call(pSetTimer, mainWnd, 1, ms, 0)
}

func captureFull() {
	vx, vy, vw, vh := virtualScreen()
	g := newGrab(vx, vy, vw, vh)
	if g == nil {
		return
	}
	g.fromScreen()
	img := g.image(image.Rect(0, 0, int(vw), int(vh)))
	g.free()
	output(img)
}

func captureActive() {
	hw := call(pGetForegroundWindow)
	if hw == 0 || call(pIsIconic, hw) != 0 {
		return
	}
	var r rect
	// Prefer the visible frame (no invisible resize border / shadow on Windows 10+).
	if uint32(call(pDwmGetWindowAttribute, hw, 9, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r))) != 0 {
		call(pGetWindowRect, hw, uintptr(unsafe.Pointer(&r)))
	}
	vx, vy, vw, vh := virtualScreen()
	r.left, r.top = max32(r.left, vx), max32(r.top, vy)
	r.right, r.bottom = min32(r.right, vx+vw), min32(r.bottom, vy+vh)
	g := newGrab(r.left, r.top, r.right-r.left, r.bottom-r.top)
	if g == nil {
		return
	}
	g.fromScreen()
	img := g.image(image.Rect(0, 0, int(g.w), int(g.h)))
	g.free()
	output(img)
}

// output delivers a finished screenshot according to the settings.
func output(img *image.RGBA) {
	var parts []string
	if cfg.SaveFile {
		if cfg.Folder == "" {
			if cfg.Clipboard {
				copyToClipboard(mainWnd, img)
			}
			showSettings() // no folder chosen yet
			return
		}
		p, err := savePNG(cfg.Folder, img)
		if err != nil {
			balloon("Could not save the screenshot", err.Error())
			return
		}
		parts = append(parts, "saved "+filepath.Base(p))
	}
	if cfg.Clipboard {
		if copyToClipboard(mainWnd, img) {
			parts = append(parts, "copied to clipboard")
		} else {
			parts = append(parts, "clipboard unavailable")
		}
	}
	if cfg.Notify && len(parts) > 0 {
		balloon("Screenshot", strings.Join(parts, ", "))
	}
}

// ---- tray icon and menu ----

func trayData() notifyIconData {
	var nd notifyIconData
	nd.cbSize = uint32(unsafe.Sizeof(nd))
	nd.hWnd = mainWnd
	nd.uID = 1
	return nd
}

func addTray() {
	nd := trayData()
	nd.uFlags = nifMessage | nifIcon | nifTip
	nd.uCallbackMessage = wmTray
	nd.hIcon = appIcon
	copy16(nd.szTip[:], "AShot")
	call(pShellNotifyIcon, nimAdd, uintptr(unsafe.Pointer(&nd)))
}

func removeTray() {
	nd := trayData()
	call(pShellNotifyIcon, nimDelete, uintptr(unsafe.Pointer(&nd)))
}

func balloon(title, text string) {
	nd := trayData()
	nd.uFlags = nifInfo
	copy16(nd.szInfoTitle[:], title)
	copy16(nd.szInfo[:], text)
	nd.dwInfoFlags = 0x1 | 0x10 // info icon, no sound
	call(pShellNotifyIcon, nimModify, uintptr(unsafe.Pointer(&nd)))
}

func showMenu() {
	menu := call(pCreatePopupMenu)
	add := func(flags, id uintptr, text string) {
		call(pAppendMenu, menu, flags, id, uintptr(unsafe.Pointer(u16(text))))
	}
	withKey := func(name string, k Hotkey) string {
		if k.VK != 0 {
			return name + "\t" + hotkeyString(k)
		}
		return name
	}
	add(0, cmdFull, withKey("Capture full screen", cfg.Keys[0]))
	add(0, cmdRegion, withKey("Capture region", cfg.Keys[1]))
	add(0, cmdActive, "Capture active window (in 3 seconds)")
	add(0x800, 0, "")
	open := uintptr(0)
	if cfg.Folder == "" {
		open = 0x1 // grayed
	}
	add(open, cmdOpen, "Open screenshots folder")
	add(0, cmdSettings, "Settings...")
	add(0, cmdUpdate, "Check for updates")
	add(0x800, 0, "")
	add(0, cmdExit, "Exit")

	var pt point
	call(pGetCursorPos, uintptr(unsafe.Pointer(&pt)))
	call(pSetForegroundWindow, mainWnd)
	cmd := call(pTrackPopupMenu, menu, 0x100|0x2|0x20, uintptr(pt.x), uintptr(pt.y), 0, mainWnd, 0)
	call(pPostMessage, mainWnd, 0, 0, 0)
	call(pDestroyMenu, menu)

	switch cmd {
	case cmdFull:
		schedule(0, 300) // let the menu finish closing first
	case cmdRegion:
		schedule(1, 300)
	case cmdActive:
		schedule(2, 3000)
	case cmdOpen:
		call(pShellExecute, 0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(cfg.Folder))), 0, 0, 1)
	case cmdSettings:
		showSettings()
	case cmdUpdate:
		checkUpdates()
	case cmdExit:
		call(pDestroyWindow, mainWnd)
	}
}

// ---- setup helpers ----

func registerClass(name string, proc, bg, icon uintptr) {
	wc := wndClassEx{
		lpfnWndProc:   proc,
		hInstance:     hInst,
		hIcon:         icon,
		hIconSm:       icon,
		hCursor:       call(pLoadCursor, 0, 32512), // IDC_ARROW
		hbrBackground: bg,
		lpszClassName: u16(name),
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	call(pRegisterClassEx, uintptr(unsafe.Pointer(&wc)))
}

// Per-monitor DPI awareness keeps capture coordinates in real pixels on mixed-DPI setups.
func setDPIAware() {
	if pSetProcessDpiAwarenessContext.Find() == nil {
		call(pSetProcessDpiAwarenessContext, ^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
		return
	}
	call(pSetProcessDPIAware)
}

func systemDPI() int32 {
	if pGetDpiForSystem.Find() == nil {
		if d := int32(call(pGetDpiForSystem)); d >= 96 {
			return d
		}
	}
	return 96
}
