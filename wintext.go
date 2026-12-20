//go:build windows

package main

import (
	"strings"
	"unsafe"
)

func init() { textRaster = winText }

// winText rasterises text with GDI (grey-scale anti-aliasing) into a coverage mask.
func winText(s string, px int, bold bool, font int) *tmask {
	faces := [3]string{"Segoe UI", "Georgia", "Consolas"}
	weight := uintptr(400)
	if bold {
		weight = 700
	}
	hf := call(pCreateFont, uintptr(-px), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 4, 0,
		uintptr(unsafe.Pointer(u16(faces[font%3]))))
	dc := call(pCreateCompatibleDC, 0)
	oldF := call(pSelectObject, dc, hf)
	defer func() {
		call(pSelectObject, dc, oldF)
		call(pDeleteObject, hf)
		call(pDeleteDC, dc)
	}()

	measure := func(line string) int32 {
		if line == "" {
			return 0
		}
		u := u16(line)
		n := 0
		for p := unsafe.Pointer(u); *(*uint16)(p) != 0; p = unsafe.Add(p, 2) {
			n++
		}
		var sz size
		call(pGetTextExtentPoint32, dc, uintptr(unsafe.Pointer(u)), uintptr(n), uintptr(unsafe.Pointer(&sz)))
		return sz.cx
	}

	var ref size
	call(pGetTextExtentPoint32, dc, uintptr(unsafe.Pointer(u16("Ag"))), 2, uintptr(unsafe.Pointer(&ref)))
	lh := int(ref.cy)
	if lh <= 0 {
		lh = px * 5 / 4
	}
	lines := strings.Split(s, "\n")
	w := 0
	for _, l := range lines {
		if m := int(measure(l)); m > w {
			w = m
		}
	}
	h := lh * len(lines)
	if w <= 0 {
		return &tmask{w: 0, h: h, lh: lh}
	}

	bi := bitmapInfo{hdr: bitmapInfoHeader{width: int32(w), height: -int32(h), planes: 1, bitCount: 32}}
	bi.hdr.size = uint32(unsafe.Sizeof(bi.hdr))
	var bits unsafe.Pointer
	bmp := call(pCreateDIBSection, dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return &tmask{w: 0, h: h, lh: lh}
	}
	oldB := call(pSelectObject, dc, bmp)
	call(pSetBkMode, dc, 1)
	call(pSetTextColor, dc, 0xFFFFFF)
	for i, l := range lines {
		if l == "" {
			continue
		}
		u := u16(l)
		n := 0
		for p := unsafe.Pointer(u); *(*uint16)(p) != 0; p = unsafe.Add(p, 2) {
			n++
		}
		call(pTextOut, dc, 0, uintptr(i*lh), uintptr(unsafe.Pointer(u)), uintptr(n))
	}
	call(pGdiFlush)
	m := &tmask{w: w, h: h, lh: lh, a: make([]byte, w*h)}
	pixels := unsafe.Slice((*byte)(bits), w*h*4)
	for i := range m.a {
		m.a[i] = pixels[i*4+1]
	}
	call(pSelectObject, dc, oldB)
	call(pDeleteObject, bmp)
	return m
}
