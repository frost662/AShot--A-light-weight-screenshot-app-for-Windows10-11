package main

// The region editor: selection, tools, text, history and input handling.
// Platform independent; region.go (Windows) feeds it events and pixels.

import (
	"image"
	"strings"
	"time"
)

// Tools (also toolbar button ids).
const (
	tSelect = 1 + iota
	tBrush
	tLine
	tArrow
	tRect
	tEllipse
	tText
	tMosaic
	tEraser
	tEyedrop
)

// Other widget ids.
const (
	bColor   = 20
	bUndo    = 21
	bRedo    = 22
	bSaveAs  = 30
	bCopy    = 31
	bSave    = 32
	bClose   = 33
	bDone    = 34
	bOCR     = 35
	cBrush0  = 40 // + brush type
	cOutline = 50
	cFilled  = 51
	cBold    = 52
	cShadow  = 53
	cFont0   = 54 // + font index
	sSize    = 60
	sOpac    = 61
	wWheel   = 70
	cSwatch0 = 100
)

// Results the host must carry out.
const (
	actNone = iota
	actDefault
	actCopy
	actSave
	actSaveAs
	actClose
	actOCR // copy the text in the screenshot
)

// Mouse modes.
const (
	mIdle = iota
	mNew
	mMove
	mResize
	mDraw
	mTextMove
	mTextSize
	mUI
)

// Cursor shapes the host should show.
const (
	curArrow = iota
	curCross
	curIBeam
	curMove
	curNS
	curWE
	curNWSE
	curNESW
	curHand
)

const (
	wBtn = iota + 1
	wChip
	wSlider
	wSwatch
	wWheelW
)

const (
	slotLine = numBrushes + iota
	slotArrow
	slotRect
	slotEllipse
	slotText
	slotMosaic
	slotEraser
	numSlots
)

var swatchColors = [9]uint32{0xFF4D4F, 0xFF9F1A, 0xFFD93D, 0x34D27B, 0x2FB8FF, 0x4C7DFF, 0xB25CFF, 0xFFFFFF, 0x111111}

type widget struct {
	kind  int
	id    int
	r     irect
	on    bool
	dis   bool
	tip   string
	label string
	v     float32
	col   clr
	font  int
}

type editor struct {
	pickBack int
	bright   *canvas
	W, H     int
	k        float32

	has            bool
	x0, y0, x1, y1 int
	mode           int
	hdl            int
	eL, eR, eT, eB bool
	mdx, mdy       int

	tool, brush        int
	sizes, opacs       [numSlots]float32
	col                clr
	hue, sat, val      float32
	fill, bold, shadow bool
	font               int
	wheelOpen          bool
	drag               int // widget id being dragged
	wheelPart          int

	lay   *layer
	msk   *mask
	ops   []*op
	texts []textObj
	hist  []snapshot
	hpos  int
	cur   *op

	nextID     int
	selText    int
	editing    bool
	caret      int
	hiSur      rune
	tdx, tdy   int
	tStartSize int
	tStartW    int
	tMoved     bool
	propDirty  bool
	erasedText bool
	guideX     int
	guideY     int

	widgets []widget
	panels  []irect
	vb, hb  irect
	tipR    irect
	built   bool
	hover   int
	mx, my  int

	dirty  irect
	lastB  irect
	chg    bool
	action int

	lastClick time.Time
	lastCX    int
	lastCY    int
	seed      uint32
}

func newEditor(bright *canvas, dpi int) *editor {
	e := &editor{bright: bright, W: bright.w, H: bright.h, k: float32(dpi) / 96}
	e.lay = newLayer(e.W, e.H)
	e.msk = newMask(e.W, e.H)
	e.tool = tSelect
	e.pickBack = tBrush
	e.brush = brPen
	e.sizes = [numSlots]float32{4, 10, 22, 28, 26, 4, 4, 5, 4, 4, 22, 14, 22}
	for i := range e.opacs {
		e.opacs[i] = 1
	}
	e.opacs[brHigh], e.opacs[brAir] = 0.45, 0.8
	e.setColor(hexc(swatchColors[0], 1))
	e.hist = []snapshot{takeSnapshot(nil, nil)}
	e.guideX, e.guideY = -1, -1
	e.hover = -1
	e.seed = 0x9E3779B9
	return e
}

func (e *editor) P(v float32) int { return int(v*e.k + 0.5) }

func (e *editor) screen() irect { return irect{0, 0, e.W, e.H} }

// ---------- selection geometry ----------

func (e *editor) selRect() irect {
	r := irect{e.x0, e.y0, e.x1, e.y1}
	if r.l > r.r {
		r.l, r.r = r.r, r.l
	}
	if r.t > r.b {
		r.t, r.b = r.b, r.t
	}
	return r.inter(e.screen())
}

func (e *editor) hasSel() bool {
	r := e.selRect()
	return e.has && r.w() >= 2 && r.h() >= 2
}

// ui reports whether the toolbars are showing.
func (e *editor) ui() bool { return e.hasSel() && e.mode != mNew }

func (e *editor) handlePos(i int) (int, int) {
	r := e.selRect()
	mx, my := (r.l+r.r)/2, (r.t+r.b)/2
	switch i {
	case 0:
		return r.l, r.t
	case 1:
		return mx, r.t
	case 2:
		return r.r, r.t
	case 3:
		return r.r, my
	case 4:
		return r.r, r.b
	case 5:
		return mx, r.b
	case 6:
		return r.l, r.b
	}
	return r.l, my
}

func (e *editor) hitHandle(x, y int) int {
	if !e.ui() {
		return -1
	}
	rad := e.P(7)
	for i := 0; i < 8; i++ {
		hx, hy := e.handlePos(i)
		if iabs(x-hx) <= rad && iabs(y-hy) <= rad {
			return i
		}
	}
	return -1
}

// ---------- dirty tracking ----------

func (e *editor) touch(r irect) { e.dirty = e.dirty.union(r.inter(e.screen())) }

func (e *editor) ch() { e.chg = true; e.built = false }

