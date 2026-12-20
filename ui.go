package main

// Drawing of the region editor: scene, selection, annotations, glass toolbars,
// colour wheel and icons. Platform independent.

import (
	"fmt"
	"math"
	"strings"
)

var (
	accent0   = hexc(0x5E8BFF, 1)
	accent1   = hexc(0x8B5CF6, 1)
	accentCol = hexc(0x6EA2FF, 1)
	glassTint = clr{14, 16, 24, 0.50}
	iconCol   = clr{255, 255, 255, 0.93}
	iconDim   = clr{255, 255, 255, 0.32}
)

func atan2deg(y, x float32) float32 {
	a := float32(math.Atan2(float64(y), float64(x)) * 180 / math.Pi)
	if a < 0 {
		a += 360
	}
	return a
}

// draw paints the editor into dst (which covers some part of the screen).
func (e *editor) draw(dst *canvas) {
	r := dst.bounds()
	e.dim(dst, r)
	if !e.has {
		e.drawHint(dst)
		return
	}
	sr := e.selRect()
	if sr.w() < 1 || sr.h() < 1 {
		return
	}
	ir := sr.inter(r)
	if !ir.empty() {
		for y := ir.t; y < ir.b; y++ {
			copy(dst.row(y)[(ir.l-dst.ox)*4:(ir.r-dst.ox)*4], e.bright.row(y)[ir.l*4:ir.r*4])
		}
		e.lay.over(dst, ir)
		if o := e.cur; o != nil {
			switch o.kind {
			case opMosaic:
				previewMosaic(dst, o, e.bright, ir)
				e.drawDashRect(dst, mosaicRect(o), accentCol)
			case opBrush, opLine, opArrow, opRect, opEllipse:
				overMask(dst, e.msk, o, ir)
			}
		}
		for i := range e.texts {
			drawTextObj(dst, &e.texts[i], ir)
		}
	}
	e.drawTextDecor(dst, sr)
	e.drawSelection(dst, sr)
	if e.ui() {
		e.ensure()
		e.drawChrome(dst)
	}
	if e.tool == tEyedrop {
		e.drawLoupe(dst, sr)
	}
	e.drawCursorRing(dst, sr)
}

func (e *editor) dim(dst *canvas, r irect) {
	for y := r.t; y < r.b; y++ {
		s := e.bright.row(y)[r.l*4 : r.r*4]
		d := dst.row(y)[(r.l-dst.ox)*4:]
		for i := 0; i < len(s); i += 4 {
			d[i] = byte(int(s[i]) * dimMul >> 8)
			d[i+1] = byte(int(s[i+1]) * dimMul >> 8)
			d[i+2] = byte(int(s[i+2]) * dimMul >> 8)
			d[i+3] = 255
		}
	}
}

func (e *editor) pill(dst *canvas, text string, cx, y int) {
	size := e.P(12)
	t := getText(text, size, false, 0)
	pw, ph := t.w+e.P(24), e.P(28)
	x := cx - pw/2
	dst.glass(float32(x), float32(y), float32(x+pw), float32(y+ph), float32(ph)/2, glassTint)
	dst.drawText(x+e.P(12), y+(ph-t.h)/2, text, size, false, 0, iconCol)
}

func (e *editor) drawHint(dst *canvas) {
	e.pill(dst, "Drag to select an area   -   Esc to cancel", e.W/2, e.P(28))
}

func (e *editor) drawDashRect(dst *canvas, r irect, col clr) {
	if r.empty() {
		return
	}
	l, t, rr, b := float32(r.l), float32(r.t), float32(r.r), float32(r.b)
	dash(dst, l, t, rr, t, col)
	dash(dst, rr, t, rr, b, col)
	dash(dst, rr, b, l, b, col)
	dash(dst, l, b, l, t, col)
}

func dash(dst *canvas, x0, y0, x1, y1 float32, col clr) {
	dx, dy := x1-x0, y1-y0
	l := sqrtf(dx*dx + dy*dy)
	if l == 0 {
		return
	}
	ux, uy := dx/l, dy/l
	for p := float32(0); p < l; p += 9 {
		q := minf(p+5, l)
		dst.line(x0+ux*p, y0+uy*p, x0+ux*q, y0+uy*q, 1.4, col)
	}
}

