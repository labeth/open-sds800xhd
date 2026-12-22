// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"syscall"
	"time"
)

// The program listens to the touch panel beside the app's own reader, on
// the same event node, because it needs what the app leaves out: the
// kernel's time of every report and the movements under 2 px. It only
// reads; it does not grab the node and does not touch the controller.

// contact is one finger in one report.
type contact struct {
	Slot, ID, X, Y int
}

// touchReport is one report of the panel (up to SYN_REPORT).
type touchReport struct {
	T        time.Time // the kernel's time stamp
	Contacts []contact
	Protocol byte // 'B' slots, 'A' lists, 'S' a single contact
	Dropped  bool // the kernel's queue overflowed before this report
}

// The input event codes (linux/input-event-codes.h).
const (
	evSyn, evKey, evAbs        = 0, 1, 3
	synReport, synMT, synDrop  = 0, 2, 3
	absX, absY                 = 0x00, 0x01
	absMTSlot, absMTID         = 0x2f, 0x39
	absMTX, absMTY             = 0x35, 0x36
	btnTouch                   = 0x14A
	maxSlots                   = 32
	inputEventSize             = 24
	touchName                  = "goodix-ts"
	touchList                  = "/proc/bus/input/devices"
	protoB, protoA, protoS     = 'B', 'A', 'S'
	stillPx, dragPx, contactPx = 2, 13, 80
)

// touchDecoder turns input events into reports.
type touchDecoder struct {
	slots   [maxSlots]contact
	slot    int
	proto   byte
	list    []contact // protocol A, within a report
	x, y    int
	seenXY  bool
	btn     bool
	dropped bool
}

// newTouchDecoder has no finger down.
// TRLC-LINKS: REQ-HD-020
func newTouchDecoder() *touchDecoder {
	d := &touchDecoder{proto: protoS}
	for i := range d.slots {
		d.slots[i] = contact{Slot: i, ID: -1}
	}
	return d
}

// feed takes one struct input_event; ok at the end of a report.
// TRLC-LINKS: REQ-HD-020
func (d *touchDecoder) feed(b []byte) (r touchReport, ok bool) {
	le := binary.LittleEndian
	typ, code, v := le.Uint16(b[16:]), le.Uint16(b[18:]), int(int32(le.Uint32(b[20:]))) //nolint:gosec // G115: an evdev value is a signed 32-bit field
	switch typ {
	case evAbs:
		d.abs(code, v)
	case evKey:
		if code == btnTouch {
			d.btn = v != 0
		}
	case evSyn:
		switch code {
		case synMT:
			d.proto = protoA
			if d.seenXY {
				d.list = append(d.list, contact{Slot: len(d.list), ID: len(d.list), X: d.x, Y: d.y})
			}
			d.seenXY = false
		case synDrop:
			d.dropped = true
		case synReport:
			t := time.Unix(int64(le.Uint64(b)), int64(le.Uint64(b[8:]))*1000) //nolint:gosec // G115: a kernel time stamp
			return d.report(t), true
		}
	}
	return r, false
}

// abs takes a position, slot or tracking id.
// TRLC-LINKS: REQ-HD-020
func (d *touchDecoder) abs(code uint16, v int) {
	switch code {
	case absMTSlot:
		d.proto, d.slot = protoB, min(max(v, 0), maxSlots-1)
	case absMTID:
		if d.proto != protoA {
			d.proto = protoB
			d.slots[d.slot].ID = v
		}
	case absMTX:
		d.slots[d.slot].X, d.x, d.seenXY = v, v, true
	case absMTY:
		d.slots[d.slot].Y, d.y, d.seenXY = v, v, true
	case absX:
		d.x = v
	case absY:
		d.y = v
	}
}

// report is the contacts now.
// TRLC-LINKS: REQ-HD-020
func (d *touchDecoder) report(t time.Time) touchReport {
	r := touchReport{T: t, Protocol: d.proto, Dropped: d.dropped}
	d.dropped = false
	switch d.proto {
	case protoB:
		for _, c := range d.slots {
			if c.ID >= 0 {
				r.Contacts = append(r.Contacts, c)
			}
		}
	case protoA:
		r.Contacts = append(r.Contacts, d.list...)
		d.list, d.seenXY = d.list[:0], false
	default:
		if d.btn {
			r.Contacts = []contact{{X: d.x, Y: d.y}}
		}
	}
	return r
}

// openTouch starts the reader of the touch panel's event node; the channel
// closes when the node cannot be read any more.
// TRLC-LINKS: REQ-HD-020
func openTouch(log func(string, ...any)) (<-chan touchReport, error) {
	b, err := os.ReadFile(touchList)
	if err != nil {
		return nil, err
	}
	node, err := inputNode(string(b), touchName)
	if err != nil {
		return nil, err
	}
	fd, err := syscall.Open(node, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", node, err)
	}
	ch := make(chan touchReport, 1024)
	go func() {
		defer close(ch)
		d := newTouchDecoder()
		var buf [inputEventSize]byte
		for {
			n, err := syscall.Read(fd, buf[:])
			if errors.Is(err, syscall.EINTR) || errors.Is(err, syscall.EAGAIN) {
				continue
			}
			if err != nil || n != len(buf) {
				log("touch panel: read %d bytes: %v", n, err)
				return
			}
			if r, ok := d.feed(buf[:]); ok {
				select {
				case ch <- r:
				default: // nobody measures: old reports are worthless
				}
			}
		}
	}()
	return ch, nil
}