func (e *editor) bounds() irect {
	if !e.has {
		return e.screen()
	}
	r := e.selRect().grow(e.P(44))
	if e.ui() {
		e.ensure()
		for _, p := range e.panels {
			r = r.union(p.grow(e.P(36)))
		}
	}
	return r.inter(e.screen())
}

func (e *editor) wrap(fn func()) {
	e.chg = false
	fn()
	if e.chg {
		nb := e.bounds()
		e.touch(e.lastB.union(nb))
		e.lastB = nb
	}
}

// takeDirty returns the screen area to repaint. Glass panels blur what is
// behind them, so a panel is always repainted as a whole.
func (e *editor) takeDirty() irect {
	d := e.dirty
	e.dirty = irect{}
	if d.empty() {
		return d
	}
	if e.ui() {
		e.ensure()
		for pass := 0; pass < 2; pass++ {
			for _, p := range e.panels {
				if pg := p.grow(e.P(36)); d.overlaps(pg) {
					d = d.union(pg)
				}
			}
		}
	}
	return d.inter(e.screen())
}

// ---------- tool properties ----------

func (e *editor) slot() int {
	switch e.tool {
	case tBrush:
		return e.brush
	case tLine:
		return slotLine
	case tArrow:
		return slotArrow
	case tRect:
		return slotRect
	case tEllipse:
		return slotEllipse
	case tMosaic:
		return slotMosaic
	case tEraser:
		return slotEraser
	}
	return slotText
}

func sizeRange(slot int) (float32, float32) {
	switch slot {
	case brPen, brDash:
		return 1, 30
	case brCalli:
		return 3, 40
	case brHigh:
		return 8, 50
	case brAir, brSpray:
		return 8, 60
	case slotText:
		return 10, 120
	case slotMosaic:
		return 4, 40
	case slotEraser:
		return 4, 80
	}
	return 1, 24
}

// textTarget is the text object the property controls currently edit, if any.
func (e *editor) textTarget() *textObj {
	if e.selText == 0 || (e.tool != tSelect && e.tool != tText) {
		return nil
	}
	return e.textByID(e.selText)
}

func (e *editor) textByID(id int) *textObj {
	for i := range e.texts {
		if e.texts[i].id == id {
			return &e.texts[i]
		}
	}
	return nil
}

func (e *editor) getSize() float32 {
	if t := e.textTarget(); t != nil {
		return float32(t.size)
	}
	return e.sizes[e.slot()]
}

func (e *editor) getOpac() float32 {
	if t := e.textTarget(); t != nil {
		return t.opacity
	}
	return e.opacs[e.slot()]
}

func (e *editor) setSize(v float32) {
	lo, hi := sizeRange(e.slot())
	v = clampf(v, lo, hi)
	e.sizes[e.slot()] = v
	if t := e.textTarget(); t != nil {
		t.size = int(v + 0.5)
		e.propDirty = true
	}
}

func (e *editor) setOpac(v float32) {
	v = clampf(v, 0.1, 1)
	e.opacs[e.slot()] = v
	if t := e.textTarget(); t != nil {
		t.opacity = v
		e.propDirty = true
	}
}

func (e *editor) setColor(c clr) {
	c.a = 1
	e.col = c
	e.hue, e.sat, e.val = rgb2hsv(c.r, c.g, c.b)
	if t := e.textTarget(); t != nil {
		t.col = c
		e.propDirty = true
	}
}

func (e *editor) setHSV(h, s, v float32) {
	e.hue, e.sat, e.val = h, s, v
	r, g, b := hsv2rgb(h, s, v)
	e.col = clr{r, g, b, 1}
	if t := e.textTarget(); t != nil {
		t.col = e.col
		e.propDirty = true
	}
}

func (e *editor) setTool(t int) {
	if e.tool == t {
		return
	}
	e.finishEdit()
	if t == tEyedrop {
		e.pickBack = e.tool
	}
	e.tool = t
	if t != tSelect && t != tText {
		e.selText = 0
	}
}

// ---------- history ----------

func (e *editor) push() {
	e.hist = append(e.hist[:e.hpos+1], takeSnapshot(e.ops, e.texts))
	if len(e.hist) > 80 {
		e.hist = e.hist[1:]
	}
	e.hpos = len(e.hist) - 1
	e.touchSel()
}

func (e *editor) restore(i int) {
	e.finishEdit()
	if i < 0 || i >= len(e.hist) {
		return
	}
	e.hpos = i
	s := e.hist[i]
	e.ops = append([]*op(nil), s.ops...)
	e.texts = append([]textObj(nil), s.texts...)
	rebuild(e.lay, e.msk, e.ops, e.bright)
	if e.textByID(e.selText) == nil {
		e.selText = 0
	}
	e.touchSel()
	e.ch()
}

func (e *editor) undo() {
	if e.editing {
		e.finishEdit()
	}
	if e.hpos > 0 {
		e.restore(e.hpos - 1)
	}
}

func (e *editor) redo() {
	if e.hpos < len(e.hist)-1 {
		e.restore(e.hpos + 1)
	}
}

func (e *editor) touchSel() { e.touch(e.selRect().grow(e.P(8))) }

func (e *editor) resetAnnotations() {
	e.ops, e.texts, e.cur = nil, nil, nil
	e.selText, e.editing = 0, false
	e.lay.clear()
	e.hist = []snapshot{takeSnapshot(nil, nil)}
	e.hpos = 0
}

// ---------- widgets and layout ----------

func (e *editor) ensure() {
	if !e.built {
		e.build()
		e.built = true
	}
}

func (e *editor) hitWidget(x, y int) int {
	e.ensure()
	for i := range e.widgets {
		if e.widgets[i].r.has(x, y) {
			return i
		}
	}
	return -1
}

func (e *editor) inPanels(x, y int) bool {
	e.ensure()
	for _, p := range e.panels {
		if p.has(x, y) {
			return true
		}
	}
	return false
}

func (e *editor) sizeValue01() float32 {
	lo, hi := sizeRange(e.slot())
	return (e.getSize() - lo) / (hi - lo)
}