func (e *editor) drawTextDecor(dst *canvas, sr irect) {
	for i := range e.texts {
		t := &e.texts[i]
		if t.id != e.selText {
			continue
		}
		b := t.box().grow(e.P(4))
		dst.strokeRRect(float32(b.l), float32(b.t), float32(b.r), float32(b.b), float32(e.P(4)), 1.4, solid(accentCol.withA(0.55)))
		if e.editing {
			cx, cy, lh := e.caretPos(t)
			dst.line(float32(cx), float32(cy+1), float32(cx), float32(cy+lh-1), 1.6, accentCol)
		} else if e.mode != mTextMove {
			bx, by := float32(b.r), float32(b.b)
			dst.fillCircle(bx, by, float32(e.P(6))+1.2, solid(clr{0, 0, 0, 0.3}))
			dst.fillCircle(bx, by, float32(e.P(5)), solid(clr{255, 255, 255, 1}))
			dst.ring(bx, by, float32(e.P(5)), 1.6, solid(accentCol))
		}
	}
	gc := accentCol.withA(0.85)
	if e.guideX >= 0 {
		dst.line(float32(e.guideX), float32(sr.t), float32(e.guideX), float32(sr.b), 1.1, gc)
	}
	if e.guideY >= 0 {
		dst.line(float32(sr.l), float32(e.guideY), float32(sr.r), float32(e.guideY), 1.1, gc)
	}
}

func (e *editor) drawSelection(dst *canvas, sr irect) {
	l, t, r, b := float32(sr.l), float32(sr.t), float32(sr.r), float32(sr.b)
	dst.strokeRRect(l-1.6, t-1.6, r+1.6, b+1.6, 0, 1.4, solid(clr{0, 0, 0, 0.45}))
	dst.strokeRRect(l-0.4, t-0.4, r+0.4, b+0.4, 0, 1.5, solid(accentCol))
	if e.ui() {
		for i := 0; i < 8; i++ {
			hx, hy := e.handlePos(i)
			x, y := float32(hx), float32(hy)
			rad := float32(e.P(5))
			dst.fillCircle(x, y, rad+1.6, solid(clr{0, 0, 0, 0.28}))
			dst.fillCircle(x, y, rad, solid(clr{255, 255, 255, 1}))
			dst.ring(x, y, rad-0.6, 1.6, solid(accentCol))
		}
	}
	// size label
	label := fmt.Sprintf("%d x %d", sr.w(), sr.h())
	y := sr.t - e.P(38)
	if y < 4 {
		y = sr.t + e.P(10)
	}
	t0 := getText(label, e.P(12), false, 0)
	e.pill(dst, label, sr.l+(t0.w+e.P(24))/2, y)
}

func (e *editor) drawCursorRing(dst *canvas, sr irect) {
	if !e.hasSel() || !sr.has(e.mx, e.my) || e.mode == mUI || e.mode == mMove || e.mode == mNew || e.mode == mResize {
		return
	}
	if e.ui() && (e.inPanels(e.mx, e.my)) {
		return
	}
	var d float32
	switch e.tool {
	case tBrush, tEraser:
		d = e.sizes[e.slot()]
	case tLine, tArrow, tRect, tEllipse:
		d = e.sizes[e.slot()]
	default:
		return
	}
	r := maxf(d/2, 2)
	x, y := float32(e.mx), float32(e.my)
	dst.ring(x, y, r+1, 1.2, solid(clr{0, 0, 0, 0.55}))
	dst.ring(x, y, r, 1.2, solid(clr{255, 255, 255, 0.95}))
}

// ---------- chrome: toolbars, panels, widgets ----------

func (e *editor) drawChrome(dst *canvas) {
	for _, p := range e.panels {
		rad := float32(e.P(14))
		if p == e.tipR {
			rad = float32(p.h()) / 2
		}
		dst.glass(float32(p.l), float32(p.t), float32(p.r), float32(p.b), rad, glassTint)
	}
	// separators in the toolbars
	e.drawSeparators(dst)
	for i := range e.widgets {
		e.drawWidget(dst, &e.widgets[i], i == e.hover)
	}
	if !e.tipR.empty() && e.hover >= 0 && e.hover < len(e.widgets) {
		tip := e.widgets[e.hover].tip
		t := getText(tip, e.P(12), false, 0)
		dst.drawText(e.tipR.l+e.P(10), e.tipR.t+(e.tipR.h()-t.h)/2, tip, e.P(12), false, 0, iconCol)
	}
}

