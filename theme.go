package main

// Colour themes. applyTheme copies one theme into the globals that the
// drawing code reads. Portable.

type theme struct {
	name      string
	bg0, bg1  clr
	blobs     [3]clr
	blobPos   [3][3]float32 // centre x, centre y, radius as fractions of width
	blobPower float32
	tint      clr // glass panel tint
	acc0      clr
	acc1      clr
	accent    clr // accent used for outlines and text highlights
	ink       clr
	hover     clr
	chip      clr
	field     clr
	sep       clr
	track     clr
	shadow    clr
	dim       int // brightness of the dimmed screenshot behind the editor (0-256)
}

var themes = [2]theme{
	{
		name:      "Neon",
		bg0:       hexc(0x07060F, 1),
		bg1:       hexc(0x140B2E, 1),
		blobs:     [3]clr{hexc(0x00E5FF, 1), hexc(0xFF2BD6, 1), hexc(0x7B2CFF, 1)},
		blobPos:   [3][3]float32{{0.10, 0.12, 0.55}, {0.95, 0.90, 0.55}, {0.55, 0.45, 0.45}},
		blobPower: 0.42,
		tint:      clr{10, 8, 26, 0.58},
		acc0:      hexc(0x00E5FF, 1),
		acc1:      hexc(0xFF2BD6, 1),
		accent:    hexc(0x5CF2FF, 1),
		ink:       clr{255, 255, 255, 0.95},
		hover:     clr{255, 255, 255, 0.14},
		chip:      clr{255, 255, 255, 0.06},
		field:     clr{0, 0, 0, 0.32},
		sep:       clr{255, 255, 255, 0.14},
		track:     clr{255, 255, 255, 0.20},
		shadow:    clr{0, 200, 255, 0.05},
		dim:       96,
	},
	{
		name:      "White",
		bg0:       hexc(0xF4F7FF, 1),
		bg1:       hexc(0xE3EAF8, 1),
		blobs:     [3]clr{hexc(0x9ED8FF, 1), hexc(0xFFC2E6, 1), hexc(0xC9B8FF, 1)},
		blobPos:   [3][3]float32{{0.10, 0.12, 0.55}, {0.95, 0.90, 0.55}, {0.55, 0.45, 0.45}},
		blobPower: 0.50,
		tint:      clr{255, 255, 255, 0.58},
		acc0:      hexc(0x3B82F6, 1),
		acc1:      hexc(0x8B5CF6, 1),
		accent:    hexc(0x2563EB, 1),
		ink:       clr{24, 28, 42, 0.94},
		hover:     clr{0, 0, 0, 0.06},
		chip:      clr{0, 0, 0, 0.04},
		field:     clr{255, 255, 255, 0.55},
		sep:       clr{0, 0, 0, 0.12},
		track:     clr{0, 0, 0, 0.14},
		shadow:    clr{40, 70, 140, 0.05},
		dim:       176,
	},
}

// Globals read by the drawing code. applyTheme sets them.
var (
	curTheme                                         int
	hoverFill, chipFill, fieldFill, sepCol, trackCol clr
	shadowCol                                        clr
	dimMul                                           = 112
)

func applyTheme(i int) {
	if i < 0 || i >= len(themes) {
		i = 0
	}
	t := themes[i]
	curTheme = i
	glassTint = t.tint
	accent0, accent1, accentCol = t.acc0, t.acc1, t.accent
	iconCol = t.ink
	iconDim = t.ink.withA(0.32)
	hoverFill, chipFill, fieldFill = t.hover, t.chip, t.field
	sepCol, trackCol, shadowCol = t.sep, t.track, t.shadow
	dimMul = t.dim
}