func (e *editor) build() {
	e.widgets = e.widgets[:0]
	e.panels = e.panels[:0]
	e.tipR = irect{}
	if !e.ui() {
		return
	}
	P := e.P
	sr := e.selRect()
	bw, pad, gap := P(36), P(6), P(10)
	sepH := P(9)

	type item struct {
		id  int
		sep bool
	}
	vitems := []item{{tSelect, false}, {0, true}, {tBrush, false}, {tLine, false}, {tArrow, false}, {tRect, false},
		{tEllipse, false}, {0, true}, {tText, false}, {tMosaic, false}, {tEraser, false}, {0, true},
		{tEyedrop, false}, {bColor, false}, {0, true}, {bUndo, false}, {bRedo, false}}
	vh := 2 * pad
	for _, it := range vitems {
		if it.sep {
			vh += sepH
		} else {
			vh += bw
		}
	}
	vw := bw + 2*pad
	vx := sr.r + gap
	if vx+vw > e.W {
		vx = sr.l - gap - vw
	}
	if vx < 0 {
		vx = sr.r - vw - pad
	}
	vy := iclamp(sr.t, 0, imax(0, e.H-vh))
	e.vb = irect{vx, vy, vx + vw, vy + vh}

	hitems := []item{{bOCR, false}, {bSaveAs, false}, {bCopy, false}, {bSave, false}, {0, true}, {bClose, false}, {bDone, false}}
	hw := 2 * pad
	for _, it := range hitems {
		if it.sep {
			hw += sepH
		} else {
			hw += bw
		}
	}
	hh := bw + 2*pad
	hx := imax(sr.r-hw, 0)
	hy := sr.b + gap
	if hy+hh > e.H {
		hy = sr.t - gap - hh
	}
	if hy < 0 {
		hy = sr.b - hh - pad
	}
	e.hb = irect{hx, hy, hx + hw, hy + hh}
	if e.vb.overlaps(e.hb) {
		if nx := e.vb.l - gap - hw; nx >= 0 {
			e.hb.l, e.hb.r = nx, nx+hw
		} else if nx = e.vb.r + gap; nx+hw <= e.W {
			e.hb.l, e.hb.r = nx, nx+hw
		}
	}
	e.panels = append(e.panels, e.vb, e.hb)

	tips := map[int]string{
		tSelect: "Select / move (V)", tBrush: "Brush (B)", tLine: "Line (L)", tArrow: "Arrow (A)",
		tRect: "Rectangle (R)", tEllipse: "Ellipse (O)", tText: "Text (T)", tMosaic: "Blur / mosaic (M)",
		tEraser: "Eraser (E)", tEyedrop: "Pick colour from screenshot (I)", bColor: "Colour", bUndo: "Undo (Ctrl+Z)", bRedo: "Redo (Ctrl+Y)",
		bOCR: "Copy text from screenshot (X)", bSaveAs: "Save as...", bCopy: "Copy (Ctrl+C)", bSave: "Save (Ctrl+S)", bClose: "Close (Esc)",
		bDone: "Done (Enter)",
	}
	y := e.vb.t + pad
	for _, it := range vitems {
		if it.sep {
			y += sepH
			continue
		}
		w := widget{kind: wBtn, id: it.id, r: irect{e.vb.l + pad, y, e.vb.l + pad + bw, y + bw}, tip: tips[it.id]}
		w.on = it.id == e.tool && it.id <= tEyedrop
		switch it.id {
		case bColor:
			w.on = e.wheelOpen
		case bUndo:
			w.dis = e.hpos == 0 && !e.editing
		case bRedo:
			w.dis = e.hpos >= len(e.hist)-1
		}
		e.widgets = append(e.widgets, w)
		y += bw
	}
	x := e.hb.l + pad
	for _, it := range hitems {
		if it.sep {
			x += sepH
			continue
		}
		e.widgets = append(e.widgets, widget{kind: wBtn, id: it.id, r: irect{x, e.hb.t + pad, x + bw, e.hb.t + pad + bw}, tip: tips[it.id]})
		x += bw
	}

	// ----- option panel -----
	const (
		rBrush = iota
		rFill
		rText
		rSize
		rOpac
		rSwatch
		rWheel
	)
	var rows []int
	textCtx := e.textTarget() != nil || e.tool == tText
	switch {
	case textCtx:
		rows = []int{rText, rSize, rOpac, rSwatch}
	case e.tool == tBrush:
		rows = []int{rBrush, rSize, rOpac, rSwatch}
	case e.tool == tLine || e.tool == tArrow:
		rows = []int{rSize, rOpac, rSwatch}
	case e.tool == tRect || e.tool == tEllipse:
		rows = []int{rFill, rSize, rOpac, rSwatch}
	case e.tool == tMosaic || e.tool == tEraser:
		rows = []int{rSize}
	}
	if e.wheelOpen {
		if len(rows) == 0 {
			rows = []int{rSwatch}
		}
		rows = append(rows, rWheel)
	}
	if len(rows) == 0 {
		return
	}
	rowH := map[int]int{rBrush: 36, rFill: 36, rText: 36, rSize: 40, rOpac: 40, rSwatch: 28, rWheel: 196}
	pw := P(240)
	ph := 2 * P(12)
	for i, r := range rows {
		ph += P(float32(rowH[r]))
		if i > 0 {
			ph += P(8)
		}
	}
	px := e.vb.r + gap
	onRight := e.vb.l >= sr.l+sr.w()/2
	if !onRight {
		px = e.vb.l - gap - pw
	}
	if px+pw > e.W {
		px = e.vb.l - gap - pw
	}
	if px < 0 {
		px = e.vb.r + gap
	}
	py := iclamp(e.vb.t, P(8), imax(P(8), e.H-ph-P(8)))
	pp := irect{px, py, px + pw, py + ph}
	e.panels = append(e.panels, pp)

	inL, inR := pp.l+P(12), pp.r-P(12)
	cy := pp.t + P(12)
	for _, r := range rows {
		h := P(float32(rowH[r]))
		row := irect{inL, cy, inR, cy + h}
		switch r {
		case rBrush:
			names := [numBrushes]string{"Pen", "Calligraphy", "Highlighter", "Airbrush", "Spray", "Dashed"}
			cw := P(32)
			gp := (row.w() - numBrushes*cw) / (numBrushes - 1)
			for i := 0; i < numBrushes; i++ {
				cx := row.l + i*(cw+gp)
				e.widgets = append(e.widgets, widget{kind: wChip, id: cBrush0 + i, r: irect{cx, row.t + P(2), cx + cw, row.b - P(2)},
					on: e.brush == i, tip: names[i]})
			}
		case rFill:
			cw := (row.w() - P(8)) / 2
			e.widgets = append(e.widgets,
				widget{kind: wChip, id: cOutline, r: irect{row.l, row.t + P(2), row.l + cw, row.b - P(2)}, on: !e.fill, label: "Outline"},
				widget{kind: wChip, id: cFilled, r: irect{row.r - cw, row.t + P(2), row.r, row.b - P(2)}, on: e.fill, label: "Filled"})
		case rText:
			t := e.textTarget()
			bold, shadow, font := e.bold, e.shadow, e.font
			if t != nil {
				bold, shadow, font = t.bold, t.shadow, t.font
			}
			cw := P(36)
			gp := (row.w() - 5*cw) / 4
			ids := []int{cFont0, cFont0 + 1, cFont0 + 2, cBold, cShadow}
			for i, id := range ids {
				cx := row.l + i*(cw+gp)
				w := widget{kind: wChip, id: id, r: irect{cx, row.t + P(2), cx + cw, row.b - P(2)}}
				switch id {
				case cBold:
					w.on, w.tip = bold, "Bold"
				case cShadow:
					w.on, w.tip = shadow, "Shadow"
				default:
					w.on, w.font, w.tip = font == id-cFont0, id-cFont0, []string{"Sans", "Serif", "Mono"}[id-cFont0]
				}
				e.widgets = append(e.widgets, w)
			}
		case rSize:
			label := "Size"
			if e.tool == tMosaic {
				label = "Block"
			}
			e.widgets = append(e.widgets, widget{kind: wSlider, id: sSize, r: row, v: e.sizeValue01(), label: label})
		case rOpac:
			e.widgets = append(e.widgets, widget{kind: wSlider, id: sOpac, r: row, v: (e.getOpac() - 0.1) / 0.9, label: "Opacity"})
		case rSwatch:
			sw := P(20)
			gp := (row.w() - 10*sw) / 9
			for i := 0; i < 10; i++ {
				cx := row.l + i*(sw+gp)
				w := widget{kind: wSwatch, r: irect{cx, row.t + (row.h()-sw)/2, cx + sw, row.t + (row.h()-sw)/2 + sw}}
				if i < 9 {
					w.id = cSwatch0 + i
					w.col = hexc(swatchColors[i], 1)
				} else {
					w.id = bColor
					w.on = e.wheelOpen
				}
				e.widgets = append(e.widgets, w)
			}
		case rWheel:
			side := P(176)
			wx := row.l + (row.w()-side)/2
			e.widgets = append(e.widgets, widget{kind: wWheelW, id: wWheel, r: irect{wx, row.t, wx + side, row.t + side}})
		}
		cy += h + P(8)
	}

	// ----- tooltip -----
	if e.hover >= 0 && e.hover < len(e.widgets) && e.drag == 0 && e.mode == mIdle {
		w := e.widgets[e.hover]
		if w.tip != "" {
			tw := getText(w.tip, P(12), false, 0).w + P(20)
			th := P(26)
			var r irect
			switch {
			case w.r.t >= e.hb.t && w.r.b <= e.hb.b && w.r.l >= e.hb.l && w.r.r <= e.hb.r:
				r = irect{w.r.l + (w.r.w()-tw)/2, e.hb.b + P(8), 0, 0}
				if r.t+th > e.H {
					r.t = e.hb.t - P(8) - th
				}
			case w.r.l >= e.vb.l && w.r.r <= e.vb.r:
				if onRight {
					r = irect{e.vb.l - P(8) - tw, w.r.t + (w.r.h()-th)/2, 0, 0}
				} else {
					r = irect{e.vb.r + P(8), w.r.t + (w.r.h()-th)/2, 0, 0}
				}
			default:
				r = irect{w.r.l + (w.r.w()-tw)/2, w.r.t - P(8) - th, 0, 0}
			}
			r.l = iclamp(r.l, 4, imax(4, e.W-tw-4))
			r.r, r.b = r.l+tw, r.t+th
			e.tipR = r
			e.panels = append(e.panels, r)
		}
	}
}

