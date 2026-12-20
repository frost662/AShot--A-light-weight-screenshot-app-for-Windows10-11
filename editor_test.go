//go:build !windows

package main

import (
	"image/png"
	"os"
	"testing"
	"time"
)

func init() {
	// Stand-in text rasteriser: solid blocks per glyph, enough to check layout.
	textRaster = func(s string, size int, bold bool, font int) *tmask {
		lh := size * 5 / 4
		lines := splitLines(s)
		w := 0
		for _, l := range lines {
			if n := len([]rune(l)) * size * 6 / 10; n > w {
				w = n
			}
		}
		h := lh * len(lines)
		m := &tmask{w: w, h: h, lh: lh, a: make([]byte, w*h)}
		for li, l := range lines {
			for ci := range []rune(l) {
				for y := lh/5 + li*lh; y < li*lh+lh*4/5; y++ {
					for x := ci*size*6/10 + 1; x < (ci+1)*size*6/10-1; x++ {
						m.a[y*w+x] = 200
					}
				}
			}
		}
		return m
	}
}

func splitLines(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == '\n' {
			out = append(out, cur)
			cur = ""
		} else {
			cur += string(r)
		}
	}
	return append(out, cur)
}

func scene(w, h int) *canvas {
	c := newCanvas(w, h, 0, 0)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := c.pix[(y*w+x)*4:]
			p[0] = byte(60 + x*120/w)
			p[1] = byte(90 + y*100/h)
			p[2] = byte(200 - x*120/w)
			if (x/40+y/40)%2 == 0 {
				p[0] += 25
				p[1] += 25
				p[2] += 25
			}
			p[3] = 255
		}
	}
	return c
}

func save(t *testing.T, c *canvas, name string) {
	img := renderFinal(c, newLayer(c.w, c.h), nil, irect{0, 0, c.w, c.h})
	f, _ := os.Create(name)
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestEditorVisual(t *testing.T) {
	W, H := 1280, 720
	bg := scene(W, H)
	e := newEditor(bg, 96)
	now := time.Now()
	drag := func(x0, y0, x1, y1 int) {
		e.onDown(x0, y0, now)
		for i := 1; i <= 12; i++ {
			e.onMove(x0+(x1-x0)*i/12, y0+(y1-y0)*i/12+((i*7)%5))
		}
		e.onUp()
		now = now.Add(time.Second)
	}
	frame := func(name string) {
		out := newCanvas(W, H, 0, 0)
		e.draw(out)
		save(t, out, name)
	}
	frame("/tmp/ed0.png")
	drag(200, 150, 760, 500) // select
	frame("/tmp/ed1.png")
	click := func(id int) {
		e.ensure()
		for _, w := range e.widgets {
			if w.id == id {
				x, y := (w.r.l+w.r.r)/2, (w.r.t+w.r.b)/2
				e.onDown(x, y, now)
				e.onUp()
				now = now.Add(time.Second)
				return
			}
		}
		t.Fatalf("no widget %d", id)
	}
	click(tBrush)
	drag(260, 200, 480, 260)
	click(cBrush0 + brHigh)
	drag(260, 300, 560, 310)
	click(cBrush0 + brSpray)
	drag(300, 380, 400, 440)
	click(tArrow)
	drag(450, 400, 640, 250)
	click(tEllipse)
	drag(520, 180, 700, 260)
	click(tMosaic)
	drag(600, 330, 700, 380)
	click(tText)
	e.onDown(300, 460, now)
	for _, r := range "Hello world" {
		e.onChar(r)
	}
	e.finishEdit()
	click(bColor)
	frame("/tmp/ed2.png")
	click(tEraser)
	drag(270, 195, 330, 215)
	click(bUndo)
	frame("/tmp/ed3.png")
	img := e.render()
	if img.Bounds().Dx() != 560 || img.Bounds().Dy() < 340 {
		t.Fatalf("bad size %v", img.Bounds())
	}
	f, _ := os.Create("/tmp/ed_final.png")
	png.Encode(f, img)
	f.Close()
}
