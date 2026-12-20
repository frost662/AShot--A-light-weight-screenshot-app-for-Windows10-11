package main

// Software 2D graphics used by the region editor. It has no platform
// dependencies, so the whole editor can be rendered and tested anywhere.

import "math"

// ---------- basic types ----------

type irect struct{ l, t, r, b int }

func (a irect) w() int            { return a.r - a.l }
func (a irect) h() int            { return a.b - a.t }
func (a irect) empty() bool       { return a.r <= a.l || a.b <= a.t }
func (a irect) has(x, y int) bool { return x >= a.l && x < a.r && y >= a.t && y < a.b }
func (a irect) grow(n int) irect  { return irect{a.l - n, a.t - n, a.r + n, a.b + n} }
func (a irect) inter(b irect) irect {
	return irect{imax(a.l, b.l), imax(a.t, b.t), imin(a.r, b.r), imin(a.b, b.b)}
}
func (a irect) union(b irect) irect {
	if a.empty() {
		return b
	}
	if b.empty() {
		return a
	}
	return irect{imin(a.l, b.l), imin(a.t, b.t), imax(a.r, b.r), imax(a.b, b.b)}
}
func (a irect) overlaps(b irect) bool { return !a.inter(b).empty() }

type fpt struct{ x, y float32 }