// ---------- mouse ----------

func (e *editor) onDown(x, y int, now time.Time) { e.wrap(func() { e.down(x, y, now) }) }
func (e *editor) onMove(x, y int)                { e.wrap(func() { e.move(x, y) }) }
func (e *editor) onUp()                          { e.wrap(func() { e.up() }) }

func (e *editor) down(x, y int, now time.Time) {
	dbl := now.Sub(e.lastClick) < 450*time.Millisecond && iabs(x-e.lastCX) < 6 && iabs(y-e.lastCY) < 6
	e.lastClick, e.lastCX, e.lastCY = now, x, y
	e.mx, e.my = x, y

	if e.ui() {
		if i := e.hitWidget(x, y); i >= 0 {
			e.press(e.widgets[i], x, y)
			e.ch()
			return
		}
		if e.inPanels(x, y) {
			return
		}
	}
	if e.wheelOpen {
		e.wheelOpen = false
		e.ch()
	}
	sr := e.selRect()

	if h := e.hitHandle(x, y); h >= 0 {
		e.finishEdit()
		e.mode, e.hdl = mResize, h
		e.eL, e.eR, e.eT, e.eB = h == 0 || h == 6 || h == 7, h >= 2 && h <= 4, h <= 2, h >= 4 && h <= 6
		e.x0, e.y0, e.x1, e.y1 = sr.l, sr.t, sr.r, sr.b
		e.ch()
		return
	}

	if e.ui() && e.tool == tEyedrop {
		if sr.has(x, y) {
			e.pickColor(x, y)
		}
		return
	}
	if e.ui() && sr.has(x, y) {
		// text: handle on the selected one, existing text, or a new text
		if t := e.textTarget(); t != nil {
			bx := t.box().grow(e.P(4))
			if iabs(x-bx.r) <= e.P(9) && iabs(y-bx.b) <= e.P(9) && !e.editing {
				e.mode, e.tStartSize, e.tStartW = mTextSize, t.size, imax(1, t.box().w())
				return
			}
		}
		if e.tool == tSelect || e.tool == tText {
			if i := e.textAt(x, y); i >= 0 {
				t := &e.texts[i]
				if e.editing && t.id == e.selText {
					e.caret = e.caretAt(t, x, y)
					e.ch()
					return
				}
				e.finishEdit()
				e.selText = t.id
				if e.tool == tText || dbl {
					e.beginEdit(t, x, y)
				} else {
					e.mode, e.tdx, e.tdy, e.tMoved = mTextMove, x-t.x, y-t.y, false
					e.syncFromText(t)
				}
				e.ch()
				return
			}
			e.finishEdit()
			if e.selText != 0 {
				e.selText = 0
				e.ch()
			}
		}
		switch e.tool {
		case tSelect:
			e.mode = mMove
			e.mdx, e.mdy = x-sr.l, y-sr.t
			e.x0, e.y0, e.x1, e.y1 = sr.l, sr.t, sr.r, sr.b
			e.ch()
			return
		case tText:
			sz := int(e.sizes[slotText] + 0.5)
			lh := getText("Ag", sz, e.bold, e.font).lh
			e.nextID++
			e.texts = append(e.texts, textObj{id: e.nextID, x: x, y: y - lh/2, size: sz, bold: e.bold,
				font: e.font, shadow: e.shadow, col: e.col, opacity: e.opacs[slotText]})
			e.selText, e.editing, e.caret = e.nextID, true, 0
			e.ch()
			return
		default:
			e.startOp(x, y)
			return
		}
	}

	// start a new selection
	e.finishEdit()
	e.resetAnnotations()
	e.has, e.mode = true, mNew
	e.x0, e.y0, e.x1, e.y1 = x, y, x, y
	e.touch(e.screen())
	e.ch()
}

