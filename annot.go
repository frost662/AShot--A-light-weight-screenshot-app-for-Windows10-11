package main

// Annotation engine: a coverage mask for the stroke being drawn, a premultiplied
// RGBA layer that holds committed strokes, vector text objects, and the final
// render. Platform independent.

import (
	"image"
	"math"
	"strings"
)

// ---------- text ----------

type tmask struct {
	a        []byte
	w, h, lh int
}

type tkey struct {
	s    string
	size int
	bold bool
	font int
}

// textRaster is installed by the platform (GDI on Windows). It must return a
// coverage mask for the string; lines are split on '\n'.
var textRaster func(s string, size int, bold bool, font int) *tmask

var textCache = map[tkey]*tmask{}

func resetTextCache() { textCache = map[tkey]*tmask{} }

func getText(s string, size int, bold bool, font int) *tmask {
	k := tkey{s, size, bold, font}
	if m, ok := textCache[k]; ok {
		return m
	}
	m := textRaster(s, size, bold, font)
	if len(textCache) > 400 {
		resetTextCache()
	}
	textCache[k] = m
	return m
}

func (c *canvas) blitMask(m *tmask, x, y int, col clr, clip irect) {
	r := irect{x, y, x + m.w, y + m.h}.inter(clip).inter(c.bounds())
	for yy := r.t; yy < r.b; yy++ {
		for xx := r.l; xx < r.r; xx++ {
			if a := m.a[(yy-y)*m.w+(xx-x)]; a > 0 {
				c.blend(xx, yy, col, float32(a)/255)
			}
		}
	}
}

func (c *canvas) drawText(x, y int, s string, size int, bold bool, font int, col clr) {
	if s == "" {
		return
	}
	c.blitMask(getText(s, size, bold, font), x, y, col, c.bounds())
}

type textObj struct {
	id      int
	x, y    int
	s       string
	size    int
	bold    bool
	font    int
	shadow  bool
	col     clr
	opacity float32
}

func (t *textObj) box() irect {
	m := getText(t.s, t.size, t.bold, t.font)
	w := imax(m.w, t.size/2)
	return irect{t.x, t.y, t.x + w, t.y + imax(m.h, m.lh)}
}

func drawTextObj(dst *canvas, t *textObj, clip irect) {
	if t.s == "" {
		return
	}
	m := getText(t.s, t.size, t.bold, t.font)
	if t.shadow {
		o := imax(1, t.size/14)
		dst.blitMask(m, t.x+o, t.y+o, clr{0, 0, 0, 0.55 * t.opacity}, clip)
	}
	dst.blitMask(m, t.x, t.y, t.col.withA(t.opacity), clip)
}

// ---------- coverage mask ----------

type mask struct {
	w, h int
	a    []byte
	bb   irect
}

func newMask(w, h int) *mask { return &mask{w: w, h: h, a: make([]byte, w*h)} }

func (m *mask) clear() {
	for y := m.bb.t; y < m.bb.b; y++ {
		row := m.a[y*m.w+m.bb.l : y*m.w+m.bb.r]
		for i := range row {
			row[i] = 0
		}
	}
	m.bb = irect{}
}

func (m *mask) clip(r irect) irect {
	r = r.inter(irect{0, 0, m.w, m.h})
	m.bb = m.bb.union(r)
	return r
}

func (m *mask) put(x, y int, v float32, add bool) {
	i := y*m.w + x
	n := int(v*255 + 0.5)
	if add {
		n += int(m.a[i])
		if n > 255 {
			n = 255
		}
		m.a[i] = byte(n)
	} else if n > int(m.a[i]) {
		m.a[i] = byte(n)
	}
}

func (m *mask) disc(cx, cy, r float32, soft, add bool, flow float32) {
	b := m.clip(irect{fl(cx - r - 1), fl(cy - r - 1), cl(cx+r+1) + 1, cl(cy+r+1) + 1})
	for y := b.t; y < b.b; y++ {
		for x := b.l; x < b.r; x++ {
			dx, dy := float32(x)+0.5-cx, float32(y)+0.5-cy
			d := sqrtf(dx*dx + dy*dy)
			var v float32
			if soft {
				t := 1 - d/r
				if t <= 0 {
					continue
				}
				v = t * t * (3 - 2*t) * flow
			} else {
				v = clampf(r+0.5-d, 0, 1)
			}
			if v > 0 {
				m.put(x, y, v, add)
			}
		}
	}
}

