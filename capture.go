//go:build windows

package main

import (
	"bufio"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"time"
	"unsafe"
)

// grab is an off-screen 32-bit DIB that mirrors a rectangle of the desktop.
type grab struct {
	dc, bmp, old uintptr
	bits         unsafe.Pointer
	x, y, w, h   int32
}

func newGrab(x, y, w, h int32) *grab {
	if w <= 0 || h <= 0 {
		return nil
	}
	sdc := call(pGetDC, 0)
	defer call(pReleaseDC, 0, sdc)

	g := &grab{x: x, y: y, w: w, h: h}
	g.dc = call(pCreateCompatibleDC, sdc)
	bi := bitmapInfo{hdr: bitmapInfoHeader{width: w, height: -h, planes: 1, bitCount: 32}}
	bi.hdr.size = uint32(unsafe.Sizeof(bi.hdr))
	g.bmp = call(pCreateDIBSection, sdc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&g.bits)), 0, 0)
	if g.bmp == 0 || g.bits == nil {
		call(pDeleteDC, g.dc)
		return nil
	}
	g.old = call(pSelectObject, g.dc, g.bmp)
	return g
}

func (g *grab) free() {
	if g == nil {
		return
	}
	call(pSelectObject, g.dc, g.old)
	call(pDeleteObject, g.bmp)
	call(pDeleteDC, g.dc)
}

// fromScreen copies the desktop rectangle into the grab, optionally with the mouse cursor.
func (g *grab) fromScreen(cursor bool) {
	sdc := call(pGetDC, 0)
	call(pBitBlt, g.dc, 0, 0, uintptr(g.w), uintptr(g.h), sdc, uintptr(g.x), uintptr(g.y), srcCopy|captureBlt)
	call(pReleaseDC, 0, sdc)
	if cursor {
		g.drawCursor()
	}
}

func (g *grab) drawCursor() {
	ci := cursorInfo{cbSize: uint32(unsafe.Sizeof(cursorInfo{}))}
	if call(pGetCursorInfo, uintptr(unsafe.Pointer(&ci))) == 0 || ci.flags&1 == 0 {
		return
	}
	var ii iconInfo
	if call(pGetIconInfo, ci.hCursor, uintptr(unsafe.Pointer(&ii))) == 0 {
		return
	}
	call(pDrawIconEx, g.dc,
		uintptr(ci.pt.x-int32(ii.xHotspot)-g.x),
		uintptr(ci.pt.y-int32(ii.yHotspot)-g.y),
		ci.hCursor, 0, 0, 0, 0, 3)
	if ii.hbmMask != 0 {
		call(pDeleteObject, ii.hbmMask)
	}
	if ii.hbmColor != 0 {
		call(pDeleteObject, ii.hbmColor)
	}
}

// dimmed returns a copy of the grab at roughly 60% brightness (used behind the selection).
func (g *grab) dimmed() *grab {
	d := newGrab(g.x, g.y, g.w, g.h)
	if d == nil {
		return nil
	}
	n := int(g.w) * int(g.h)
	src := unsafe.Slice((*uint32)(g.bits), n)
	dst := unsafe.Slice((*uint32)(d.bits), n)
	for i, v := range src {
		dst[i] = ((v >> 1) & 0x007F7F7F) + ((v >> 3) & 0x001F1F1F)
	}
	return d
}

// image copies a sub-rectangle (in grab coordinates) into an opaque RGBA image.
func (g *grab) image(r image.Rectangle) *image.RGBA {
	r = r.Intersect(image.Rect(0, 0, int(g.w), int(g.h)))
	img := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	src := unsafe.Slice((*byte)(g.bits), int(g.w)*int(g.h)*4)
	stride := int(g.w) * 4
	for y := 0; y < r.Dy(); y++ {
		s := src[(r.Min.Y+y)*stride+r.Min.X*4:]
		d := img.Pix[y*img.Stride : y*img.Stride+r.Dx()*4]
		s = s[:len(d)]
		for i := 0; i < len(d); i += 4 {
			d[i], d[i+1], d[i+2], d[i+3] = s[i+2], s[i+1], s[i], 255
		}
	}
	return img
}

func savePNG(dir string, img *image.RGBA) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := "Screenshot_" + time.Now().Format("2006-01-02_15-04-05")
	for i := 1; ; i++ {
		name := base + ".png"
		if i > 1 {
			name = base + "_" + strconv.Itoa(i) + ".png"
		}
		path := filepath.Join(dir, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", err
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
			return "", err
		}
		return path, nil
	}
}

// copyToClipboard puts the image on the clipboard as a plain 24-bit DIB, which
// every Windows app understands (Paint, Office, browsers, chat apps).
func copyToClipboard(owner uintptr, img *image.RGBA) bool {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	stride := (w*3 + 3) &^ 3
	total := 40 + stride*h

	hMem := call(pGlobalAlloc, 0x2 /* GMEM_MOVEABLE */, uintptr(total))
	if hMem == 0 {
		return false
	}
	p := call(pGlobalLock, hMem)
	if p == 0 {
		call(pGlobalFree, hMem)
		return false
	}
	buf := unsafe.Slice((*byte)(toPtr(p)), total)
	hdr := (*bitmapInfoHeader)(unsafe.Pointer(&buf[0]))
	*hdr = bitmapInfoHeader{size: 40, width: int32(w), height: int32(h), planes: 1, bitCount: 24}
	for y := 0; y < h; y++ {
		s := img.Pix[(h-1-y)*img.Stride:]
		d := buf[40+y*stride:]
		for x := 0; x < w; x++ {
			d[x*3], d[x*3+1], d[x*3+2] = s[x*4+2], s[x*4+1], s[x*4]
		}
	}
	call(pGlobalUnlock, hMem)

	opened := false
	for i := 0; i < 10 && !opened; i++ {
		opened = call(pOpenClipboard, owner) != 0
		if !opened {
			time.Sleep(25 * time.Millisecond)
		}
	}
	if !opened {
		call(pGlobalFree, hMem)
		return false
	}
	call(pEmptyClipboard)
	ok := call(pSetClipboardData, cfDIB, hMem) != 0
	if !ok {
		call(pGlobalFree, hMem)
	}
	call(pCloseClipboard)
	return ok
}