func (e *editor) drawSeparators(dst *canvas) {
	sep := sepCol
	var prev *widget
	for i := range e.widgets {
		w := &e.widgets[i]
		if w.kind != wBtn {
			continue
		}
		if prev != nil {
			if prev.r.l == w.r.l && w.r.t-prev.r.b > e.P(4) { // vertical bar gap
				y := float32(prev.r.b+w.r.t) / 2
				dst.line(float32(w.r.l+e.P(6)), y, float32(w.r.r-e.P(6)), y, 1, sep)
			} else if prev.r.t == w.r.t && w.r.l-prev.r.r > e.P(4) { // action bar gap
				x := float32(prev.r.r+w.r.l) / 2
				dst.line(x, float32(w.r.t+e.P(6)), x, float32(w.r.b-e.P(6)), 1, sep)
			}
		}
		prev = w
	}
}

func (e *editor) drawWidget(dst *canvas, w *widget, hover bool) {
	P := float32(e.P(1))
	l, t, r, b := float32(w.r.l), float32(w.r.t), float32(w.r.r), float32(w.r.b)
	cx, cy := (l+r)/2, (t+b)/2
	switch w.kind {
	case wBtn, wChip:
		rad := float32(e.P(10))
		if w.kind == wChip {
			rad = float32(e.P(9))
		}
		switch {
		case w.id == bDone:
			g0, g1 := hexc(0x34D27B, 1), hexc(0x14A85A, 1)
			if hover {
				g0, g1 = hexc(0x4BE08C, 1), hexc(0x20B866, 1)
			}
			dst.fillRRect(l+1, t+1, r-1, b-1, rad, vgrad(t, b, g0, g1))
		case w.on:
			dst.fillRRect(l+1, t+1, r-1, b-1, rad, vgrad(t, b, accent0, accent1))
			dst.strokeRRect(l+1, t+1, r-1, b-1, rad, 1, solid(clr{255, 255, 255, 0.35}))
		case hover && !w.dis:
			c := hoverFill
			if w.id == bClose {
				c = clr{255, 70, 70, 0.55}
			}
			dst.fillRRect(l+1, t+1, r-1, b-1, rad, solid(c))
		case w.kind == wChip:
			dst.fillRRect(l+1, t+1, r-1, b-1, rad, solid(chipFill))
		}
		col := iconCol
		if w.dis {
			col = iconDim
		}
		e.drawIcon(dst, w, cx, cy, P, col)
	case wSwatch:
		rad := float32(w.r.w()) / 2
		if w.id == bColor {
			dst.fillCircle(cx, cy, rad, func(x, y float32) clr {
				rr, gg, bb := hsv2rgb(atan2deg(y-cy, x-cx), 0.85, 1)
				return clr{rr, gg, bb, 1}
			})
			dst.fillCircle(cx, cy, rad*0.46, solid(e.col))
			dst.ring(cx, cy, rad*0.46, 1.2, solid(clr{255, 255, 255, 0.9}))
		} else {
			dst.fillCircle(cx, cy, rad, solid(w.col))
			dst.ring(cx, cy, rad-0.5, 1, solid(clr{255, 255, 255, 0.28}))
			if int(e.col.r+0.5) == int(w.col.r+0.5) && int(e.col.g+0.5) == int(w.col.g+0.5) && int(e.col.b+0.5) == int(w.col.b+0.5) {
				dst.ring(cx, cy, rad+P*2.2, 1.7, solid(clr{255, 255, 255, 0.95}))
			}
		}
		if hover {
			dst.ring(cx, cy, rad+P*1.2, 1.2, solid(clr{255, 255, 255, 0.5}))
		}
	case wSlider:
		e.drawSlider(dst, w, hover || e.drag == w.id)
	case wWheelW:
		e.drawWheel(dst, w)
	}
}