// nib stamps a slanted ellipse (calligraphy pen).
func (m *mask) nib(cx, cy, size float32) {
	a, b := maxf(size/2, 0.8), maxf(size/6, 0.6)
	const cs, sn = 0.7071, 0.7071
	r := a + 1
	bb := m.clip(irect{fl(cx - r), fl(cy - r), cl(cx+r) + 1, cl(cy+r) + 1})
	for y := bb.t; y < bb.b; y++ {
		for x := bb.l; x < bb.r; x++ {
			dx, dy := float32(x)+0.5-cx, float32(y)+0.5-cy
			u := dx*cs + dy*sn
			v := -dx*sn + dy*cs
			k := (u/a)*(u/a) + (v/b)*(v/b)
			gx, gy := 2*u/(a*a), 2*v/(b*b)
			gl := sqrtf(gx*gx + gy*gy)
			d := float32(-1)
			if gl > 0 {
				d = (k - 1) / gl
			}
			if v := clampf(0.5-d, 0, 1); v > 0 {
				m.put(x, y, v, false)
			}
		}
	}
}

// chisel stamps a tall narrow tip (highlighter marker).
func (m *mask) chisel(cx, cy, size float32) {
	hw, hh := maxf(size*0.16, 0.8), maxf(size/2, 1)
	bb := m.clip(irect{fl(cx - hw - 1), fl(cy - hh - 1), cl(cx+hw) + 2, cl(cy+hh) + 2})
	for y := bb.t; y < bb.b; y++ {
		for x := bb.l; x < bb.r; x++ {
			dx := absf(float32(x)+0.5-cx) - hw
			dy := absf(float32(y)+0.5-cy) - hh
			if v := clampf(0.5-maxf(dx, dy), 0, 1); v > 0 {
				m.put(x, y, v, false)
			}
		}
	}
}

func (m *mask) capsule(ax, ay, bx, by, w float32) {
	r := w/2 + 1
	b := m.clip(irect{fl(minf(ax, bx) - r), fl(minf(ay, by) - r), cl(maxf(ax, bx)+r) + 1, cl(maxf(ay, by)+r) + 1})
	for y := b.t; y < b.b; y++ {
		for x := b.l; x < b.r; x++ {
			d := sdSeg(float32(x)+0.5, float32(y)+0.5, ax, ay, bx, by) - w/2
			if v := clampf(0.5-d, 0, 1); v > 0 {
				m.put(x, y, v, false)
			}
		}
	}
}

func (m *mask) tri(ax, ay, bx, by, cx, cy float32) {
	b := m.clip(irect{fl(minf(ax, minf(bx, cx))) - 1, fl(minf(ay, minf(by, cy))) - 1,
		cl(maxf(ax, maxf(bx, cx))) + 2, cl(maxf(ay, maxf(by, cy))) + 2})
	orient := float32(1)
	if (bx-ax)*(cy-ay)-(by-ay)*(cx-ax) < 0 {
		orient = -1
	}
	edge := func(px, py, x0, y0, x1, y1 float32) float32 {
		dx, dy := x1-x0, y1-y0
		l := sqrtf(dx*dx + dy*dy)
		if l == 0 {
			return 0
		}
		return orient * (dx*(py-y0) - dy*(px-x0)) / l
	}
	for y := b.t; y < b.b; y++ {
		for x := b.l; x < b.r; x++ {
			px, py := float32(x)+0.5, float32(y)+0.5
			d := minf(edge(px, py, ax, ay, bx, by), minf(edge(px, py, bx, by, cx, cy), edge(px, py, cx, cy, ax, ay)))
			if v := clampf(d+0.5, 0, 1); v > 0 {
				m.put(x, y, v, false)
			}
		}
	}
}

func boxCov(x, y, l, t, r, b float32) float32 {
	if r <= l || b <= t {
		return 0
	}
	return clampf(minf(minf(x-l, r-x), minf(y-t, b-y))+0.5, 0, 1)
}

func (m *mask) rectShape(x0, y0, x1, y1, w float32, fill bool) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	h := w / 2
	b := m.clip(irect{fl(x0-h) - 1, fl(y0-h) - 1, cl(x1+h) + 2, cl(y1+h) + 2})
	for y := b.t; y < b.b; y++ {
		for x := b.l; x < b.r; x++ {
			px, py := float32(x)+0.5, float32(y)+0.5
			var v float32
			if fill {
				v = boxCov(px, py, x0, y0, x1, y1)
			} else {
				v = boxCov(px, py, x0-h, y0-h, x1+h, y1+h) * (1 - boxCov(px, py, x0+h, y0+h, x1-h, y1-h))
			}
			if v > 0 {
				m.put(x, y, v, false)
			}
		}
	}
}

