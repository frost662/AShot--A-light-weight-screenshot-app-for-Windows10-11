//go:build windows

package main

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// Windows host for the settings window. The layout and drawing live in
// settingsui.go. This window is borderless and custom drawn; its header
// drags the window and its close button cancels.

const (
	clsSettings   = "AShotSettings"
	wmNcHitTest   = 0x0084
	wmMouseLeave  = 0x02A3
	wsExAppWindow = 0x00040000
	tmeLeave      = 0x00000002
)

var (
	setWnd           uintptr
	setM             *setModel
	pTrackMouseEvent = user32.NewProc("TrackMouseEvent")
)

type trackMouseEvent struct {
	size      uint32
	flags     uint32
	hwnd      uintptr
	hoverTime uint32
}

func init() { keyNameFn = keyName }

func createSettings() {
	registerClass(clsSettings, syscall.NewCallback(settingsProc), 0, appIcon)
	setM = newSetModel(float32(dpi) / 96)
	w, h := int32(setM.W), int32(setM.H)
	sx, sy := int32(call(pGetSystemMetrics, 0)), int32(call(pGetSystemMetrics, 1))
	setWnd = call(pCreateWindowEx, wsExAppWindow, uintptr(unsafe.Pointer(u16(clsSettings))),
		uintptr(unsafe.Pointer(u16("AShot Settings"))), wsPopup,
		uintptr((sx-w)/2), uintptr((sy-h)/2), uintptr(w), uintptr(h), 0, 0, hInst, 0)
}

// loadSettingsModel copies the saved configuration into the settings window.
func loadSettingsModel(m *setModel) {
	m.folder = cfg.Folder
	m.toggles = [4]bool{cfg.SaveFile, cfg.Clipboard, cfg.Notify, startupEnabled()}
	m.keys = cfg.Keys
	m.theme = cfg.Theme
	m.page, m.capture, m.hover = 0, -1, 0
}

func showSettings() {
	if setWnd == 0 {
		createSettings()
		if setWnd == 0 {
			return
		}
	}
	if call(pIsWindowVisible, setWnd) != 0 {
		call(pSetForegroundWindow, setWnd)
		return
	}
	// The global hotkeys are released while the window is open so that an
	// existing combination can be recorded in a key box.
	unregisterHotkeys()
	loadSettingsModel(setM)
	applyTheme(setM.theme)
	call(pShowWindow, setWnd, swShow)
	call(pSetForegroundWindow, setWnd)
	call(pInvalidateRect, setWnd, 0, 0)
}

func hideSettings() {
	call(pShowWindow, setWnd, swHide)
	applyTheme(cfg.Theme) // undoes an unsaved theme preview
	if bad := registerHotkeys(); len(bad) > 0 {
		msgBox("These shortcuts are already used by another program, so they are not active:\n\n" + strings.Join(bad, "\n"))
	}
}

func applySettings() {
	m := setM
	if p := m.problem(); p != "" {
		msgBox(p)
		return
	}
	folder := strings.TrimSpace(m.folder)
	if m.toggles[0] {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			msgBox("That folder can't be used:\n\n" + err.Error())
			return
		}
	}
	cfg.Folder = folder
	cfg.SaveFile, cfg.Clipboard, cfg.Notify = m.toggles[0], m.toggles[1], m.toggles[2]
	cfg.Keys = m.keys
	cfg.Theme = m.theme
	if err := saveConfig(); err != nil {
		msgBox("Settings are active but could not be saved to disk:\n\n" + err.Error())
	}
	setStartup(m.toggles[3])
	hideSettings()
}

func settingsProc(hwnd, msg, wp, lp uintptr) uintptr {
	m := setM
	switch uint32(msg) {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		paintSettings(hwnd)
		return 0
	case wmNcHitTest:
		// The header drags the window, except where a control sits.
		var wr rect
		call(pGetWindowRect, hwnd, uintptr(unsafe.Pointer(&wr)))
		x := int(loWord(lp)) - int(wr.left)
		y := int(hiWord(lp)) - int(wr.top)
		if y >= 0 && y < m.P(56) && m.hitTest(x, y) == 0 {
			return 2 // HTCAPTION
		}
		return 1 // HTCLIENT
	case wmMouseMove:
		tm := trackMouseEvent{flags: tmeLeave, hwnd: hwnd}
		tm.size = uint32(unsafe.Sizeof(tm))
		call(pTrackMouseEvent, uintptr(unsafe.Pointer(&tm)))
		if m.move(int(loWord(lp)), int(hiWord(lp))) {
			repaintSettings(hwnd)
		}
		return 0
	case wmMouseLeave:
		if m.hover != 0 {
			m.hover = 0
			repaintSettings(hwnd)
		}
		return 0
	case wmLButtonDown:
		handleSetAction(m.down(int(loWord(lp)), int(hiWord(lp))))
		afterSetInput(hwnd)
		return 0
	case wmKeyDown, wmSysKeyDown:
		handleSetAction(m.key(uint32(wp), keyDown(0x11), keyDown(0x12), keyDown(0x10)))
		afterSetInput(hwnd)
		return 0
	case wmClose:
		hideSettings()
		return 0
	}
	return call(pDefWindowProc, hwnd, msg, wp, lp)
}

