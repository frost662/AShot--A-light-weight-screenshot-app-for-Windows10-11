package main

import "testing"

func TestNextShotNumber(t *testing.T) {
	cases := []struct {
		names []string
		want  int
	}{
		{nil, 1},
		{[]string{"Screenshot_2026-12-21_00-51-58.png"}, 1},
		{[]string{"screenshot01.png"}, 2},
		{[]string{"screenshot01.png", "screenshot02.png", "notes.txt"}, 3},
		{[]string{"screenshot07.png", "screenshot02.png"}, 8}, // gaps are not reused
		{[]string{"SCREENSHOT9.PNG"}, 10},                     // case and digits
		{[]string{"screenshot100.png", "screenshot01.png"}, 101},
		{[]string{"screenshot01.png.bak", "myscreenshot03.png"}, 1},
	}
	for _, c := range cases {
		if got := nextShotNumber(c.names); got != c.want {
			t.Errorf("nextShotNumber(%v) = %d, want %d", c.names, got, c.want)
		}
	}
}

func TestShotFileName(t *testing.T) {
	if got := shotFileName(1); got != "screenshot01.png" {
		t.Errorf("got %q", got)
	}
	if got := shotFileName(120); got != "screenshot120.png" {
		t.Errorf("got %q", got)
	}
}