func (m *mask) ellipse(x0, y0, x1, y1, w float32, fill bool) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	cx, cy := (x0+x1)/2, (y0+y1)/2
	a, bb := maxf((x1-x0)/2, 0.5), maxf((y1-y0)/2, 0.5)
	pad := w/2 + 2
	r := m.clip(irect{fl(x0 - pad), fl(y0 - pad), cl(x1+pad) + 1, cl(y1+pad) + 1})
	for y := r.t; y < r.b; y++ {
		for x := r.l; x < r.r; x++ {
			dx, dy := float32(x)+0.5-cx, float32(y)+0.5-cy
			k := (dx/a)*(dx/a) + (dy/bb)*(dy/bb)
			gx, gy := 2*dx/(a*a), 2*dy/(bb*bb)
			gl := sqrtf(gx*gx + gy*gy)
			d := -minf(a, bb)
			if gl > 0 {
				d = (k - 1) / gl
			}
			if !fill {
				d = absf(d) - w/2
			}
			if v := clampf(0.5-d, 0, 1); v > 0 {
				m.put(x, y, v, false)
			}
		}
	}
}

// ---------- operations ----------

const (
	opBrush = iota + 1
	opLine
	opArrow
	opRect
	opEllipse
	opMosaic
	opErase
)

const (
	brPen = iota
	brCalli
	brHigh
	brAir
	brSpray
	brDash
	numBrushes
)

type op struct {
	kind, brush int
	col         clr
	opac, size  float32
	fill        bool
	pts         []fpt
	seed        uint32
	carry, dist float32
	rng         uint32
}

func (o *op) spacing() float32 {
	if o.kind == opBrush {
		switch o.brush {
		case brCalli, brHigh:
			return 0.8
		case brSpray:
			return maxf(2, o.size*0.25)
		case brAir:
			return maxf(1, o.size*0.12)
		}
	}
	return maxf(0.6, o.size*0.1)
}

func (o *op) rand() float32 {
	x := o.rng
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	o.rng = x
	return float32(x&0xFFFFFF) / float32(0x1000000)
}

func (o *op) stampAt(m *mask, x, y float32) {
	if o.kind == opErase {
		m.disc(x, y, o.size/2, false, false, 1)
		return
	}
	switch o.brush {
	case brPen:
		m.disc(x, y, o.size/2, false, false, 1)
	case brCalli:
		m.nib(x, y, o.size)
	case brHigh:
		m.chisel(x, y, o.size)
	case brAir:
		m.disc(x, y, o.size/2, true, true, 0.10)
	case brSpray:
		n := int(o.size*0.7) + 3
		for i := 0; i < n; i++ {
			a := float64(o.rand()) * 2 * math.Pi
			r := sqrtf(o.rand()) * o.size / 2
			m.disc(x+r*float32(math.Cos(a)), y+r*float32(math.Sin(a)), 0.9, false, false, 1)
		}
	case brDash:
		on, off := o.size*3+4, o.size*2+3
		if float32(math.Mod(float64(o.dist), float64(on+off))) < on {
			m.disc(x, y, o.size/2, false, false, 1)
		}
		o.dist += o.spacing()
	}
}

func (o *op) begin(m *mask) {
	o.carry, o.dist, o.rng = o.spacing(), 0, o.seed|1
	o.stampAt(m, o.pts[0].x, o.pts[0].y)
}

// stampFrom stamps along the path from point index from-1 to the end.
func (o *op) stampFrom(m *mask, from int) {
	sp := o.spacing()
	for i := imax(from, 1); i < len(o.pts); i++ {
		a, b := o.pts[i-1], o.pts[i]
		dx, dy := b.x-a.x, b.y-a.y
		l := sqrtf(dx*dx + dy*dy)
		if l == 0 {
			continue
		}
		pos := o.carry
		for pos <= l {
			t := pos / l
			o.stampAt(m, a.x+dx*t, a.y+dy*t)
			pos += sp
		}
		o.carry = pos - l
	}
}

