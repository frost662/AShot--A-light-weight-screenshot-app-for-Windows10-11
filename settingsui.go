package main

// Settings window: layout, drawing and input. Portable, so it can be rendered
// and checked off Windows. settings.go hosts it on Windows.

import (
	"fmt"
	"strings"
)

// Hotkey is a modifier mask (MOD_* bits) plus a virtual-key code. VK 0 = unset.
type Hotkey struct {
	Mods uint32 `json:"mods"`
	VK   uint32 `json:"vk"`
}

// Modifier bits, the same values as Win32 MOD_ALT, MOD_CONTROL and MOD_SHIFT.
const (
	hkAlt   = 0x1
	hkCtrl  = 0x2
	hkShift = 0x4
)

var actionNames = [3]string{"Full screen", "Region", "Active window"}

// keyNameFn turns a virtual-key code into a label. Windows sets it.
var keyNameFn = func(vk uint32) string { return fmt.Sprintf("Key %d", vk) }

func hotkeyString(k Hotkey) string {
	if k.VK == 0 {
		return ""
	}
	s := ""
	if k.Mods&hkCtrl != 0 {
		s += "Ctrl+"
	}
	if k.Mods&hkAlt != 0 {
		s += "Alt+"
	}
	if k.Mods&hkShift != 0 {
		s += "Shift+"
	}
	return s + keyNameFn(k.VK)
}

// Widget ids.
const (
	idTabGen = 1
	idTabOpt = 2
	idFolder = 10
	idKey0   = 20 // 20..22
	idTog0   = 30 // 30..33
	idThemeA = 40
	idThemeB = 41
	idCancel = 50
	idSave   = 51
	idUpdate = 52
	idClose  = 60
)

// Actions the host must carry out after a click or key press.
const (
	sNone = iota
	sBrowse
	sSave
	sCancel
	sUpdate
)

// Text alignment inside a rectangle.
const (
	alL = iota
	alC
	alR
)

const (
	setW = 460 // logical size, before DPI scaling
	setH = 412
)

type sItem struct {
	id    int
	r     irect
	label string
}

type setModel struct {
	k        float32
	W, H     int
	page     int
	folder   string
	toggles  [4]bool // save file, clipboard, notify, start with Windows
	keys     [3]Hotkey
	theme    int
	capture  int  // key box waiting for a key press, -1 for none
	hover    int  // widget id under the mouse, 0 for none
	checking bool // an update check is running
}

func newSetModel(k float32) *setModel {
	m := &setModel{k: k, capture: -1}
	m.W, m.H = m.P(setW), m.P(setH)
	return m
}

func (m *setModel) P(v float32) int { return int(v*m.k + 0.5) }

// R returns a pixel rectangle from logical coordinates.
func (m *setModel) R(x0, y0, x1, y1 float32) irect {
	return irect{m.P(x0), m.P(y0), m.P(x1), m.P(y1)}
}

// layout returns the glass cards and the clickable widgets for the current page.
func (m *setModel) layout() (cards []irect, items []sItem) {
	add := func(id int, r irect, label string) { items = append(items, sItem{id, r, label}) }
	add(idTabGen, m.R(24, 60, 144, 94), "General")
	add(idTabOpt, m.R(152, 60, 272, 94), "Options")
	add(idClose, m.R(412, 18, 436, 42), "")
	add(idCancel, m.R(252, 362, 340, 398), "Cancel")
	add(idSave, m.R(348, 362, 436, 398), "Save")
	label := "Check for updates"
	if m.checking {
		label = "Checking..."
	}
	add(idUpdate, m.R(24, 362, 176, 398), label)

	if m.page == 0 {
		cards = []irect{m.R(24, 108, 436, 192), m.R(24, 204, 436, 350)}
		add(idFolder, m.R(40, 136, 420, 176), "")
		for i := 0; i < 3; i++ {
			y := 232 + 36*float32(i)
			add(idKey0+i, m.R(196, y, 420, y+30), actionNames[i])
		}
		return
	}

	cards = []irect{m.R(24, 108, 436, 222), m.R(24, 234, 436, 298), m.R(24, 312, 436, 352)}
	labels := [4]string{
		"Save to a PNG file",
		"Copy to the clipboard",
		"Show a notification after each capture",
		"Start AShot when I sign in to Windows",
	}
	for i, l := range labels {
		y := 130 + 28*float32(i)
		if i == 3 {
			y = 262 // APPS card
		}
		add(idTog0+i, m.R(32, y, 428, y+28), l)
	}
	add(idThemeA, m.R(240, 318, 326, 346), themes[0].name)
	add(idThemeB, m.R(330, 318, 420, 346), themes[1].name)
	return
}

