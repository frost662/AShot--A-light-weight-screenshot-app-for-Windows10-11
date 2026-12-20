package main

// Pasting plain text into the text tool. Portable: the Windows side supplies
// the clipboard reader through clipboardTextFn.

import "strings"

// clipboardTextFn returns the clipboard's text, or "" if there is none.
var clipboardTextFn = func() string { return "" }

// pasteText inserts the clipboard text at the caret of the text being edited.
func (e *editor) pasteText() {
	t := e.textByID(e.selText)
	if !e.editing || t == nil {
		return
	}
	s := clipboardTextFn()
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\t", "    ")
	s = strings.Map(func(r rune) rune {
		if r < 32 && r != '\n' {
			return -1 // drop other control characters
		}
		return r
	}, s)
	if s == "" {
		return
	}
	ins := []rune(s)
	runes := []rune(t.s)
	e.caret = iclamp(e.caret, 0, len(runes))

	e.touch(t.box().grow(e.P(14)))
	out := make([]rune, 0, len(runes)+len(ins))
	out = append(out, runes[:e.caret]...)
	out = append(out, ins...)
	out = append(out, runes[e.caret:]...)
	t.s = string(out)
	e.caret += len(ins)
	e.touch(t.box().grow(e.P(14)))
	e.ch()
}
