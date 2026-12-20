//go:build !windows

package main

import "testing"

func TestPasteText(t *testing.T) {
	clipboardTextFn = func() string { return "there\r\nfriend" }
	defer func() { clipboardTextFn = func() string { return "" } }()

	bg := scene(300, 200)
	e := newEditor(bg, 96)
	e.has, e.x0, e.y0, e.x1, e.y1 = true, 0, 0, 300, 200
	e.nextID++
	e.texts = append(e.texts, textObj{id: e.nextID, s: "hi ", size: 20, opacity: 1})
	e.selText, e.editing, e.caret = e.nextID, true, 3

	e.onKey('V', true, false)
	if got := e.texts[0].s; got != "hi there\nfriend" {
		t.Fatalf("pasted text = %q", got)
	}
	if e.caret != 3+len("there\nfriend") {
		t.Fatalf("caret = %d", e.caret)
	}
}