func (m *setModel) hitTest(x, y int) int {
	_, items := m.layout()
	for _, it := range items {
		if it.r.has(x, y) {
			return it.id
		}
	}
	return 0
}

// move updates the hover state and reports whether anything changed.
func (m *setModel) move(x, y int) bool {
	h := m.hitTest(x, y)
	if h == m.hover {
		return false
	}
	m.hover = h
	return true
}

// down handles a left click.
func (m *setModel) down(x, y int) int {
	id := m.hitTest(x, y)
	switch {
	case id == 0:
		m.capture = -1
	case id == idTabGen:
		m.page, m.capture = 0, -1
	case id == idTabOpt:
		m.page, m.capture = 1, -1
	case id == idClose, id == idCancel:
		return sCancel
	case id == idSave:
		return sSave
	case id == idUpdate:
		return sUpdate
	case id == idFolder:
		return sBrowse
	case id >= idKey0 && id < idKey0+3:
		m.capture = id - idKey0
	case id >= idTog0 && id < idTog0+4:
		m.toggles[id-idTog0] = !m.toggles[id-idTog0]
	case id == idThemeA:
		m.theme = 0
	case id == idThemeB:
		m.theme = 1
	}
	return sNone
}

// key handles a key press. While a hotkey box is waiting, the next key is taken
// as the new shortcut; Backspace or Delete clears it and Esc cancels.
func (m *setModel) key(vk uint32, ctrl, alt, shift bool) int {
	if m.capture < 0 {
		switch vk {
		case 0x1B:
			return sCancel
		case 0x0D:
			return sSave
		}
		return sNone
	}
	switch vk {
	case 0x10, 0x11, 0x12, 0x5B, 0x5C, 0xA0, 0xA1, 0xA2, 0xA3, 0xA4, 0xA5, 0x0D:
		return sNone // modifiers alone, and Enter, do not count
	case 0x1B:
		m.capture = -1
		return sNone
	case 0x08, 0x2E:
		m.keys[m.capture] = Hotkey{}
	default:
		var mods uint32
		if ctrl {
			mods |= hkCtrl
		}
		if alt {
			mods |= hkAlt
		}
		if shift {
			mods |= hkShift
		}
		m.keys[m.capture] = Hotkey{Mods: mods, VK: vk}
	}
	m.capture = -1
	return sNone
}

// problem returns a message if the settings cannot be saved, or "".
func (m *setModel) problem() string {
	if !m.toggles[0] && !m.toggles[1] {
		return `Turn on at least one of "Save to a PNG file" or "Copy to the clipboard".`
	}
	if m.toggles[0] && strings.TrimSpace(m.folder) == "" {
		return `Choose a folder for the screenshots first (or turn off "Save to a PNG file").`
	}
	for i := 0; i < 3; i++ {
		for j := i + 1; j < 3; j++ {
			if m.keys[i].VK != 0 && m.keys[i] == m.keys[j] {
				return fmt.Sprintf(`The same hotkey is set for "%s" and "%s".`, actionNames[i], actionNames[j])
			}
		}
	}
	return ""
}

// ---------- drawing ----------

func (m *setModel) draw(c *canvas) {
	m.drawBG(c)
	cards, items := m.layout()
	rad := float32(m.P(14))
	for _, r := range cards {
		c.glass(float32(r.l), float32(r.t), float32(r.r), float32(r.b), rad, glassTint)
	}
	c.drawText(m.P(24), m.P(16), "AShot", m.P(20), true, 0, iconCol)
	tw := getText("AShot", m.P(20), true, 0).w
	c.drawText(m.P(24+8)+tw, m.P(23), "v"+appVersion, m.P(12), false, 0, iconCol.withA(0.5))
	m.drawCardText(c)
	for _, it := range items {
		m.drawItem(c, it)
	}
}