// inputNode is the event node of the named device in a listing of
// /proc/bus/input/devices.
// TRLC-LINKS: REQ-HD-020
func inputNode(list, name string) (string, error) {
	match := false
	for l := range strings.SplitSeq(list, "\n") {
		if s, ok := strings.CutPrefix(l, "N: Name="); ok {
			match = strings.Trim(s, `"`) == name
		}
		if s, ok := strings.CutPrefix(l, "H: Handlers="); ok && match {
			for h := range strings.FieldsSeq(s) {
				if strings.HasPrefix(h, "event") {
					return "/dev/input/" + h, nil
				}
			}
		}
	}
	return "", fmt.Errorf("no input device named %s", name)
}

// touchStats is what a stretch of reports says about the panel.
type touchStats struct {
	Reports  int
	Most     int // contacts at once
	MostIn   int // reports with that many
	Protocol byte
	Dropped  int     // queue overflows
	Left     int     // contacts still down in the last report
	Swaps    int     // contacts that changed places between two reports
	PeriodMs float64 // median time between reports while a finger moves
	WorstMs  float64 // the longest of 99 %
}

// gap is the longest time between two reports of one touch: beyond it the
// panel was at rest (a still finger may send nothing).
const gap = 200 * time.Millisecond

// touchStatsOf reads the reports rs.
// TRLC-LINKS: REQ-HD-020
func touchStatsOf(rs []touchReport) touchStats {
	var s touchStats
	var periods []float64
	count := map[int]int{}
	for i, r := range rs {
		s.Reports++
		s.Protocol = r.Protocol
		count[len(r.Contacts)]++
		s.Most = max(s.Most, len(r.Contacts))
		if r.Dropped {
			s.Dropped++
		}
		if i == 0 {
			continue
		}
		p := rs[i-1]
		if d := r.T.Sub(p.T); d > 0 && d < gap && len(p.Contacts) > 0 && len(r.Contacts) > 0 && !r.Dropped {
			periods = append(periods, d.Seconds()*1000)
			s.Swaps += swaps(p.Contacts, r.Contacts)
		}
	}
	if len(rs) > 0 {
		s.Left = len(rs[len(rs)-1].Contacts)
	}
	s.MostIn = count[s.Most]
	s.PeriodMs, s.WorstMs = median(periods), quantile(periods, 0.99)
	return s
}

// swaps is how many pairs of contacts took each other's place from one
// report to the next: both jumped at least contactPx and landed closer to
// where the other was.
// TRLC-LINKS: REQ-HD-020
func swaps(before, after []contact) int {
	at := map[int]contact{}
	for _, c := range before {
		at[c.ID] = c
	}
	n := 0
	for i, a := range after {
		for _, b := range after[i+1:] {
			pa, okA := at[a.ID]
			pb, okB := at[b.ID]
			if okA && okB && apart(a, pa) >= contactPx && apart(b, pb) >= contactPx &&
				apart(a, pb) < contactPx/2 && apart(b, pa) < contactPx/2 {
				n++
			}
		}
	}
	return n
}

// apart is the distance of two contacts in pixels.
// TRLC-LINKS: REQ-HD-020
func apart(a, b contact) float64 { return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)) }

// touchTrack is one finger from its landing to its end.
type touchTrack struct {
	Start  time.Time
	Dur    time.Duration
	From   contact
	Travel float64 // the farthest it got from its landing
	at     []contact
	slot   int
	ended  bool
}

// tracksOf follows every finger through the reports.
// TRLC-LINKS: REQ-HD-020
func tracksOf(rs []touchReport) []*touchTrack {
	var all []*touchTrack
	live := map[int]*touchTrack{}
	for _, r := range rs {
		now := map[int]bool{}
		for _, c := range r.Contacts {
			now[c.ID] = true
			t := live[c.ID]
			if t == nil {
				t = &touchTrack{Start: r.T, From: c, slot: c.Slot}
				live[c.ID], all = t, append(all, t)
			}
			t.Dur = r.T.Sub(t.Start)
			t.Travel = max(t.Travel, apart(c, t.From))
			t.at = append(t.at, c)
		}
		for id, t := range live {
			if !now[id] {
				t.Dur, t.ended = r.T.Sub(t.Start), true
				delete(live, id)
			}
		}
	}
	return all
}

// jitter is how far a resting finger's reports lie from their middle: the
// farthest, and the root mean square, in pixels.
// TRLC-LINKS: REQ-HD-020
func (t *touchTrack) jitter() (worst, rms float64) {
	if len(t.at) == 0 {
		return 0, 0
	}
	var xs, ys []float64
	for _, c := range t.at {
		xs, ys = append(xs, float64(c.X)), append(ys, float64(c.Y))
	}
	mx, my := median(xs), median(ys)
	for _, c := range t.at {
		d := math.Hypot(float64(c.X)-mx, float64(c.Y)-my)
		worst = max(worst, d)
		rms += d * d
	}
	return worst, math.Sqrt(rms / float64(len(t.at)))
}
