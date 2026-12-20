package main

import (
	"fmt"
	"regexp"
	"strconv"
)

// Screenshots are saved as screenshot01.png, screenshot02.png, and so on.
var shotNameRE = regexp.MustCompile(`(?i)^screenshot(\d+)\.png$`)

// nextShotNumber returns the number for the next screenshot: one more than the
// highest number used in the folder, so a number that is already taken is never
// chosen. Files with other names are ignored.
func nextShotNumber(names []string) int {
	next := 1
	for _, name := range names {
		m := shotNameRE.FindStringSubmatch(name)
		if m == nil {
			continue
		}
		if v, err := strconv.Atoi(m[1]); err == nil && v >= next {
			next = v + 1
		}
	}
	return next
}

// shotFileName gives the file name for a screenshot number, such as screenshot01.png.
func shotFileName(n int) string {
	return fmt.Sprintf("screenshot%02d.png", n)
}