func (e *editor) syncFromText(t *textObj) {
	e.bold, e.shadow, e.font = t.bold, t.shadow, t.font
	e.sizes[slotText] = float32(t.size)
	e.opacs[slotText] = t.opacity
	e.col = t.col
	e.hue, e.sat, e.val = rgb2hsv(t.col.r, t.col.g, t.col.b)
}

func (e *editor) startOp(x, y int) {
	e.seed = e.seed*1664525 + 1013904223
	o := &op{col: e.col, opac: e.opacs[e.slot()], size: e.sizes[e.slot()], seed: e.seed, fill: e.fill,
		pts: []fpt{{float32(x), float32(y)}}}
	switch e.tool {
	case tBrush:
		o.kind, o.brush = opBrush, e.brush
	case tLine:
		o.kind = opLine
	case tArrow:
		o.kind = opArrow
	case tRect:
		o.kind = opRect
	case tEllipse:
		o.kind = opEllipse
	case tMosaic:
		o.kind, o.opac = opMosaic, 1
	case tEraser:
		o.kind, o.opac = opErase, 1
	}
	if o.kind >= opLine && o.kind <= opMosaic {
		o.pts = append(o.pts, o.pts[0])
	}
	e.cur, e.mode = o, mDraw
	e.msk.clear()
	switch o.kind {
	case opBrush:
		o.begin(e.msk)
		e.touch(irect{x, y, x + 1, y + 1}.grow(int(o.size) + 4))
	case opErase:
		o.begin(e.msk)
		e.applyErase()
	}
}

func (e *editor) applyErase() {
	e.lay.erase(e.msk)
	e.touch(e.msk.bb)
	e.msk.clear()
	// erasing also removes text it touches
	o := e.cur
	p := o.pts[len(o.pts)-1]
	r := int(o.size/2) + 2
	for i := 0; i < len(e.texts); i++ {
		if b := e.texts[i].box(); b.overlaps(irect{int(p.x) - r, int(p.y) - r, int(p.x) + r, int(p.y) + r}) && !(e.editing && e.texts[i].id == e.selText) {
			e.touch(b.grow(e.P(8)))
			e.texts = append(e.texts[:i], e.texts[i+1:]...)
			e.erasedText = true
			i--
		}
	}
}

func (e *editor) move(x, y int) {
	prev := irect{e.mx, e.my, e.mx + 1, e.my + 1}
	e.mx, e.my = x, y
	ring := e.P(30)
	switch e.mode {
	case mNew:
		e.x1, e.y1 = x, y
		e.ch()
	case mResize:
		if e.eL {
			e.x0 = x
		}
		if e.eR {
			e.x1 = x
		}
		if e.eT {
			e.y0 = y
		}
		if e.eB {
			e.y1 = y
		}
		e.ch()
	case mMove:
		w, h := e.x1-e.x0, e.y1-e.y0
		nx := iclamp(x-e.mdx, 0, e.W-w)
		ny := iclamp(y-e.mdy, 0, e.H-h)
		e.x0, e.y0, e.x1, e.y1 = nx, ny, nx+w, ny+h
		e.ch()
	case mDraw:
		o := e.cur
		switch o.kind {
		case opBrush, opErase:
			i := len(o.pts)
			o.pts = append(o.pts, fpt{float32(x), float32(y)})
			o.stampFrom(e.msk, i)
			if o.kind == opErase {
				e.applyErase()
			} else {
				e.touch(e.msk.bb)
			}
			a := o.pts[i-1]
			e.touch(irect{int(a.x), int(a.y), x + 1, y + 1}.grow(int(o.size) + 6))
		default:
			e.touch(o.bbox())
			o.pts[1] = fpt{float32(x), float32(y)}
			e.msk.clear()
			o.renderShape(e.msk)
			e.touch(o.bbox())
		}
		e.touch(prev.grow(ring))
	case mTextMove:
		if t := e.textByID(e.selText); t != nil {
			e.touch(t.box().grow(e.P(10)))
			t.x, t.y = e.snapText(t, x-e.tdx, y-e.tdy)
			e.touch(t.box().grow(e.P(10)))
			e.tMoved = true
			e.touchSel()
		}
	case mTextSize:
		if t := e.textByID(e.selText); t != nil {
			e.touch(t.box().grow(e.P(12)))
			r := float32(x-t.x) / float32(e.tStartW)
			t.size = iclamp(int(float32(e.tStartSize)*r+0.5), 10, 160)
			e.sizes[slotText] = float32(t.size)
			e.touch(t.box().grow(e.P(12)))
			e.ch()
		}
	case mUI:
		e.dragUI(x, y)
		e.ch()
	default:
		if e.tool == tEyedrop {
			e.touch(prev.grow(e.P(150)))
			e.touch(irect{x, y, x + 1, y + 1}.grow(e.P(150)))
		}
		if e.ui() {
			i := e.hitWidget(x, y)
			if i != e.hover {
				e.hover = i
				e.built = false
				e.touchSel()
				e.touch(e.vb)
				e.touch(e.hb)
			}
		}
		if e.hasSel() && (e.tool == tBrush || e.tool == tEraser || e.tool == tLine || e.tool == tArrow || e.tool == tRect || e.tool == tEllipse) {
			e.touch(prev.grow(ring))
			e.touch(irect{x, y, x + 1, y + 1}.grow(ring))
		}
	}
}