func (o *op) renderShape(m *mask) {
	if len(o.pts) < 2 {
		return
	}
	a, b := o.pts[0], o.pts[1]
	switch o.kind {
	case opLine:
		m.capsule(a.x, a.y, b.x, b.y, o.size)
	case opArrow:
		dx, dy := b.x-a.x, b.y-a.y
		l := sqrtf(dx*dx + dy*dy)
		if l < 1 {
			return
		}
		ux, uy := dx/l, dy/l
		hl := minf(maxf(12, o.size*4.5), l*0.9)
		bx, by := b.x-ux*hl, b.y-uy*hl
		m.capsule(a.x, a.y, bx+ux*hl*0.15, by+uy*hl*0.15, o.size)
		hw := hl * 0.46
		m.tri(b.x, b.y, bx-uy*hw, by+ux*hw, bx+uy*hw, by-ux*hw)
	case opRect:
		m.rectShape(a.x, a.y, b.x, b.y, o.size, o.fill)
	case opEllipse:
		m.ellipse(a.x, a.y, b.x, b.y, o.size, o.fill)
	}
}

// renderAll draws the whole operation into an empty mask.
func (o *op) renderAll(m *mask) {
	switch o.kind {
	case opBrush, opErase:
		o.begin(m)
		o.stampFrom(m, 1)
	default:
		o.renderShape(m)
	}
}

func (o *op) bbox() irect {
	if len(o.pts) == 0 {
		return irect{}
	}
	r := irect{1 << 30, 1 << 30, -(1 << 30), -(1 << 30)}
	for _, p := range o.pts {
		r.l, r.t = imin(r.l, fl(p.x)), imin(r.t, fl(p.y))
		r.r, r.b = imax(r.r, cl(p.x)+1), imax(r.b, cl(p.y)+1)
	}
	pad := cl(o.size) + 4
	if o.kind == opArrow {
		pad = cl(o.size*5) + 6
	}
	return r.grow(pad)
}

// ---------- layer ----------

// layer holds committed strokes as premultiplied RGBA at screen size.
type layer struct {
	w, h int
	pix  []byte
}

func newLayer(w, h int) *layer { return &layer{w: w, h: h, pix: make([]byte, w*h*4)} }

func (l *layer) clear() {
	for i := range l.pix {
		l.pix[i] = 0
	}
}

func (l *layer) addMask(m *mask, o *op) {
	for y := m.bb.t; y < m.bb.b; y++ {
		for x := m.bb.l; x < m.bb.r; x++ {
			v := m.a[y*m.w+x]
			if v == 0 {
				continue
			}
			a := float32(v) / 255 * o.opac
			p := l.pix[(y*l.w+x)*4:]
			ia := 1 - a
			p[0] = byte(o.col.r*a + float32(p[0])*ia + 0.5)
			p[1] = byte(o.col.g*a + float32(p[1])*ia + 0.5)
			p[2] = byte(o.col.b*a + float32(p[2])*ia + 0.5)
			p[3] = byte(255*a + float32(p[3])*ia + 0.5)
		}
	}
}

func (l *layer) erase(m *mask) {
	for y := m.bb.t; y < m.bb.b; y++ {
		for x := m.bb.l; x < m.bb.r; x++ {
			v := int(m.a[y*m.w+x])
			if v == 0 {
				continue
			}
			p := l.pix[(y*l.w+x)*4 : (y*l.w+x)*4+4]
			for i := range p {
				p[i] = byte(int(p[i]) * (255 - v) / 255)
			}
		}
	}
}

// over composites the layer onto an opaque canvas.
func (l *layer) over(dst *canvas, r irect) {
	r = r.inter(dst.bounds()).inter(irect{0, 0, l.w, l.h})
	for y := r.t; y < r.b; y++ {
		lp := l.pix[(y*l.w+r.l)*4:]
		dp := dst.row(y)[(r.l-dst.ox)*4:]
		for x := 0; x < r.w(); x++ {
			a := int(lp[x*4+3])
			if a == 0 {
				continue
			}
			ia := 255 - a
			dp[x*4+0] = byte(int(lp[x*4+2]) + int(dp[x*4+0])*ia/255)
			dp[x*4+1] = byte(int(lp[x*4+1]) + int(dp[x*4+1])*ia/255)
			dp[x*4+2] = byte(int(lp[x*4+0]) + int(dp[x*4+2])*ia/255)
			dp[x*4+3] = 255
		}
	}
}