func imin(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func imax(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func iabs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}
func iclamp(v, lo, hi int) int { return imax(lo, imin(hi, v)) }

func clampf(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
func sqrtf(v float32) float32 { return float32(math.Sqrt(float64(v))) }
func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
func minf(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}
func maxf(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}
func fl(v float32) int { return int(math.Floor(float64(v))) }
func cl(v float32) int { return int(math.Ceil(float64(v))) }

// clr is a colour with r,g,b in 0..255 and alpha in 0..1.
type clr struct{ r, g, b, a float32 }

func hexc(v uint32, a float32) clr {
	return clr{float32(v >> 16 & 255), float32(v >> 8 & 255), float32(v & 255), a}
}
func (c clr) withA(a float32) clr { c.a = a; return c }
func mixc(a, b clr, t float32) clr {
	return clr{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t, a.a + (b.a-a.a)*t}
}

func hsv2rgb(h, s, v float32) (float32, float32, float32) {
	h = float32(math.Mod(float64(h), 360))
	if h < 0 {
		h += 360
	}
	c := v * s
	hh := h / 60
	x := c * (1 - absf(float32(math.Mod(float64(hh), 2))-1))
	var r, g, b float32
	switch int(hh) {
	case 0:
		r, g, b = c, x, 0
	case 1:
		r, g, b = x, c, 0
	case 2:
		r, g, b = 0, c, x
	case 3:
		r, g, b = 0, x, c
	case 4:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	m := v - c
	return (r + m) * 255, (g + m) * 255, (b + m) * 255
}

func rgb2hsv(r, g, b float32) (h, s, v float32) {
	r, g, b = r/255, g/255, b/255
	mx, mn := maxf(r, maxf(g, b)), minf(r, minf(g, b))
	d := mx - mn
	v = mx
	if mx > 0 {
		s = d / mx
	}
	switch {
	case d == 0:
		h = 0
	case mx == r:
		h = 60 * float32(math.Mod(float64((g-b)/d), 6))
	case mx == g:
		h = 60 * ((b-r)/d + 2)
	default:
		h = 60 * ((r-g)/d + 4)
	}
	if h < 0 {
		h += 360
	}
	return
}

// ---------- canvas ----------

// canvas is a BGRA pixel buffer positioned at (ox,oy) in screen coordinates.
// All drawing functions take screen coordinates.
type canvas struct {
	pix    []byte
	w, h   int
	ox, oy int
}

func newCanvas(w, h, ox, oy int) *canvas {
	return &canvas{pix: make([]byte, w*h*4), w: w, h: h, ox: ox, oy: oy}
}

func (c *canvas) bounds() irect { return irect{c.ox, c.oy, c.ox + c.w, c.oy + c.h} }

func (c *canvas) row(y int) []byte {
	y -= c.oy
	return c.pix[y*c.w*4 : (y+1)*c.w*4]
}

// at returns the 4 bytes of a pixel, clamped to the canvas.
func (c *canvas) at(x, y int) []byte {
	x = iclamp(x-c.ox, 0, c.w-1)
	y = iclamp(y-c.oy, 0, c.h-1)
	i := (y*c.w + x) * 4
	return c.pix[i : i+4]
}

func (c *canvas) blend(x, y int, col clr, cov float32) {
	x -= c.ox
	y -= c.oy
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	a := col.a * cov
	if a <= 0 {
		return
	}
	p := c.pix[(y*c.w+x)*4:]
	p[0] = byte(float32(p[0]) + (col.b-float32(p[0]))*a + 0.5)
	p[1] = byte(float32(p[1]) + (col.g-float32(p[1]))*a + 0.5)
	p[2] = byte(float32(p[2]) + (col.r-float32(p[2]))*a + 0.5)
	p[3] = 255
}

func (c *canvas) copyRegion(r irect) *canvas {
	r = r.inter(c.bounds())
	n := newCanvas(r.w(), r.h(), r.l, r.t)
	for y := r.t; y < r.b; y++ {
		src := c.row(y)[(r.l-c.ox)*4 : (r.r-c.ox)*4]
		copy(n.row(y), src)
	}
	return n
}

// boxBlur blurs the RGB channels in place with a box filter of the given radius.
func boxBlur(c *canvas, rad int) {
	if rad < 1 || c.w < 2 || c.h < 2 {
		return
	}
	w, h := c.w, c.h
	tmp := make([]byte, len(c.pix))
	n := 2*rad + 1
	for y := 0; y < h; y++ {
		in := c.pix[y*w*4 : (y+1)*w*4]
		out := tmp[y*w*4 : (y+1)*w*4]
		for ch := 0; ch < 3; ch++ {
			sum := 0
			for i := -rad; i <= rad; i++ {
				sum += int(in[iclamp(i, 0, w-1)*4+ch])
			}
			for x := 0; x < w; x++ {
				out[x*4+ch] = byte(sum / n)
				sum += int(in[imin(x+rad+1, w-1)*4+ch]) - int(in[imax(x-rad, 0)*4+ch])
			}
		}
	}
	for x := 0; x < w; x++ {
		for ch := 0; ch < 3; ch++ {
			sum := 0
			for i := -rad; i <= rad; i++ {
				sum += int(tmp[(iclamp(i, 0, h-1)*w+x)*4+ch])
			}
			for y := 0; y < h; y++ {
				c.pix[(y*w+x)*4+ch] = byte(sum / n)
				sum += int(tmp[(imin(y+rad+1, h-1)*w+x)*4+ch]) - int(tmp[(imax(y-rad, 0)*w+x)*4+ch])
			}
		}
	}
	for i := 3; i < len(c.pix); i += 4 {
		c.pix[i] = 255
	}
}

// ---------- anti-aliased shapes (signed distance fields) ----------

type src func(x, y float32) clr

func solid(c clr) src { return func(x, y float32) clr { return c } }

func (c *canvas) paintSD(b irect, sd func(px, py float32) float32, s src) {
	b = b.inter(c.bounds())
	for y := b.t; y < b.b; y++ {
		for x := b.l; x < b.r; x++ {
			fx, fy := float32(x)+0.5, float32(y)+0.5
			cov := 0.5 - sd(fx, fy)
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			c.blend(x, y, s(fx, fy), cov)
		}
	}
}

func sdRRect(px, py, cx, cy, hw, hh, r float32) float32 {
	qx := absf(px-cx) - (hw - r)
	qy := absf(py-cy) - (hh - r)
	return sqrtf(maxf(qx, 0)*maxf(qx, 0)+maxf(qy, 0)*maxf(qy, 0)) + minf(maxf(qx, qy), 0) - r
}

func (c *canvas) fillRRect(x0, y0, x1, y1, rad float32, s src) {
	cx, cy, hw, hh := (x0+x1)/2, (y0+y1)/2, (x1-x0)/2, (y1-y0)/2
	rad = minf(rad, minf(hw, hh))
	c.paintSD(irect{fl(x0) - 1, fl(y0) - 1, cl(x1) + 1, cl(y1) + 1}, func(px, py float32) float32 {
		return sdRRect(px, py, cx, cy, hw, hh, rad)
	}, s)
}

// strokeRRect draws a line of width w just inside the rounded rectangle.
func (c *canvas) strokeRRect(x0, y0, x1, y1, rad, w float32, s src) {
	cx, cy, hw, hh := (x0+x1)/2, (y0+y1)/2, (x1-x0)/2, (y1-y0)/2
	rad = minf(rad, minf(hw, hh))
	c.paintSD(irect{fl(x0) - 1, fl(y0) - 1, cl(x1) + 1, cl(y1) + 1}, func(px, py float32) float32 {
		return absf(sdRRect(px, py, cx, cy, hw, hh, rad)+w/2) - w/2
	}, s)
}

func (c *canvas) fillCircle(cx, cy, r float32, s src) {
	c.paintSD(irect{fl(cx-r) - 1, fl(cy-r) - 1, cl(cx+r) + 1, cl(cy+r) + 1}, func(px, py float32) float32 {
		return sqrtf((px-cx)*(px-cx)+(py-cy)*(py-cy)) - r
	}, s)
}

func (c *canvas) ring(cx, cy, r, w float32, s src) {
	c.paintSD(irect{fl(cx-r-w) - 1, fl(cy-r-w) - 1, cl(cx+r+w) + 1, cl(cy+r+w) + 1}, func(px, py float32) float32 {
		return absf(sqrtf((px-cx)*(px-cx)+(py-cy)*(py-cy))-r) - w/2
	}, s)
}

func sdSeg(px, py, ax, ay, bx, by float32) float32 {
	dx, dy := bx-ax, by-ay
	l2 := dx*dx + dy*dy
	t := float32(0)
	if l2 > 0 {
		t = clampf(((px-ax)*dx+(py-ay)*dy)/l2, 0, 1)
	}
	ex, ey := px-(ax+dx*t), py-(ay+dy*t)
	return sqrtf(ex*ex + ey*ey)
}

func (c *canvas) line(ax, ay, bx, by, w float32, col clr) {
	r := w/2 + 1
	c.paintSD(irect{fl(minf(ax, bx) - r), fl(minf(ay, by) - r), cl(maxf(ax, bx)+r) + 1, cl(maxf(ay, by)+r) + 1},
		func(px, py float32) float32 { return sdSeg(px, py, ax, ay, bx, by) - w/2 }, solid(col))
}

func (c *canvas) poly(pts []fpt, closed bool, w float32, col clr) {
	for i := 0; i+1 < len(pts); i++ {
		c.line(pts[i].x, pts[i].y, pts[i+1].x, pts[i+1].y, w, col)
	}
	if closed && len(pts) > 2 {
		c.line(pts[len(pts)-1].x, pts[len(pts)-1].y, pts[0].x, pts[0].y, w, col)
	}
}

// arc approximates an arc (angles in degrees, y up) with a polyline.
func arcPts(cx, cy, r, a0, a1 float32) []fpt {
	n := int(absf(a1-a0)/10) + 2
	pts := make([]fpt, n)
	for i := range pts {
		a := float64(a0+(a1-a0)*float32(i)/float32(n-1)) * math.Pi / 180
		pts[i] = fpt{cx + r*float32(math.Cos(a)), cy - r*float32(math.Sin(a))}
	}
	return pts
}

func vgrad(y0, y1 float32, c0, c1 clr) src {
	return func(x, y float32) clr { return mixc(c0, c1, clampf((y-y0)/(y1-y0), 0, 1)) }
}

func hgrad(x0, x1 float32, c0, c1 clr) src {
	return func(x, y float32) clr { return mixc(c0, c1, clampf((x-x0)/(x1-x0), 0, 1)) }
}

// ---------- glass ----------

// glass draws a translucent frosted panel: the pixels already on the canvas are
// blurred, tinted, given a soft highlight on top and a thin bright edge.
func (c *canvas) glass(x0, y0, x1, y1, rad float32, tint clr) {
	reg := irect{fl(x0) - 2, fl(y0) - 2, cl(x1) + 2, cl(y1) + 2}.inter(c.bounds())
	if reg.empty() {
		return
	}
	bl := c.copyRegion(reg)
	boxBlur(bl, 6)
	boxBlur(bl, 6)

	for i := 5; i >= 1; i-- { // soft drop shadow
		g := float32(i) * 3
		c.fillRRect(x0-g, y0-g+5, x1+g, y1+g+5, rad+g, solid(shadowCol))
	}
	h := y1 - y0
	c.fillRRect(x0, y0, x1, y1, rad, func(x, y float32) clr {
		p := bl.at(int(x), int(y))
		base := clr{float32(p[2]), float32(p[1]), float32(p[0]), 1}
		t := mixc(base, tint.withA(1), tint.a)
		g := clampf(1-(y-y0)/(h*0.55), 0, 1)
		g = g * g * 0.17
		t.r += (255 - t.r) * g
		t.g += (255 - t.g) * g
		t.b += (255 - t.b) * g
		return t
	})
	c.strokeRRect(x0, y0, x1, y1, rad, 1.2, func(x, y float32) clr {
		return clr{255, 255, 255, 0.46 - 0.30*clampf((y-y0)/h, 0, 1)}
	})
}
