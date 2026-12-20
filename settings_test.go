//go:build !windows

package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"testing"
)

func TestSettingsRender(t *testing.T) {
	keyNameFn = func(vk uint32) string { return string(rune(vk)) }
	for th := 0; th < 2; th++ {
		for page := 0; page < 2; page++ {
			applyTheme(th)
			m := newSetModel(1.25)
			m.page = page
			m.folder = `C:\Users\Frost\Pictures\screen`
			m.toggles = [5]bool{true, true, true, true, false}
			m.keys = [3]Hotkey{{0, 0}, {hkCtrl | hkShift, 'Z'}, {0, 0}}
			m.theme = th
			m.capture = -1
			if page == 0 {
				m.capture = 2
				m.hover = idFolder
			} else {
				m.hover = idTog0 + 1
			}
			c := newCanvas(m.W, m.H, 0, 0)
			m.draw(c)
			img := image.NewRGBA(image.Rect(0, 0, m.W, m.H))
			for y := 0; y < m.H; y++ {
				for x := 0; x < m.W; x++ {
					p := c.pix[(y*m.W+x)*4:]
					o := img.PixOffset(x, y)
					img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = p[2], p[1], p[0], 255
				}
			}
			f, _ := os.Create(fmt.Sprintf("/tmp/set_%d_%d.png", th, page))
			png.Encode(f, img)
			f.Close()
		}
	}
	applyTheme(0)
}