// overMask previews an in-progress stroke on a canvas.
func overMask(dst *canvas, m *mask, o *op, r irect) {
	r = r.inter(dst.bounds()).inter(m.bb)
	for y := r.t; y < r.b; y++ {
		for x := r.l; x < r.r; x++ {
			if v := m.a[y*m.w+x]; v > 0 {
				dst.blend(x, y, o.col, float32(v)/255*o.opac)
			}
		}
	}
}

// ---------- mosaic ----------

func mosaicRect(o *op) irect {
	if len(o.pts) < 2 {
		return irect{}
	}
	a, b := o.pts[0], o.pts[1]
	return irect{fl(minf(a.x, b.x)), fl(minf(a.y, b.y)), fl(maxf(a.x, b.x)), fl(maxf(a.y, b.y))}
}

// mosaicEach calls fn for each pixelation block of the operation.
func mosaicEach(bright *canvas, o *op, fn func(b irect, r, g, bl byte)) {
	rc := mosaicRect(o).inter(bright.bounds())
	step := imax(3, int(o.size))
	for by := rc.t; by < rc.b; by += step {
		for bx := rc.l; bx < rc.r; bx += step {
			b := irect{bx, by, imin(bx+step, rc.r), imin(by+step, rc.b)}
			var sr, sg, sb, n int
			for y := b.t; y < b.b; y++ {
				row := bright.row(y)
				for x := b.l; x < b.r; x++ {
					i := (x - bright.ox) * 4
					sb += int(row[i])
					sg += int(row[i+1])
					sr += int(row[i+2])
					n++
				}
			}
			if n > 0 {
				fn(b, byte(sr/n), byte(sg/n), byte(sb/n))
			}
		}
	}
}

func (l *layer) mosaic(o *op, bright *canvas) {
	mosaicEach(bright, o, func(b irect, r, g, bl byte) {
		for y := b.t; y < b.b; y++ {
			for x := b.l; x < b.r; x++ {
				p := l.pix[(y*l.w+x)*4:]
				p[0], p[1], p[2], p[3] = r, g, bl, 255
			}
		}
	})
}

func previewMosaic(dst *canvas, o *op, bright *canvas, clip irect) {
	mosaicEach(bright, o, func(b irect, r, g, bl byte) {
		b = b.inter(clip).inter(dst.bounds())
		for y := b.t; y < b.b; y++ {
			row := dst.row(y)
			for x := b.l; x < b.r; x++ {
				i := (x - dst.ox) * 4
				row[i], row[i+1], row[i+2], row[i+3] = bl, g, r, 255
			}
		}
	})
}

// ---------- history and final render ----------

type snapshot struct {
	ops   []*op
	texts []textObj
}

func takeSnapshot(ops []*op, texts []textObj) snapshot {
	s := snapshot{ops: make([]*op, len(ops)), texts: make([]textObj, len(texts))}
	copy(s.ops, ops)
	copy(s.texts, texts)
	return s
}

// rebuild redraws the layer from the list of operations.
func rebuild(l *layer, m *mask, ops []*op, bright *canvas) {
	l.clear()
	m.clear()
	for _, o := range ops {
		switch o.kind {
		case opMosaic:
			l.mosaic(o, bright)
		case opErase:
			o.renderAll(m)
			l.erase(m)
			m.clear()
		default:
			o.renderAll(m)
			l.addMask(m, o)
			m.clear()
		}
	}
}

// renderFinal produces the cropped, annotated screenshot.
func renderFinal(bright *canvas, l *layer, texts []textObj, sel irect) *image.RGBA {
	w, h := sel.w(), sel.h()
	c := newCanvas(w, h, sel.l, sel.t)
	for y := sel.t; y < sel.b; y++ {
		copy(c.row(y), bright.row(y)[(sel.l-bright.ox)*4:(sel.r-bright.ox)*4])
	}
	l.over(c, sel)
	for i := range texts {
		if strings.TrimSpace(texts[i].s) != "" {
			drawTextObj(c, &texts[i], sel)
		}
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		s := c.pix[y*w*4 : (y+1)*w*4]
		d := img.Pix[y*img.Stride : y*img.Stride+w*4]
		for i := 0; i < len(d); i += 4 {
			d[i], d[i+1], d[i+2], d[i+3] = s[i+2], s[i+1], s[i], 255
		}
	}
	return img
}
