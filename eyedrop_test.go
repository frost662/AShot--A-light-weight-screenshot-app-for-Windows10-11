//go:build !windows

package main

import (
	"image"
	"image/png"
	"os"
	"testing"
)

func TestEyedropper(t *testing.T) {
	bg := scene(400, 300)
	e := newEditor(bg, 96)
	e.has, e.x0, e.y0, e.x1, e.y1 = true, 0, 0, 400, 300
	e.setTool(tEyedrop)
	e.pickColor(100, 100)
	p := bg.at(100, 100)
	if e.col.r != float32(p[2]) || e.col.g != float32(p[1]) || e.col.b != float32(p[0]) {
		t.Fatalf("picked %v, want screen pixel %v", e.col, p)
	}
	if e.tool == tEyedrop {
		t.Fatal("eyedropper should switch back to the previous tool")
	}

	e.setTool(tEyedrop)
	e.onMove(180, 150)
	out := newCanvas(400, 300, 0, 0)
	e.draw(out)
	img := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 400; x++ {
			q := out.pix[(y*400+x)*4:]
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = q[2], q[1], q[0], 255
		}
	}
	f, _ := os.Create("/tmp/eyedrop.png")
	png.Encode(f, img)
	f.Close()
}