func (e *editor) up() {
	m := e.mode
	e.mode = mIdle
	switch m {
	case mNew, mResize, mMove:
		r := e.selRect()
		e.x0, e.y0, e.x1, e.y1 = r.l, r.t, r.r, r.b
		if r.w() < 3 || r.h() < 3 {
			e.has = false
			e.touch(e.screen())
		}
		e.touch(e.screen().inter(r.grow(e.P(60))))
		e.ch()
	case mDraw:
		o := e.cur
		e.cur = nil
		ok := true
		switch o.kind {
		case opBrush:
			e.lay.addMask(e.msk, o)
		case opErase:
			ok = true
		case opMosaic:
			rc := mosaicRect(o)
			ok = rc.w() > 2 && rc.h() > 2
			if ok {
				e.lay.mosaic(o, e.bright)
			}
		default:
			a, b := o.pts[0], o.pts[1]
			ok = iabs(int(a.x-b.x))+iabs(int(a.y-b.y)) > 2
			if ok {
				e.lay.addMask(e.msk, o)
			}
		}
		e.touch(e.msk.bb)
		e.touch(o.bbox())
		e.msk.clear()
		if ok {
			e.ops = append(e.ops, o)
			e.push()
		} else if e.erasedText {
			e.push()
		}
		e.erasedText = false
		e.touchSel()
		e.ch()
	case mTextMove:
		e.guideX, e.guideY = -1, -1
		if e.tMoved {
			e.push()
		}
		e.touchSel()
	case mTextSize:
		e.push()
		e.ch()
	case mUI:
		e.drag, e.wheelPart = 0, 0
		if e.propDirty {
			e.propDirty = false
			e.push()
		}
		e.ch()
	}
}

func (e *editor) onWheel(delta int) {
	e.wrap(func() {
		if !e.ui() || e.tool == tSelect && e.textTarget() == nil {
			return
		}
		step := float32(1)
		if lo, hi := sizeRange(e.slot()); hi-lo > 40 {
			step = 2
		}
		if delta < 0 {
			step = -step
		}
		e.setSize(e.getSize() + step)
		if e.propDirty {
			e.propDirty = false
			e.push()
		}
		e.touchSel()
		e.ch()
	})
}

// ---------- widgets: press / drag ----------

func (e *editor) press(w widget, x, y int) {
	switch {
	case w.id >= cSwatch0 && w.id < cSwatch0+9:
		e.setColor(hexc(swatchColors[w.id-cSwatch0], 1))
		e.afterProp(true)
	case w.id >= tSelect && w.id <= tEyedrop:
		e.setTool(w.id)
		e.wheelOpen = false
	case w.id == bColor:
		e.wheelOpen = !e.wheelOpen
	case w.id == bUndo:
		e.undo()
	case w.id == bRedo:
		e.redo()
	case w.id == bOCR:
		e.action = actOCR
	case w.id == bSaveAs:
		e.action = actSaveAs
	case w.id == bCopy:
		e.action = actCopy
	case w.id == bSave:
		e.action = actSave
	case w.id == bClose:
		e.action = actClose
	case w.id == bDone:
		e.action = actDefault
	case w.id >= cBrush0 && w.id < cBrush0+numBrushes:
		e.finishEdit()
		e.brush = w.id - cBrush0
		e.tool = tBrush
		e.selText = 0
	case w.id == cOutline || w.id == cFilled:
		e.fill = w.id == cFilled
	case w.id == cBold:
		e.bold = !e.bold
		if t := e.textTarget(); t != nil {
			t.bold = e.bold
			e.afterProp(true)
		}
	case w.id == cShadow:
		e.shadow = !e.shadow
		if t := e.textTarget(); t != nil {
			t.shadow = e.shadow
			e.afterProp(true)
		}
	case w.id >= cFont0 && w.id < cFont0+3:
		e.font = w.id - cFont0
		if t := e.textTarget(); t != nil {
			t.font = e.font
			e.afterProp(true)
		}
	case w.id == sSize || w.id == sOpac:
		e.mode, e.drag = mUI, w.id
		e.dragUI(x, y)
	case w.id == wWheel:
		cx, cy := float32(w.r.l+w.r.r)/2, float32(w.r.t+w.r.b)/2
		R := float32(w.r.w()) / 2
		d := sqrtf((float32(x)-cx)*(float32(x)-cx) + (float32(y)-cy)*(float32(y)-cy))
		if d > R-float32(e.P(18))-float32(e.P(4)) {
			e.wheelPart = 1
		} else {
			e.wheelPart = 2
		}
		e.mode, e.drag = mUI, w.id
		e.dragUI(x, y)
	}
}

