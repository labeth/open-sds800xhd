// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"fmt"
	"time"

	"github.com/labeth/open-sds800xhd/app/internal/mmio"
)

// regWrite is one write this program makes itself to the MAP register plane
// (0x80040000 + 4·Idx), or with idxACQ added to the ACQ plane (0x80030000
// + 4·Idx): what it is and where the specs say so. Everything
// else that reaches the hardware is the app's own code (package
// scopeboard), called as the app calls it.
type regWrite struct {
	Idx          int
	Val          uint16
	Name, Source string
}

// idxACQ marks an index of the ACQ plane.
const idxACQ = 0x1000

// The sources of the writes.
const (
	srcNarrow  = "spec 07 §3.1, §7.7: 804 with a side menu open"
	srcMapping = "spec 07 §7.10 group 19 (the app: mapengine.PixelMapping)"
	srcSplit   = "spec 07 §7.4, zoom off (the app: mapengine.ZoomSplit)"
	srcZoomAcq = "spec 03 §6.5, zoom off (the app: package acq)"
	srcBlank   = "spec 07 §3.2 (the app: mapengine.ShowWaveforms)"
)

// pulse is the name of MAP 0x08F.
const pulse = "display update"

// The program's own writes. They set documented values only, and
// writeRestore undoes every one of them: it is the app's start-up layout.
var (
	// writeNarrow asks for ten divisions in 804 columns.
	writeNarrow = []regWrite{{0x0C4, 804, "columns of the waveform on the screen", srcNarrow}}
	// writeWide goes back to 1000 columns.
	writeWide = []regWrite{{0x0C4, 1000, "columns of the waveform on the screen", srcMapping}}
	// writeLatch is the display update pulse.
	writeLatch = []regWrite{{0x08F, 1, pulse, srcMapping}, {0x08F, 0, pulse, srcMapping}}
	// writeBlank hides the waveform plane, writeShow shows it.
	writeBlank = []regWrite{{0x0FF, 1, "waveform plane hidden", srcBlank}}
	writeShow  = []regWrite{{0x0FF, 0, "waveform plane shown", srcBlank}}
	// writeRestore is the start-up layout: no split, 1000 columns, shown.
	writeRestore = []regWrite{
		{idxACQ + 0x089, 0, "zoom off in the acquisition", srcZoomAcq},
		{0x10A, 0, "zoom window off", srcSplit},
		{0x090, 1, "row counts valid", srcSplit},
		{0x091, 480, "rows in all", srcSplit},
		{0x092, 480, "rows of the main window", srcSplit},
		{0x093, 0, "rows of the gap", srcSplit},
		{0x08F, 1, pulse, srcSplit},
		{0x08F, 0, pulse, srcSplit},
		{0x0C3, 1000, "columns of the waveform in the source", srcMapping},
		{0x0C4, 1000, "columns of the waveform on the screen", srcMapping},
		{0x0C5, 0xA0, "horizontal offset", srcMapping},
		{0x0C6, 0x9E, "horizontal offset", srcMapping},
		{0x0C7, 0x3FF, "last pixel of the upper window: no zoom", srcMapping},
		{0x08F, 1, pulse, srcMapping},
		{0x08F, 0, pulse, srcMapping},
		{0x0FF, 0, "waveform plane shown", srcBlank},
	}
)

// notSafe are the questions this program leaves open because answering
// them would need a write the specs do not vouch for.
var notSafe = []string{
	"Moving the waveform plane (MAP 0x0C5, 0x0C6): the specs give one start-up value each and no meaning for others.",
	"Any width but 804 and 1000 columns (MAP 0x0C4): no other value is documented for the time display.",
	"The upper window's pixel with zoom on (MAP 0x0C7): its formula has a term the specs mark UNVERIFIED (07 §7.4).",
	"The mixer's transparency and base colour (MAP 0x0FA, 0x0F9): the equation is UNVERIFIED (07 §3.2). The program photographs how a half-transparent patch looks at the app's own setting and changes nothing.",
	"The colours of the traces (MAP 0x097 to 0x09F): the specs say to leave them at their reset values (07 §7.1).",
	"The touch controller's own settings (/proc/gt9xx_config): writing them can disable the touch panel. The program only listens.",
}

// writeEntry is a write as the report lists it.
type writeEntry struct {
	AtMs   int64  `json:"at_ms"`
	Why    string `json:"why"`
	Reg    string `json:"register"`
	Val    uint16 `json:"value"`
	Name   string `json:"name"`
	Source string `json:"source"`
}

// maxWriteLog bounds the report's list; the count goes on.
const maxWriteLog = 400

// registers makes the program's own writes and keeps their list. It writes
// plain values, never read-modify-write, on its own view of the plane: the
// board's view keeps its shadow, and neither relies on the other's.
type registers struct {
	acq   *mmio.Plane
	mp    *mmio.Plane
	start time.Time
	log   []writeEntry
	n     int
}

// newRegisters writes through the two planes.
// TRLC-LINKS: REQ-HD-020
func newRegisters(acq, mp *mmio.Plane) *registers {
	return &registers{acq: acq, mp: mp, start: time.Now()}
}

// do makes the writes ws in order, for the reason why.
// TRLC-LINKS: REQ-HD-020
func (r *registers) do(why string, ws ...[]regWrite) {
	for _, l := range ws {
		for _, w := range l {
			p, name, idx := r.mp, "MAP", w.Idx
			if idx >= idxACQ {
				p, name, idx = r.acq, "ACQ", idx-idxACQ
			}
			p.Set(idx, w.Val)
			r.n++
			if len(r.log) < maxWriteLog {
				r.log = append(r.log, writeEntry{
					AtMs: time.Since(r.start).Milliseconds(), Why: why,
					Reg: fmt.Sprintf("%s 0x%03X", name, idx), Val: w.Val, Name: w.Name, Source: w.Source,
				})
			}
		}
	}
}