// afterSetInput repaints and applies a theme change straight away, so the
// user sees it before saving.
func afterSetInput(hwnd uintptr) {
	applyTheme(setM.theme)
	repaintSettings(hwnd)
}

func repaintSettings(hwnd uintptr) {
	call(pInvalidateRect, hwnd, 0, 0)
}

func handleSetAction(a int) {
	switch a {
	case sBrowse:
		pickFolder()
	case sSave:
		applySettings()
	case sCancel:
		hideSettings()
	case sUpdate:
		checkUpdates()
	}
}

func paintSettings(hwnd uintptr) {
	var ps paintStruct
	hdc := call(pBeginPaint, hwnd, uintptr(unsafe.Pointer(&ps)))
	w, h := setM.W, setM.H
	bi := bitmapInfo{hdr: bitmapInfoHeader{width: int32(w), height: -int32(h), planes: 1, bitCount: 32}}
	bi.hdr.size = uint32(unsafe.Sizeof(bi.hdr))
	var bits unsafe.Pointer
	bmp := call(pCreateDIBSection, hdc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp != 0 && bits != nil {
		cv := &canvas{pix: unsafe.Slice((*byte)(bits), w*h*4), w: w, h: h}
		setM.checking = updateBusy.Load()
		setM.draw(cv)
		call(pGdiFlush)
		mem := call(pCreateCompatibleDC, hdc)
		old := call(pSelectObject, mem, bmp)
		call(pBitBlt, hdc, 0, 0, uintptr(w), uintptr(h), mem, 0, 0, srcCopy)
		call(pSelectObject, mem, old)
		call(pDeleteDC, mem)
	}
	if bmp != 0 {
		call(pDeleteObject, bmp)
	}
	call(pEndPaint, hwnd, uintptr(unsafe.Pointer(&ps)))
}

func pickFolder() {
	var disp [260]uint16
	bi := browseInfo{
		hwndOwner:      setWnd,
		pszDisplayName: &disp[0],
		lpszTitle:      u16("Choose where screenshots are saved"),
		ulFlags:        0x1 | 0x40, // folders only, new-style dialog
	}
	pidl := call(pSHBrowseForFolder, uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return
	}
	var path [1024]uint16
	if call(pSHGetPathFromIDList, pidl, uintptr(unsafe.Pointer(&path[0]))) != 0 {
		setM.folder = syscall.UTF16ToString(path[:])
	}
	call(pCoTaskMemFree, pidl)
}

func msgBox(text string) {
	owner := mainWnd
	if setWnd != 0 && call(pIsWindowVisible, setWnd) != 0 {
		owner = setWnd
	}
	call(pMessageBox, owner, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16("AShot"))), 0x30)
}

func keyDown(vk uintptr) bool { return int16(call(pGetKeyState, vk)) < 0 }

func keyName(vk uint32) string {
	if vk == 0x2C {
		return "Print Screen"
	}
	lp := call(pMapVirtualKey, uintptr(vk), 0) << 16
	switch vk {
	case 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x2D, 0x2E, 0x6F, 0x90:
		lp |= 1 << 24 // extended keys
	}
	var buf [64]uint16
	n := call(pGetKeyNameText, lp, uintptr(unsafe.Pointer(&buf[0])), 64)
	if n == 0 {
		return "0x" + strconv.FormatUint(uint64(vk), 16)
	}
	return syscall.UTF16ToString(buf[:n])
}

// ---- global hotkey registration ----

func registerHotkeys() (failed []string) {
	for i, k := range cfg.Keys {
		if k.VK == 0 {
			continue
		}
		if call(pRegisterHotKey, mainWnd, uintptr(hkBase+i), uintptr(k.Mods|modNoRepeat), uintptr(k.VK)) == 0 {
			failed = append(failed, actionNames[i]+"  ("+hotkeyString(k)+")")
		}
	}
	return failed
}

func unregisterHotkeys() {
	for i := range cfg.Keys {
		call(pUnregisterHotKey, mainWnd, uintptr(hkBase+i))
	}
}
