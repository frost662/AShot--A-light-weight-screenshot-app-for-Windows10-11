package main

// Eyedropper: picks a colour from the frozen screenshot, and the magnifier
// that shows the pixel under the cursor while it is active. Portable.

import "fmt"

// pickColor takes the colour of the screenshot pixel at (x, y) and goes back
// to the tool that was active before the eyedropper.
func (e *editor) pickColor(x, y int) {
	p := e.bright.at(x, y)
	e.setColor(clr{float32(p[2]), float32(p[1]), float32(p[0]), 1})
	e.setTool(e.pickBack)
	e.ch()
}

// drawLoupe draws a 9x9 pixel magnifier beside the cursor, with the hex value
// of the centre pixel underneath.
func (e *editor) drawLoupe(dst *canvas, sr irect) {
	x, y := e.mx, e.my
	if !sr.has(x, y) {
		return
	}
	const n = 9
	cell := e.P(6)
	pad := e.P(6)
	box := n*cell + 2*pad
	gap := e.P(24)
	pillH := e.P(26)

	lx, ly := x+gap, y+gap
	if lx+box > e.W {
		lx = x - gap - box
	}
	if ly+box+pillH+e.P(8) > e.H {
		ly = y - gap - box
	}
	lx = iclamp(lx, 0, imax(0, e.W-box))
	ly = iclamp(ly, 0, imax(0, e.H-box-pillH-e.P(8)))

	fb := irect{lx, ly, lx + box, ly + box}
	dst.glass(float32(fb.l), float32(fb.t), float32(fb.r), float32(fb.b), float32(e.P(12)), glassTint)

	half := n / 2
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			p := e.bright.at(x-half+i, y-half+j)
			c := clr{float32(p[2]), float32(p[1]), float32(p[0]), 1}
			x0 := lx + pad + i*cell
			y0 := ly + pad + j*cell
			for yy := y0; yy < y0+cell; yy++ {
				for xx := x0; xx < x0+cell; xx++ {
					dst.blend(xx, yy, c, 1)
				}
			}
		}
	}
	// outline the centre pixel
	cx0 := float32(lx + pad + half*cell)
	cy0 := float32(ly + pad + half*cell)
	cs := float32(cell)
	dst.strokeRRect(cx0, cy0, cx0+cs, cy0+cs, 0, 1.6, solid(clr{255, 255, 255, 1}))

	// hex readout in a small glass pill under the magnifier
	p := e.bright.at(x, y)
	hex := fmt.Sprintf("#%02X%02X%02X", p[2], p[1], p[0])
	fs := e.P(12)
	t := getText(hex, fs, true, 0)
	pw := pillH + e.P(8) + t.w + e.P(12)
	px := iclamp(fb.l+(box-pw)/2, 0, imax(0, e.W-pw))
	py := fb.b + e.P(8)
	pr := irect{px, py, px + pw, py + pillH}
	dst.glass(float32(pr.l), float32(pr.t), float32(pr.r), float32(pr.b), float32(pillH)/2, glassTint)
	dst.fillCircle(float32(pr.l+pillH/2), float32(pr.t+pillH/2), float32(e.P(7)),
		solid(clr{float32(p[2]), float32(p[1]), float32(p[0]), 1}))
	dst.ring(float32(pr.l+pillH/2), float32(pr.t+pillH/2), float32(e.P(7)), 1.2, solid(clr{255, 255, 255, 0.9}))
	dst.drawText(pr.l+pillH+e.P(4), pr.t+(pillH-t.h)/2, hex, fs, true, 0, iconCol)
}
