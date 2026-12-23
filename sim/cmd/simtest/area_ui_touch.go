package main

import (
	"fmt"
	"image"
	"strings"
)

// tapAt taps the screen at p.
func (u *uiRig) tapAt(p image.Point) string { return u.ctl(fmt.Sprintf("touch %d %d", p.X, p.Y)) }

// touchpath moves fingers over the screen (protocol B): each path
// x0,y0,x1,y1 in steps reports 30 ms apart, then lifts them.
func (u *uiRig) touchpath(steps int, paths ...[4]int) string {
	var line strings.Builder
	fmt.Fprintf(&line, "touchpath %d 30", steps)
	for _, p := range paths {
		fmt.Fprintf(&line, " %d,%d,%d,%d", p[0], p[1], p[2], p[3])
	}
	return u.ctl(line.String())
}
