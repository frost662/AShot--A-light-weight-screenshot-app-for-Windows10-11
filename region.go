//go:build windows

package main

import (
	"bufio"
	"image"
	"image/png"
	"os"
	"runtime/debug"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

// Windows side of the region editor: owns the overlay window, feeds mouse,
// keyboard and paint events to the platform independent editor (editor.go)
// and carries out the actions it asks for.

const clsRegion = "AShotRegion"

var (
	comdlg32         = syscall.NewLazyDLL("comdlg32.dll")
	pGetSaveFileName = comdlg32.NewProc("GetSaveFileNameW")
	pGdiFlush        = gdi32.NewProc("GdiFlush")
)

type openFileName struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

var (
	_ [unsafe.Sizeof(openFileName{}) - 152]byte
	_ [152 - unsafe.Sizeof(openFileName{})]byte
)

type regionState struct {
	hwnd   uintptr
	bright *grab
	ed     *editor
}

var rs *regionState

var regionClassReady bool

func virtualScreen() (x, y, w, h int32) {
	return int32(call(pGetSystemMetrics, 76)), int32(call(pGetSystemMetrics, 77)),
		int32(call(pGetSystemMetrics, 78)), int32(call(pGetSystemMetrics, 79))
}

func startRegion() {
	if rs != nil {
		return
	}
	if !regionClassReady {
		registerClass(clsRegion, syscall.NewCallback(regionProc), 0, 0)
		regionClassReady = true
	}
	vx, vy, vw, vh := virtualScreen()
	g := newGrab(vx, vy, vw, vh)
	if g == nil {
		return
	}
	g.fromScreen()
	cv := &canvas{pix: unsafe.Slice((*byte)(g.bits), int(vw)*int(vh)*4), w: int(vw), h: int(vh)}
	s := &regionState{bright: g, ed: newEditor(cv, int(dpi))}
	rs = s
	hw := call(pCreateWindowEx, wsExTopmost|wsExToolwindow,
		uintptr(unsafe.Pointer(u16(clsRegion))), 0, wsPopup,
		uintptr(vx), uintptr(vy), uintptr(vw), uintptr(vh), 0, 0, hInst, 0)
	if hw == 0 {
		rs = nil
		g.free()
		return
	}
	s.hwnd = hw
	call(pShowWindow, hw, swShow)
	call(pSetForegroundWindow, hw)
	call(pSetFocus, hw)
	// Esc cancels even if the overlay did not get keyboard focus.
	call(pRegisterHotKey, mainWnd, hkEsc, 0, 0x1B)
}

func closeRegion() {
	s := rs
	if s == nil {
		return
	}
	rs = nil
	call(pUnregisterHotKey, mainWnd, hkEsc)
	call(pReleaseCapture)
	call(pDestroyWindow, s.hwnd)
	s.bright.free()
	s.ed = nil
	resetTextCache()
	debug.FreeOSMemory()
}

// regionEsc is the Esc key (delivered as a global hotkey while the overlay is open).
func regionEsc() {
	s := rs
	if s == nil {
		return
	}
	if s.ed.escape() {
		closeRegion()
		return
	}
	s.flush()
}

func (s *regionState) flush() {
	if rs != s {
		return
	}
	if d := s.ed.takeDirty(); !d.empty() {
		r := rect{int32(d.l), int32(d.t), int32(d.r), int32(d.b)}
		call(pInvalidateRect, s.hwnd, uintptr(unsafe.Pointer(&r)), 0)
	}
	if a := s.ed.action; a != actNone {
		s.ed.action = actNone
		s.act(a)
	}
}

func regionProc(hwnd, m, wp, lp uintptr) uintptr {
	s := rs
	if s == nil || hwnd != s.hwnd {
		return call(pDefWindowProc, hwnd, m, wp, lp)
	}
	ed := s.ed
	x, y := int(loWord(lp)), int(hiWord(lp))
	switch uint32(m) {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		s.paint()
		return 0
	case wmSetCursor:
		s.setCursor()
		return 1
	case wmLButtonDown:
		call(pSetCapture, hwnd)
		ed.onDown(x, y, time.Now())
		s.flush()
		return 0
	case wmMouseMove:
		ed.onMove(x, y)
		s.flush()
		return 0
	case wmLButtonUp:
		call(pReleaseCapture)
		ed.onUp()
		s.flush()
		return 0
	case wmRButtonDown:
		closeRegion()
		return 0
	case wmKeyDown, wmSysKeyDown:
		ed.onKey(int(wp), keyDown(0x11), keyDown(0x10))
		s.flush()
		return 0
	case wmChar:
		ed.onChar(rune(wp))
		s.flush()
		return 0
	case 0x020A: // WM_MOUSEWHEEL
		ed.onWheel(int(int16(uint16(wp >> 16))))
		s.flush()
		return 0
	case wmGetDlgCode:
		return dlgcWantAllKey
	}
	return call(pDefWindowProc, hwnd, m, wp, lp)
}

func (s *regionState) setCursor() {
	var pt point
	call(pGetCursorPos, uintptr(unsafe.Pointer(&pt)))
	vx, vy, _, _ := virtualScreen()
	id := [...]uintptr{32512, 32515, 32513, 32646, 32645, 32644, 32642, 32643, 32649}[s.ed.cursorAt(int(pt.x-vx), int(pt.y-vy))]
	call(pSetCursor, call(pLoadCursor, 0, id))
}

func (s *regionState) paint() {
	var ps paintStruct
	hdc := call(pBeginPaint, s.hwnd, uintptr(unsafe.Pointer(&ps)))
	rc := ps.rcPaint
	w, h := int(rc.right-rc.left), int(rc.bottom-rc.top)
	if w > 0 && h > 0 {
		bi := bitmapInfo{hdr: bitmapInfoHeader{width: int32(w), height: -int32(h), planes: 1, bitCount: 32}}
		bi.hdr.size = uint32(unsafe.Sizeof(bi.hdr))
		var bits unsafe.Pointer
		bmp := call(pCreateDIBSection, hdc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
		if bmp != 0 && bits != nil {
			cv := &canvas{pix: unsafe.Slice((*byte)(bits), w*h*4), w: w, h: h, ox: int(rc.left), oy: int(rc.top)}
			s.ed.draw(cv)
			call(pGdiFlush)
			mem := call(pCreateCompatibleDC, hdc)
			old := call(pSelectObject, mem, bmp)
			call(pBitBlt, hdc, uintptr(rc.left), uintptr(rc.top), uintptr(w), uintptr(h), mem, 0, 0, srcCopy)
			call(pSelectObject, mem, old)
			call(pDeleteDC, mem)
		}
		if bmp != 0 {
			call(pDeleteObject, bmp)
		}
	}
	call(pEndPaint, s.hwnd, uintptr(unsafe.Pointer(&ps)))
}

// ---------- actions ----------

func (s *regionState) act(kind int) {
	if kind == actClose {
		closeRegion()
		return
	}
	img := s.ed.render()
	if img == nil {
		return
	}
	switch kind {
	case actOCR:
		closeRegion()
		startOCR(img)
	case actDefault:
		closeRegion()
		output(img)
	case actCopy:
		closeRegion()
		if copyToClipboard(mainWnd, img) && cfg.Notify {
			balloon("Screenshot", "copied to clipboard")
		}
	case actSave:
		if cfg.Folder != "" {
			closeRegion()
			p, err := savePNG(cfg.Folder, img)
			if err != nil {
				balloon("Could not save the screenshot", err.Error())
			} else if cfg.Notify {
				balloon("Screenshot", "saved "+baseName(p))
			}
			return
		}
		fallthrough // no folder chosen yet: ask where to save
	case actSaveAs:
		p := s.askSavePath()
		if p == "" {
			return // cancelled: stay in the editor
		}
		closeRegion()
		if err := writePNG(p, img); err != nil {
			balloon("Could not save the screenshot", err.Error())
		} else if cfg.Notify {
			balloon("Screenshot", "saved "+baseName(p))
		}
	}
}

func baseName(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '\\' || p[i] == '/' {
			return p[i+1:]
		}
	}
	return p
}

func writePNG(path string, img *image.RGBA) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(f, 1<<16)
	err = png.Encode(bw, img)
	if err == nil {
		err = bw.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

func (s *regionState) askSavePath() string {
	// The global Esc hotkey would swallow Esc inside the dialog.
	call(pUnregisterHotKey, mainWnd, hkEsc)
	defer func() {
		if rs != nil {
			call(pRegisterHotKey, mainWnd, hkEsc, 0, 0x1B)
		}
	}()

	file := make([]uint16, 1024)
	copy(file, utf16.Encode([]rune("Screenshot_"+time.Now().Format("2006-01-02_15-04-05")+".png")))
	filter := utf16.Encode([]rune("PNG image (*.png)\x00*.png\x00\x00"))
	ofn := openFileName{
		hwndOwner:    s.hwnd,
		lpstrFilter:  &filter[0],
		nFilterIndex: 1,
		lpstrFile:    &file[0],
		nMaxFile:     uint32(len(file)),
		lpstrTitle:   u16("Save screenshot"),
		lpstrDefExt:  u16("png"),
		flags:        0x2 | 0x8 | 0x800, // overwrite prompt, keep working dir, path must exist
	}
	if cfg.Folder != "" {
		ofn.lpstrInitialDir = u16(cfg.Folder)
	}
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	if call(pGetSaveFileName, uintptr(unsafe.Pointer(&ofn))) == 0 {
		return ""
	}
	return syscall.UTF16ToString(file)
}

func min32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

func max32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}
