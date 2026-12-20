//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var pGetClipboardData = user32.NewProc("GetClipboardData")

const cfUnicodeText = 13

func init() { clipboardTextFn = readClipboardText }

// readClipboardText returns the text on the clipboard (CF_UNICODETEXT).
func readClipboardText() string {
	if call(pOpenClipboard, mainWnd) == 0 {
		return ""
	}
	defer call(pCloseClipboard)
	h := call(pGetClipboardData, cfUnicodeText)
	if h == 0 {
		return ""
	}
	p := call(pGlobalLock, h)
	if p == 0 {
		return ""
	}
	defer call(pGlobalUnlock, h)

	ptr := toPtr(p)
	var out []uint16
	for i := 0; ; i++ {
		c := *(*uint16)(unsafe.Add(ptr, i*2))
		if c == 0 {
			break
		}
		out = append(out, c)
	}
	return syscall.UTF16ToString(out)
}
