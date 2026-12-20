//go:build windows

package main

import (
	"bytes"
	_ "embed"
	"image/png"
	"unsafe"
)

//go:embed logo.png
var logoPNG []byte

// makeIcon builds the tray and window icon from the embedded logo, scaled
// down to 48x48 with straight alpha.
func makeIcon() uintptr {
	src, err := png.Decode(bytes.NewReader(logoPNG))
	if err != nil {
		return 0
	}
	const n = 48
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	pix := make([]byte, n*n*4) // BGRA
	for y := 0; y < n; y++ {
		y0, y1 := y*sh/n, (y+1)*sh/n
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < n; x++ {
			x0, x1 := x*sw/n, (x+1)*sw/n
			if x1 <= x0 {
				x1 = x0 + 1
			}
			// Average the source block. RGBA() gives premultiplied 16-bit values.
			var sr, sg, sb, sa, cnt uint64
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					r, g, bl, a := src.At(b.Min.X+xx, b.Min.Y+yy).RGBA()
					sr += uint64(r)
					sg += uint64(g)
					sb += uint64(bl)
					sa += uint64(a)
					cnt++
				}
			}
			if sa == 0 {
				continue
			}
			o := (y*n + x) * 4
			pix[o+0] = byte(float64(sb)/float64(sa)*255 + 0.5)
			pix[o+1] = byte(float64(sg)/float64(sa)*255 + 0.5)
			pix[o+2] = byte(float64(sr)/float64(sa)*255 + 0.5)
			pix[o+3] = byte(float64(sa)/float64(cnt)/65535*255 + 0.5)
		}
	}
	// 1-bit mask: rows padded to 16 bits. All zero, so the alpha channel decides.
	mask := make([]byte, n*((n+15)/16*2))
	color := call(pCreateBitmap, n, n, 1, 32, uintptr(unsafe.Pointer(&pix[0])))
	mono := call(pCreateBitmap, n, n, 1, 1, uintptr(unsafe.Pointer(&mask[0])))
	ii := iconInfo{fIcon: 1, hbmMask: mono, hbmColor: color}
	ico := call(pCreateIconIndirect, uintptr(unsafe.Pointer(&ii)))
	call(pDeleteObject, color)
	call(pDeleteObject, mono)
	return ico
}