func (e *editor) drawSlider(dst *canvas, w *widget, active bool) {
	P := float32(e.P(1))
	fs := e.P(11)
	l, r := float32(w.r.l), float32(w.r.r)
	dst.drawText(w.r.l, w.r.t+e.P(2), w.label, fs, false, 0, iconCol.withA(0.75))
	var val string
	if w.id == sSize {
		val = fmt.Sprintf("%d", int(e.getSize()+0.5))
	} else {
		val = fmt.Sprintf("%d%%", int(e.getOpac()*100+0.5))
	}
	vt := getText(val, fs, false, 0)
	dst.drawText(w.r.r-vt.w, w.r.t+e.P(2), val, fs, false, 0, iconCol)

	ty := float32(w.r.b) - 11*P
	pad := 8 * P
	x0, x1 := l+pad, r-pad
	dst.fillRRect(x0-pad+2, ty-2*P, x1+pad-2, ty+2*P, 2*P, solid(trackCol))
	kx := x0 + (x1-x0)*clampf(w.v, 0, 1)
	dst.fillRRect(x0-pad+2, ty-2*P, kx, ty+2*P, 2*P, hgrad(x0, x1, accent0, accent1))
	kr := 6.5 * P
	if active {
		kr = 7.5 * P
	}
	dst.fillCircle(kx, ty+1, kr+1.5, solid(clr{0, 0, 0, 0.25}))
	dst.fillCircle(kx, ty, kr, solid(clr{255, 255, 255, 1}))
}

func (e *editor) drawWheel(dst *canvas, w *widget) {
	P := float32(e.P(1))
	cx, cy, R, ringW, left, top, side := e.wheelGeom()
	ri := R - ringW
	// hue ring
	dst.paintSD(irect{int(cx - R - 1), int(cy - R - 1), int(cx+R) + 2, int(cy+R) + 2}, func(px, py float32) float32 {
		d := sqrtf((px-cx)*(px-cx) + (py-cy)*(py-cy))
		return maxf(d-R, ri-d)
	}, func(x, y float32) clr {
		rr, gg, bb := hsv2rgb(atan2deg(y-cy, x-cx), 1, 1)
		return clr{rr, gg, bb, 1}
	})
	// saturation / value square
	hh := e.hue
	dst.fillRRect(left, top, left+side, top+side, 6*P, func(x, y float32) clr {
		s := clampf((x-left)/side, 0, 1)
		v := clampf(1-(y-top)/side, 0, 1)
		rr, gg, bb := hsv2rgb(hh, s, v)
		return clr{rr, gg, bb, 1}
	})
	dst.strokeRRect(left, top, left+side, top+side, 6*P, 1, solid(clr{255, 255, 255, 0.35}))
	// markers
	a := float64(e.hue) * math.Pi / 180
	rm := R - ringW/2
	hx, hy := cx+rm*float32(math.Cos(a)), cy+rm*float32(math.Sin(a))
	hr, hg, hb := hsv2rgb(e.hue, 1, 1)
	dst.fillCircle(hx, hy, 8*P+1.6, solid(clr{0, 0, 0, 0.3}))
	dst.fillCircle(hx, hy, 8*P, solid(clr{255, 255, 255, 1}))
	dst.fillCircle(hx, hy, 5.6*P, solid(clr{hr, hg, hb, 1}))
	sx, sy := left+e.sat*side, top+(1-e.val)*side
	dst.fillCircle(sx, sy, 7.5*P+1.6, solid(clr{0, 0, 0, 0.3}))
	dst.fillCircle(sx, sy, 7.5*P, solid(clr{255, 255, 255, 1}))
	dst.fillCircle(sx, sy, 5.2*P, solid(e.col))
	// hex readout
	hex := fmt.Sprintf("#%02X%02X%02X", int(e.col.r+0.5), int(e.col.g+0.5), int(e.col.b+0.5))
	ht := getText(hex, e.P(12), true, 0)
	dst.drawText(w.r.l+(w.r.w()-ht.w)/2, w.r.b+e.P(6), hex, e.P(12), true, 0, iconCol)
}

// ---------- icons ----------