// afterProp commits a property change that applied to a selected text.
func (e *editor) afterProp(push bool) {
	if e.propDirty && push {
		e.propDirty = false
		e.push()
	}
	if t := e.textByID(e.selText); t != nil {
		e.touch(t.box().grow(e.P(12)))
	}
}

func (e *editor) wheelGeom() (cx, cy, R, ringW, left, top, side float32) {
	for _, w := range e.widgets {
		if w.id == wWheel {
			cx, cy = float32(w.r.l+w.r.r)/2, float32(w.r.t+w.r.b)/2
			R = float32(w.r.w()) / 2
			ringW = float32(e.P(18))
			ri := R - ringW - float32(e.P(6))
			side = ri * 1.38
			left, top = cx-side/2, cy-side/2
			return
		}
	}
	return
}

func (e *editor) dragUI(x, y int) {
	switch e.drag {
	case sSize, sOpac:
		for _, w := range e.widgets {
			if w.id == e.drag {
				pad := float32(e.P(8))
				v := clampf((float32(x)-float32(w.r.l)-pad)/(float32(w.r.w())-2*pad), 0, 1)
				if e.drag == sSize {
					lo, hi := sizeRange(e.slot())
					e.setSize(float32(int(lo + (hi-lo)*v + 0.5)))
				} else {
					e.setOpac(0.1 + 0.9*v)
				}
			}
		}
	case wWheel:
		cx, cy, _, _, left, top, side := e.wheelGeom()
		if e.wheelPart == 1 {
			ang := atan2deg(float32(y)-cy, float32(x)-cx)
			e.setHSV(ang, e.sat, e.val)
		} else {
			s := clampf((float32(x)-left)/side, 0, 1)
			v := clampf(1-(float32(y)-top)/side, 0, 1)
			e.setHSV(e.hue, s, v)
		}
	}
	if t := e.textByID(e.selText); t != nil {
		e.touch(t.box().grow(e.P(12)))
	}
}

// ---------- text editing ----------

func (e *editor) lineHeight(t *textObj) int { return getText("Ag", t.size, t.bold, t.font).lh }

func (e *editor) textAt(x, y int) int {
	for i := len(e.texts) - 1; i >= 0; i-- {
		if e.texts[i].box().grow(e.P(4)).has(x, y) {
			return i
		}
	}
	return -1
}

func (e *editor) beginEdit(t *textObj, x, y int) {
	e.editing = true
	e.selText = t.id
	e.caret = e.caretAt(t, x, y)
}

func (e *editor) caretAt(t *textObj, x, y int) int {
	lh := imax(1, e.lineHeight(t))
	line := iclamp((y-t.y)/lh, 0, strings.Count(t.s, "\n"))
	runes := []rune(t.s)
	start, n := 0, 0
	for i, r := range runes {
		if n == line {
			break
		}
		if r == '\n' {
			n++
			start = i + 1
		}
	}
	end := start
	for end < len(runes) && runes[end] != '\n' {
		end++
	}
	best, bd := start, 1<<30
	for i := start; i <= end; i++ {
		w := getText(string(runes[start:i]), t.size, t.bold, t.font).w
		if d := iabs(t.x + w - x); d < bd {
			best, bd = i, d
		}
	}
	return best
}

func (e *editor) caretPos(t *textObj) (int, int, int) {
	runes := []rune(t.s)
	c := iclamp(e.caret, 0, len(runes))
	before := string(runes[:c])
	lines := strings.Split(before, "\n")
	lh := e.lineHeight(t)
	return t.x + getText(lines[len(lines)-1], t.size, t.bold, t.font).w, t.y + (len(lines)-1)*lh, lh
}

func (e *editor) finishEdit() {
	if !e.editing {
		return
	}
	e.editing = false
	t := e.textByID(e.selText)
	if t == nil {
		return
	}
	e.touch(t.box().grow(e.P(14)))
	if strings.TrimSpace(t.s) == "" {
		for i := range e.texts {
			if e.texts[i].id == t.id {
				e.texts = append(e.texts[:i], e.texts[i+1:]...)
				break
			}
		}
		e.selText = 0
		return
	}
	e.push()
}

func (e *editor) onChar(c rune) {
	e.wrap(func() {
		t := e.textByID(e.selText)
		if !e.editing || t == nil {
			if e.ui() {
				e.shortcut(c)
			}
			return
		}
		switch {
		case c >= 0xD800 && c < 0xDC00:
			e.hiSur = c
			return
		case c >= 0xDC00 && c < 0xE000:
			if e.hiSur == 0 {
				return
			}
			c = 0x10000 + (e.hiSur-0xD800)<<10 + (c - 0xDC00)
			e.hiSur = 0
		case c == 10: // Ctrl+Enter
			e.finishEdit()
			e.ch()
			return
		case c < 32 && c != 8 && c != 13:
			return
		case c == 127:
			return
		}
		e.touch(t.box().grow(e.P(14)))
		runes := []rune(t.s)
		e.caret = iclamp(e.caret, 0, len(runes))
		switch c {
		case 8:
			if e.caret > 0 {
				runes = append(runes[:e.caret-1], runes[e.caret:]...)
				e.caret--
			}
		case 13:
			runes = append(runes[:e.caret], append([]rune{'\n'}, runes[e.caret:]...)...)
			e.caret++
		default:
			runes = append(runes[:e.caret], append([]rune{c}, runes[e.caret:]...)...)
			e.caret++
		}
		t.s = string(runes)
		e.touch(t.box().grow(e.P(14)))
		e.ch()
	})
}

func (e *editor) shortcut(c rune) {
	m := map[rune]int{'v': tSelect, 'b': tBrush, 'l': tLine, 'a': tArrow, 'r': tRect, 'o': tEllipse, 't': tText, 'm': tMosaic, 'e': tEraser, 'i': tEyedrop}
	if c >= 'A' && c <= 'Z' {
		c += 32
	}
	if c == 'x' {
		e.action = actOCR
		return
	}
	if t, ok := m[c]; ok {
		e.setTool(t)
		e.ch()
	}
}