func (m *setModel) drawBG(c *canvas) {
	t := themes[curTheme]
	W, H := m.W, m.H
	for y := 0; y < H; y++ {
		col := mixc(t.bg0, t.bg1, float32(y)/float32(H))
		col.a = 1
		for x := 0; x < W; x++ {
			c.blend(x, y, col, 1)
		}
	}
	for i, b := range t.blobs {
		cx := t.blobPos[i][0] * float32(W)
		cy := t.blobPos[i][1] * float32(H)
		r := t.blobPos[i][2] * float32(W)
		blob(c, cx, cy, r, b, t.blobPower)
	}
}

// blob adds a soft glow of the given colour.
func blob(c *canvas, cx, cy, r float32, col clr, power float32) {
	b := irect{fl(cx - r), fl(cy - r), cl(cx+r) + 1, cl(cy+r) + 1}.inter(c.bounds())
	for y := b.t; y < b.b; y++ {
		for x := b.l; x < b.r; x++ {
			dx, dy := float32(x)+0.5-cx, float32(y)+0.5-cy
			d := sqrtf(dx*dx+dy*dy) / r
			if d >= 1 {
				continue
			}
			c.blend(x, y, col, power*(1-d)*(1-d))
		}
	}
}

// textIn draws text inside a pixel rectangle, vertically centred.
func (m *setModel) textIn(c *canvas, r irect, s string, size float32, bold bool, col clr, al int) {
	sz := m.P(size)
	t := getText(s, sz, bold, 0)
	x := r.l
	switch al {
	case alC:
		x = r.l + (r.w()-t.w)/2
	case alR:
		x = r.r - t.w
	}
	c.drawText(x, r.t+(r.h()-t.h)/2, s, sz, bold, 0, col)
}

func (m *setModel) drawCardText(c *canvas) {
	dim := iconCol.withA(0.5)
	if m.page == 0 {
		m.textIn(c, m.R(40, 114, 420, 128), "SAVE FOLDER", 11, true, dim, alL)
		m.textIn(c, m.R(40, 210, 420, 224), "HOTKEYS", 11, true, dim, alL)
		m.textIn(c, m.R(40, 210, 420, 224), "click a box, then press keys  ·  Backspace clears", 11, false, dim, alR)
		return
	}
	m.textIn(c, m.R(40, 114, 420, 128), "OUTPUT", 11, true, dim, alL)
	m.textIn(c, m.R(40, 240, 420, 254), "APPS", 11, true, dim, alL)
	m.textIn(c, m.R(40, 318, 230, 346), "Theme", 14, false, iconCol, alL)
}

func textOn(active bool) clr {
	if active {
		return clr{255, 255, 255, 1}
	}
	return iconCol
}

// pill draws a tab, segment or button: gradient when active, glass otherwise.
func (m *setModel) pill(c *canvas, r irect, rad float32, active, hov bool) {
	x0, y0, x1, y1 := float32(r.l), float32(r.t), float32(r.r), float32(r.b)
	if active {
		c.fillRRect(x0, y0, x1, y1, rad, hgrad(x0, x1, accent0, accent1))
		c.strokeRRect(x0+0.5, y0+0.5, x1-0.5, y1-0.5, rad, 1, solid(clr{255, 255, 255, 0.35}))
		return
	}
	c.fillRRect(x0, y0, x1, y1, rad, solid(chipFill))
	if hov {
		c.fillRRect(x0, y0, x1, y1, rad, solid(hoverFill))
	}
	c.strokeRRect(x0+0.5, y0+0.5, x1-0.5, y1-0.5, rad, 1, solid(sepCol))
}