func (e *editor) drawIcon(dst *canvas, w *widget, cx, cy, s float32, col clr) {
	lw := 1.9 * s
	L := func(x0, y0, x1, y1 float32) { dst.line(cx+x0*s, cy+y0*s, cx+x1*s, cy+y1*s, lw, col) }
	poly := func(closed bool, v ...float32) {
		pts := make([]fpt, 0, len(v)/2)
		for i := 0; i+1 < len(v); i += 2 {
			pts = append(pts, fpt{cx + v[i]*s, cy + v[i+1]*s})
		}
		dst.poly(pts, closed, lw, col)
	}
	box := func(x0, y0, x1, y1, rad float32) {
		dst.strokeRRect(cx+x0*s, cy+y0*s, cx+x1*s, cy+y1*s, rad*s, lw, solid(col))
	}
	dot := func(x, y, r float32, a float32) { dst.fillCircle(cx+x*s, cy+y*s, r*s, solid(col.withA(col.a*a))) }
	text := func(str string, size int, bold bool, font int) {
		t := getText(str, size, bold, font)
		dst.drawText(int(cx)-t.w/2, int(cy)-t.h/2, str, size, bold, font, col)
	}

	id := w.id
	switch {
	case id == tSelect:
		poly(true, -5, -8, -5, 7, -1.4, 3.6, 1.2, 9, 3.8, 8, 1.4, 2.6, 6.5, 2.6)
	case id == tBrush:
		dst.line(cx+7.5*s, cy-7.5*s, cx+0.5*s, cy-0.5*s, 3.4*s, col)
		dst.fillCircle(cx-3.6*s, cy+3.6*s, 3.4*s, solid(col))
		L(-0.5, 0.5, 1.6, 2.6)
	case id == tLine:
		L(-7, 7, 7, -7)
		dot(-7, 7, 1.7, 1)
		dot(7, -7, 1.7, 1)
	case id == tArrow:
		L(-7, 7, 6, -6)
		poly(false, 0.5, -7, 7, -7, 7, -0.5)
	case id == tRect:
		box(-7.5, -5.5, 7.5, 5.5, 2)
	case id == tEllipse:
		pts := make([]fpt, 0, 36)
		for a := 0; a < 360; a += 10 {
			r := float64(a) * math.Pi / 180
			pts = append(pts, fpt{cx + 8*s*float32(math.Cos(r)), cy + 6*s*float32(math.Sin(r))})
		}
		dst.poly(pts, true, lw, col)
	case id == tText:
		L(-6, -6, 6, -6)
		L(0, -6, 0, 7)
		L(-2.6, 7, 2.6, 7)
		L(-6, -6, -6, -3.4)
		L(6, -6, 6, -3.4)
	case id == tMosaic:
		for i := 0; i < 3; i++ {
			for j := 0; j < 3; j++ {
				a := float32(0.95)
				if (i+j)%2 == 1 {
					a = 0.32
				}
				x, y := -8+float32(i)*5.4, -8+float32(j)*5.4
				dst.fillRRect(cx+x*s, cy+y*s, cx+(x+4.8)*s, cy+(y+4.8)*s, 0.8*s, solid(col.withA(col.a*a)))
			}
		}
	case id == tEraser:
		cs, sn := float32(math.Cos(-0.7)), float32(math.Sin(-0.7))
		rot := func(x, y float32) (float32, float32) { return x*cs - y*sn, x*sn + y*cs }
		var v []float32
		for _, p := range [][2]float32{{-7.5, -4}, {7.5, -4}, {7.5, 4}, {-7.5, 4}} {
			x, y := rot(p[0], p[1])
			v = append(v, x, y)
		}
		poly(true, v...)
		x0, y0 := rot(-2.2, -4)
		x1, y1 := rot(-2.2, 4)
		L(x0, y0, x1, y1)
	case id == tEyedrop:
		dst.line(cx-4*s, cy+4*s, cx+4*s, cy-4*s, 3.2*s, col)
		dst.line(cx-4*s, cy+4*s, cx-6.8*s, cy+6.8*s, 1.8*s, col)
		dst.ring(cx+5.4*s, cy-5.4*s, 2.8*s, 1.8*s, solid(col))
	case id == bColor:
		dst.fillCircle(cx, cy, 8.6*s, solid(e.col))
		dst.ring(cx, cy, 8.3*s, 1.7, solid(clr{255, 255, 255, 0.95}))
	case id == bUndo || id == bRedo:
		f := float32(1)
		if id == bRedo {
			f = -1
		}
		pts := arcPts(0, 1.5, 6.2, 5, 175)
		for i := range pts {
			pts[i] = fpt{cx + pts[i].x*f*s, cy + pts[i].y*s}
		}
		dst.poly(pts, false, lw, col)
		ex, ey := cx-6.2*f*s, cy+1.5*s
		dst.line(ex, ey+0.8*s, ex-3.6*f*s, ey-2.6*s, lw, col)
		dst.line(ex, ey+0.8*s, ex+3.4*f*s, ey-2.2*s, lw, col)
	case id == bSaveAs:
		poly(true, -8, -5.5, -3, -5.5, -1.4, -3.5, 8, -3.5, 8, 6.5, -8, 6.5)
	case id == bOCR:
		// scan corners around two lines of text
		L(-7, -7, -4, -7)
		L(-7, -7, -7, -4)
		L(4, -7, 7, -7)
		L(7, -7, 7, -4)
		L(-7, 4, -7, 7)
		L(-7, 7, -4, 7)
		L(4, 7, 7, 7)
		L(7, 7, 7, 4)
		L(-4, -2, 4, -2)
		L(-4, 2, 2, 2)
	case id == bCopy:
		box(-3.5, -8, 7.5, 4, 2)
		box(-7.5, -4, 3.5, 8, 2)
	case id == bSave:
		poly(true, -7, -7, 4.5, -7, 7, -4.5, 7, 7, -7, 7)
		box(-3.5, -7, 3, -2.5, 0.5)
		box(-4, 1.5, 4, 7, 0.5)
	case id == bClose:
		L(-6, -6, 6, 6)
		L(6, -6, -6, 6)
	case id == bDone:
		dst.poly([]fpt{{cx - 6.5*s, cy + 0.5*s}, {cx - 2*s, cy + 5*s}, {cx + 6.5*s, cy - 5*s}}, false, 2.6*s, clr{255, 255, 255, 1})
	case id >= cBrush0 && id < cBrush0+numBrushes:
		switch id - cBrush0 {
		case brPen:
			L(-6, 6, 6, -6)
			dot(-6, 6, 2.1, 1)
		case brCalli:
			dst.line(cx-5*s, cy+5*s, cx+5*s, cy-5*s, 5*s, col)
			L(-7, 7, -5, 5)
		case brHigh:
			dst.line(cx-5*s, cy+3.5*s, cx+5*s, cy-3.5*s, 8.5*s, hexc(0xFFD93D, 0.85))
			L(-7, 8, 7, 8)
		case brAir:
			for _, p := range [][3]float32{{0, 0, 1}, {-3, 2, 0.6}, {3, -2, 0.6}, {-4.5, -3, 0.35}, {4.5, 3, 0.35}, {0, -5, 0.4}, {0, 5, 0.4}, {-6.5, 1, 0.2}, {6.5, -1, 0.2}} {
				dot(p[0], p[1], 2.2, p[2])
			}
		case brSpray:
			for _, p := range [][2]float32{{-5, 3}, {-3, -1}, {-1, 5}, {0, 0}, {2, -4}, {3, 3}, {5, -1}, {-5, -5}, {6, -6}, {1, 7}, {-2, -6}, {6, 5}} {
				dot(p[0], p[1], 1.15, 1)
			}
		case brDash:
			L(-7, 7, -4.5, 4.5)
			L(-1.4, 1.4, 1.4, -1.4)
			L(4.5, -4.5, 7, -7)
		}
	case id == cOutline:
		box(-7, -5, 7, 5, 1.5)
	case id == cFilled:
		dst.fillRRect(cx-7*s, cy-5*s, cx+7*s, cy+5*s, 1.5*s, solid(col))
	case id == cBold:
		text("B", e.P(15), true, 0)
	case id == cShadow:
		dst.drawText(int(cx)-e.P(5)+e.P(1), int(cy)-e.P(8)+e.P(1), "T", e.P(15), true, 0, clr{0, 0, 0, 0.7})
		text("T", e.P(15), true, 0)
	case id >= cFont0 && id < cFont0+3:
		text("Aa", e.P(15), false, w.font)
	}
	if w.kind == wChip && w.label != "" {
		fs := e.P(12)
		t := getText(w.label, fs, false, 0)
		dst.drawText(int(cx)-t.w/2, int(cy)-t.h/2, w.label, fs, false, 0, col)
	}
	_ = strings.TrimSpace
}