// onKey handles non-character keys. It returns true if the key was used.
func (e *editor) onKey(vk int, ctrl, shift bool) bool {
	used := true
	e.wrap(func() {
		t := e.textByID(e.selText)
		editing := e.editing && t != nil
		switch {
		case ctrl && vk == 'Z':
			if shift {
				e.redo()
			} else {
				e.undo()
			}
		case ctrl && vk == 'Y':
			e.redo()
		case ctrl && vk == 'V' && editing:
			e.pasteText()
		case ctrl && vk == 'C' && e.ui() && !editing:
			e.action = actCopy
		case ctrl && vk == 'S' && e.ui():
			e.action = actSave
		case editing && (vk == 0x25 || vk == 0x27 || vk == 0x24 || vk == 0x23 || vk == 0x2E):
			runes := []rune(t.s)
			e.caret = iclamp(e.caret, 0, len(runes))
			switch vk {
			case 0x25:
				e.caret = imax(0, e.caret-1)
			case 0x27:
				e.caret = imin(len(runes), e.caret+1)
			case 0x24: // Home
				for e.caret > 0 && runes[e.caret-1] != '\n' {
					e.caret--
				}
			case 0x23: // End
				for e.caret < len(runes) && runes[e.caret] != '\n' {
					e.caret++
				}
			case 0x2E:
				if e.caret < len(runes) {
					t.s = string(append(runes[:e.caret], runes[e.caret+1:]...))
				}
			}
			e.touch(t.box().grow(e.P(14)))
			e.ch()
		case !editing && t != nil && vk == 0x2E:
			e.touch(t.box().grow(e.P(14)))
			for i := range e.texts {
				if e.texts[i].id == t.id {
					e.texts = append(e.texts[:i], e.texts[i+1:]...)
					break
				}
			}
			e.selText = 0
			e.push()
			e.ch()
		case !editing && t != nil && (vk == 0x0D || vk == 0x71):
			e.beginEdit(t, t.x+1<<20, t.y)
			e.ch()
		case !editing && t != nil && vk >= 0x25 && vk <= 0x28:
			step := 1
			if shift {
				step = 10
			}
			e.touch(t.box().grow(e.P(14)))
			switch vk {
			case 0x25:
				t.x -= step
			case 0x27:
				t.x += step
			case 0x26:
				t.y -= step
			case 0x28:
				t.y += step
			}
			e.touch(t.box().grow(e.P(14)))
			e.push()
		case vk == 0x0D && !editing && e.ui():
			e.action = actDefault
		default:
			used = false
		}
	})
	return used
}

// escape handles the Esc key and reports whether the overlay should close.
func (e *editor) escape() bool {
	closeIt := false
	e.wrap(func() {
		switch {
		case e.editing:
			e.finishEdit()
		case e.wheelOpen:
			e.wheelOpen = false
		case e.selText != 0:
			e.selText = 0
		default:
			closeIt = true
		}
		e.touchSel()
		e.ch()
	})
	return closeIt
}

// snapText aligns a moving text to the selection centre/edges and to other texts.
func (e *editor) snapText(t *textObj, nx, ny int) (int, int) {
	b := t.box()
	w, h := b.w(), b.h()
	sr := e.selRect()
	th := e.P(6)
	pad := e.P(10)
	e.guideX, e.guideY = -1, -1
	type cand struct{ pos, line int }
	xs := []cand{{sr.l + pad, sr.l + pad}, {(sr.l + sr.r - w) / 2, (sr.l + sr.r) / 2}, {sr.r - w - pad, sr.r - pad}}
	ys := []cand{{sr.t + pad, sr.t + pad}, {(sr.t + sr.b - h) / 2, (sr.t + sr.b) / 2}, {sr.b - h - pad, sr.b - pad}}
	for i := range e.texts {
		o := &e.texts[i]
		if o.id == t.id {
			continue
		}
		ob := o.box()
		xs = append(xs, cand{ob.l, ob.l}, cand{ob.l + (ob.w()-w)/2, ob.l + ob.w()/2})
		ys = append(ys, cand{ob.t, ob.t}, cand{ob.t + (ob.h()-h)/2, ob.t + ob.h()/2})
	}
	bd := th + 1
	for _, c := range xs {
		if d := iabs(nx - c.pos); d < bd {
			bd, e.guideX = d, c.line
			nx = c.pos
		}
	}
	bd = th + 1
	for _, c := range ys {
		if d := iabs(ny - c.pos); d < bd {
			bd, e.guideY = d, c.line
			ny = c.pos
		}
	}
	return nx, ny
}

// ---------- cursor ----------

func (e *editor) cursorAt(x, y int) int {
	if !e.has || e.mode == mNew {
		return curCross
	}
	switch e.mode {
	case mMove, mTextMove:
		return curMove
	case mDraw:
		return curCross
	case mUI:
		return curHand
	}
	if e.ui() {
		if i := e.hitWidget(x, y); i >= 0 {
			return curHand
		}
		if e.inPanels(x, y) {
			return curArrow
		}
		if h := e.hitHandle(x, y); h >= 0 {
			return [8]int{curNWSE, curNS, curNESW, curWE, curNWSE, curNS, curNESW, curWE}[h]
		}
		if e.selRect().has(x, y) {
			if t := e.textTarget(); t != nil {
				bx := t.box().grow(e.P(4))
				if iabs(x-bx.r) <= e.P(9) && iabs(y-bx.b) <= e.P(9) && !e.editing {
					return curNWSE
				}
			}
			if (e.tool == tSelect || e.tool == tText) && e.textAt(x, y) >= 0 {
				if e.editing || e.tool == tText {
					return curIBeam
				}
				return curMove
			}
			switch e.tool {
			case tSelect:
				return curMove
			case tText:
				return curIBeam
			}
		}
	}
	return curCross
}

// ---------- output ----------

func (e *editor) render() *image.RGBA {
	e.finishEdit()
	return renderFinal(e.bright, e.lay, e.texts, e.selRect())
}