func (m *setModel) drawItem(c *canvas, it sItem) {
	r := it.r
	x0, y0, x1, y1 := float32(r.l), float32(r.t), float32(r.r), float32(r.b)
	rad := float32(m.P(10))
	hov := it.id == m.hover
	ink := iconCol

	switch {
	case it.id == idTabGen, it.id == idTabOpt:
		active := (it.id == idTabGen) == (m.page == 0)
		m.pill(c, r, rad, active, hov)
		m.textIn(c, r, it.label, 14, active, textOn(active), alC)

	case it.id == idSave, it.id == idCancel:
		active := it.id == idSave
		m.pill(c, r, rad, active, hov)
		m.textIn(c, r, it.label, 14, active, textOn(active), alC)

	case it.id == idThemeA, it.id == idThemeB:
		active := m.theme == it.id-idThemeA
		m.pill(c, r, rad, active, hov)
		m.textIn(c, r, it.label, 14, active, textOn(active), alC)

	case it.id == idClose:
		if hov {
			c.fillRRect(x0, y0, x1, y1, rad, solid(clr{255, 80, 90, 0.6}))
		}
		cx, cy := (x0+x1)/2, (y0+y1)/2
		s := 5 * m.k
		w := 1.8 * m.k
		c.line(cx-s, cy-s, cx+s, cy+s, w, ink)
		c.line(cx+s, cy-s, cx-s, cy+s, w, ink)

	case it.id == idFolder:
		c.fillRRect(x0, y0, x1, y1, rad, solid(fieldFill))
		if hov {
			c.strokeRRect(x0+0.5, y0+0.5, x1-0.5, y1-0.5, rad, 1, solid(accentCol.withA(0.6)))
		}
		// folder glyph
		fx, fy := x0+14*m.k, (y0+y1)/2
		c.strokeRRect(fx, fy-5*m.k, fx+14*m.k, fy+5*m.k, 2*m.k, 1.6*m.k, solid(ink.withA(0.8)))
		text, col := m.folder, ink
		if strings.TrimSpace(text) == "" {
			text, col = "Choose a folder...", ink.withA(0.45)
		}
		m.textIn(c, irect{r.l + m.P(36), r.t, r.r - m.P(70), r.b}, text, 13, false, col, alL)
		m.textIn(c, irect{r.r - m.P(70), r.t, r.r - m.P(12), r.b}, "Browse", 12, true, ink.withA(0.6), alR)

	case it.id >= idKey0 && it.id < idKey0+3:
		i := it.id - idKey0
		capturing := m.capture == i
		c.fillRRect(x0, y0, x1, y1, rad, solid(fieldFill))
		if capturing {
			c.strokeRRect(x0+0.75, y0+0.75, x1-0.75, y1-0.75, rad, 1.6*m.k, hgrad(x0, x1, accent0, accent1))
		} else if hov {
			c.strokeRRect(x0+0.5, y0+0.5, x1-0.5, y1-0.5, rad, 1, solid(accentCol.withA(0.5)))
		}
		m.textIn(c, irect{m.P(40), r.t, m.P(190), r.b}, it.label, 14, false, ink, alL)
		text, col := hotkeyString(m.keys[i]), ink
		switch {
		case capturing:
			text, col = "Press keys...   (Esc cancels)", accentCol
		case text == "":
			text, col = "(none)", ink.withA(0.4)
		}
		m.textIn(c, irect{r.l + m.P(12), r.t, r.r - m.P(12), r.b}, text, 13, capturing, col, alL)

	case it.id == idUpdate:
		m.pill(c, r, rad, false, hov)
		m.textIn(c, r, it.label, 14, false, ink, alC)

	case it.id >= idTog0 && it.id < idTog0+4:
		i := it.id - idTog0
		if hov {
			c.fillRRect(x0, y0, x1, y1, rad, solid(hoverFill))
		}
		m.textIn(c, irect{m.P(40), r.t, r.r, r.b}, it.label, 14, false, ink, alL)
		sw := irect{m.P(372), r.t + m.P(3), m.P(420), r.b - m.P(3)}
		sx0, sx1 := float32(sw.l), float32(sw.r)
		sy0, sy1 := float32(sw.t), float32(sw.b)
		rr := (sy1 - sy0) / 2
		cy := (sy0 + sy1) / 2
		on := m.toggles[i]
		if on {
			c.fillRRect(sx0, sy0, sx1, sy1, rr, hgrad(sx0, sx1, accent0, accent1))
		} else {
			c.fillRRect(sx0, sy0, sx1, sy1, rr, solid(trackCol))
		}
		kx := sx0 + rr
		if on {
			kx = sx1 - rr
		}
		c.fillCircle(kx, cy+0.8, rr-1.5, solid(clr{0, 0, 0, 0.25}))
		c.fillCircle(kx, cy, rr-2, solid(clr{255, 255, 255, 1}))
	}
}
