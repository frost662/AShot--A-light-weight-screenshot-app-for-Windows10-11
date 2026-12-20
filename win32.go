//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// Everything here talks to Win32 directly through the standard library, so the
// program has no third-party dependencies and no cgo.

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	pRegisterClassEx               = user32.NewProc("RegisterClassExW")
	pCreateWindowEx                = user32.NewProc("CreateWindowExW")
	pDefWindowProc                 = user32.NewProc("DefWindowProcW")
	pDestroyWindow                 = user32.NewProc("DestroyWindow")
	pShowWindow                    = user32.NewProc("ShowWindow")
	pIsWindowVisible               = user32.NewProc("IsWindowVisible")
	pGetMessage                    = user32.NewProc("GetMessageW")
	pTranslateMessage              = user32.NewProc("TranslateMessage")
	pDispatchMessage               = user32.NewProc("DispatchMessageW")
	pPostMessage                   = user32.NewProc("PostMessageW")
	pPostQuitMessage               = user32.NewProc("PostQuitMessage")
	pSendMessage                   = user32.NewProc("SendMessageW")
	pIsDialogMessage               = user32.NewProc("IsDialogMessageW")
	pGetNextDlgTabItem             = user32.NewProc("GetNextDlgTabItem")
	pRegisterHotKey                = user32.NewProc("RegisterHotKey")
	pUnregisterHotKey              = user32.NewProc("UnregisterHotKey")
	pSetTimer                      = user32.NewProc("SetTimer")
	pKillTimer                     = user32.NewProc("KillTimer")
	pGetDC                         = user32.NewProc("GetDC")
	pReleaseDC                     = user32.NewProc("ReleaseDC")
	pGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	pSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	pLoadCursor                    = user32.NewProc("LoadCursorW")
	pSetCursor                     = user32.NewProc("SetCursor")
	pGetCursorInfo                 = user32.NewProc("GetCursorInfo")
	pGetCursorPos                  = user32.NewProc("GetCursorPos")
	pDrawIconEx                    = user32.NewProc("DrawIconEx")
	pGetIconInfo                   = user32.NewProc("GetIconInfo")
	pCreateIconIndirect            = user32.NewProc("CreateIconIndirect")
	pGetForegroundWindow           = user32.NewProc("GetForegroundWindow")
	pSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	pGetWindowRect                 = user32.NewProc("GetWindowRect")
	pGetClientRect                 = user32.NewProc("GetClientRect")
	pIsIconic                      = user32.NewProc("IsIconic")
	pSetFocus                      = user32.NewProc("SetFocus")
	pGetFocus                      = user32.NewProc("GetFocus")
	pInvalidateRect                = user32.NewProc("InvalidateRect")
	pBeginPaint                    = user32.NewProc("BeginPaint")
	pEndPaint                      = user32.NewProc("EndPaint")
	pFillRect                      = user32.NewProc("FillRect")
	pFrameRect                     = user32.NewProc("FrameRect")
	pDrawText                      = user32.NewProc("DrawTextW")
	pSetCapture                    = user32.NewProc("SetCapture")
	pReleaseCapture                = user32.NewProc("ReleaseCapture")
	pOpenClipboard                 = user32.NewProc("OpenClipboard")
	pCloseClipboard                = user32.NewProc("CloseClipboard")
	pEmptyClipboard                = user32.NewProc("EmptyClipboard")
	pSetClipboardData              = user32.NewProc("SetClipboardData")
	pCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	pAppendMenu                    = user32.NewProc("AppendMenuW")
	pTrackPopupMenu                = user32.NewProc("TrackPopupMenu")
	pDestroyMenu                   = user32.NewProc("DestroyMenu")
	pGetKeyState                   = user32.NewProc("GetKeyState")
	pMapVirtualKey                 = user32.NewProc("MapVirtualKeyW")
	pGetKeyNameText                = user32.NewProc("GetKeyNameTextW")
	pMessageBox                    = user32.NewProc("MessageBoxW")
	pRegisterWindowMessage         = user32.NewProc("RegisterWindowMessageW")
	pFindWindow                    = user32.NewProc("FindWindowW")
	pGetWindowText                 = user32.NewProc("GetWindowTextW")
	pSetWindowText                 = user32.NewProc("SetWindowTextW")
	pGetWindowTextLength           = user32.NewProc("GetWindowTextLengthW")
	pAdjustWindowRectEx            = user32.NewProc("AdjustWindowRectEx")
	pGetSysColor                   = user32.NewProc("GetSysColor")
	pGetSysColorBrush              = user32.NewProc("GetSysColorBrush")

	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
	pCreateDIBSection       = gdi32.NewProc("CreateDIBSection")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pCreateBitmap           = gdi32.NewProc("CreateBitmap")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pBitBlt                 = gdi32.NewProc("BitBlt")
	pCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	pSetBkMode              = gdi32.NewProc("SetBkMode")
	pSetTextColor           = gdi32.NewProc("SetTextColor")
	pTextOut                = gdi32.NewProc("TextOutW")
	pGetTextExtentPoint32   = gdi32.NewProc("GetTextExtentPoint32W")
	pCreateFont             = gdi32.NewProc("CreateFontW")
	pSetViewportOrgEx       = gdi32.NewProc("SetViewportOrgEx")

	pGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
	pCreateMutex     = kernel32.NewProc("CreateMutexW")
	pGlobalAlloc     = kernel32.NewProc("GlobalAlloc")
	pGlobalLock      = kernel32.NewProc("GlobalLock")
	pGlobalUnlock    = kernel32.NewProc("GlobalUnlock")
	pGlobalFree      = kernel32.NewProc("GlobalFree")

	pShellNotifyIcon     = shell32.NewProc("Shell_NotifyIconW")
	pSHBrowseForFolder   = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDList = shell32.NewProc("SHGetPathFromIDListW")
	pShellExecute        = shell32.NewProc("ShellExecuteW")

	pCoInitializeEx = ole32.NewProc("CoInitializeEx")
	pCoTaskMemFree  = ole32.NewProc("CoTaskMemFree")

	pDwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")

	pRegCreateKeyEx  = advapi32.NewProc("RegCreateKeyExW")
	pRegOpenKeyEx    = advapi32.NewProc("RegOpenKeyExW")
	pRegSetValueEx   = advapi32.NewProc("RegSetValueExW")
	pRegQueryValueEx = advapi32.NewProc("RegQueryValueExW")
	pRegDeleteValue  = advapi32.NewProc("RegDeleteValueW")
	pRegCloseKey     = advapi32.NewProc("RegCloseKey")
)

// Window messages.
const (
	wmDestroy      = 0x0002
	wmSetFocus     = 0x0007
	wmKillFocus    = 0x0008
	wmPaint        = 0x000F
	wmClose        = 0x0010
	wmEraseBkgnd   = 0x0014
	wmSetCursor    = 0x0020
	wmSetFont      = 0x0030
	wmGetDlgCode   = 0x0087
	wmKeyDown      = 0x0100
	wmKeyUp        = 0x0101
	wmChar         = 0x0102
	wmSysKeyDown   = 0x0104
	wmSysKeyUp     = 0x0105
	wmSysChar      = 0x0106
	wmCommand      = 0x0111
	wmTimer        = 0x0113
	wmMouseMove    = 0x0200
	wmLButtonDown  = 0x0201
	wmLButtonUp    = 0x0202
	wmLButtonDbl   = 0x0203
	wmRButtonDown  = 0x0204
	wmRButtonUp    = 0x0205
	wmHotkey       = 0x0312
	wmApp          = 0x8000
	bmGetCheck     = 0x00F0
	bmSetCheck     = 0x00F1
	dlgcWantAllKey = 0x0004
)

// Styles.
const (
	wsPopup        = 0x80000000
	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsTabstop      = 0x00010000
	wsCaption      = 0x00C00000
	wsSysmenu      = 0x00080000
	wsMinimizebox  = 0x00020000
	wsExTopmost    = 0x00000008
	wsExToolwindow = 0x00000080
	wsExClientEdge = 0x00000200
	bsAutoCheckbox = 0x00000003
	bsPushButton   = 0x00000000
	bsDefPushBtn   = 0x00000001
	esAutoHScroll  = 0x00000080
	ssCenterImage  = 0x00000200
)

// GDI / misc.
const (
	srcCopy    = 0x00CC0020
	captureBlt = 0x40000000
	swHide     = 0
	swShow     = 5
	swRestore  = 9

	modAlt      = 0x1
	modControl  = 0x2
	modShift    = 0x4
	modNoRepeat = 0x4000

	nimAdd     = 0
	nimModify  = 1
	nimDelete  = 2
	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4
	nifInfo    = 0x10

	cfDIB = 8
)

type point struct{ x, y int32 }
type rect struct{ left, top, right, bottom int32 }
type size struct{ cx, cy int32 }

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	_       uint32
}

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rect
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

type bitmapInfo struct {
	hdr    bitmapInfoHeader
	colors [1]uint32
}

type cursorInfo struct {
	cbSize  uint32
	flags   uint32
	hCursor uintptr
	pt      point
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

type notifyIconData struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type browseInfo struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

// Compile-time checks that the structs above match the 64-bit Win32 layouts.
// Each pair only compiles when the size is exactly right.
var (
	_ [unsafe.Sizeof(notifyIconData{}) - 976]byte
	_ [976 - unsafe.Sizeof(notifyIconData{})]byte
	_ [unsafe.Sizeof(wndClassEx{}) - 80]byte
	_ [80 - unsafe.Sizeof(wndClassEx{})]byte
	_ [unsafe.Sizeof(msg{}) - 48]byte
	_ [48 - unsafe.Sizeof(msg{})]byte
	_ [unsafe.Sizeof(paintStruct{}) - 72]byte
	_ [72 - unsafe.Sizeof(paintStruct{})]byte
	_ [unsafe.Sizeof(cursorInfo{}) - 24]byte
	_ [24 - unsafe.Sizeof(cursorInfo{})]byte
	_ [unsafe.Sizeof(iconInfo{}) - 32]byte
	_ [32 - unsafe.Sizeof(iconInfo{})]byte
	_ [unsafe.Sizeof(browseInfo{}) - 64]byte
	_ [64 - unsafe.Sizeof(browseInfo{})]byte
	_ [unsafe.Sizeof(bitmapInfoHeader{}) - 40]byte
	_ [40 - unsafe.Sizeof(bitmapInfoHeader{})]byte
)

// call invokes a Win32 function and returns its primary result. The
// uintptrescapes directive keeps any pointer that was converted to uintptr in
// the argument list alive and in place until the call returns.
//
//go:uintptrescapes
func call(p *syscall.LazyProc, a ...uintptr) uintptr {
	r, _, _ := p.Call(a...)
	return r
}

//go:uintptrescapes
func callErr(p *syscall.LazyProc, a ...uintptr) (uintptr, syscall.Errno) {
	r, _, e := p.Call(a...)
	en, _ := e.(syscall.Errno)
	return r, en
}

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

// toPtr turns an address returned by Windows (not Go memory) into a pointer.
func toPtr(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

func rgb(r, g, b uint8) uintptr { return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16 }

func loWord(v uintptr) int32 { return int32(int16(v & 0xFFFF)) }
func hiWord(v uintptr) int32 { return int32(int16((v >> 16) & 0xFFFF)) }

func copy16(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}
