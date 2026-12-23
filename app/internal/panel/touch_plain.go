// ENGMODEL-OWNER-UNIT: FU-HD-PANEL

package panel

import (
	"encoding/binary"
	"errors"
	"image"
	"syscall"
	"time"

	"github.com/labeth/open-dso-core/hal"
)

// newReader puts the touch layout's reader (touch.go) in place of the plain one
// below for the interface that ships, too. The plain one has four faults
// (touch_faults_test.go), read in the code; it stays until check U4 has seen the
// other follow ten fingers on a unit. Whoever sets this to true names that
// result.
const newReader = false

// plainTouch follows the Goodix driver's multi-touch reports (spec 08 §7)
// and turns each contact's start, moves and end into events, one contact
// per slot: protocol B (ABS_MT_SLOT, ABS_MT_TRACKING_ID per slot), protocol
// A (each contact's positions closed by SYN_MT_REPORT) and the single-touch
// BTN_TOUCH with ABS_X/ABS_Y.
type plainTouch struct {
	slotted bool // the driver reports slots (protocol B)
	slot    int
	b       [maxContacts]struct {
		x, y int
		id   int // tracking id, -1 lifted
	}
	// protocol A and single touch, within one report
	ax, ay   int
	axy      bool // a contact's position since the last SYN_MT_REPORT
	a        []image.Point
	mtReport bool // SYN_MT_REPORT seen in this report
	btn      bool // BTN_TOUCH
	x, y     int  // the single-touch position
	// the contacts as last reported
	prev [maxContacts]struct {
		on   bool
		x, y int
	}
}

// newPlainTouch is a reader with no contact down.
// TRLC-LINKS: REQ-HD-008
func newPlainTouch() *plainTouch {
	s := &plainTouch{}
	for i := range s.b {
		s.b[i].id = -1
	}
	return s
}

// feed takes one struct input_event (type, code, value); at a report's end
// it returns the events of the contacts that started, moved or ended.
// TRLC-LINKS: REQ-HD-008
func (s *plainTouch) feed(typ, code uint16, val int32) []hal.InputEvent {
	v := int(val)
	switch {
	case typ == evAbs && code == absMTSlot:
		s.slotted, s.slot = true, min(max(v, 0), maxContacts-1)
	case typ == evAbs && code == absMTTrackID && s.slotted:
		s.b[s.slot].id = v
	case typ == evAbs && code == absMTX:
		s.b[s.slot].x, s.ax, s.axy = v, v, true
	case typ == evAbs && code == absMTY:
		s.b[s.slot].y, s.ay, s.axy = v, v, true
	case typ == evAbs && code == absX:
		s.x = v
	case typ == evAbs && code == absY:
		s.y = v
	case typ == evKey && code == btnTouch:
		s.btn = val != 0
	case typ == evSyn && code == synMT: // protocol A from here
		s.slotted = false
		if s.axy {
			s.a = append(s.a, image.Pt(s.ax, s.ay))
		}
		s.axy, s.mtReport = false, true
	case typ == evSyn && code == synReport:
		return s.report()
	}
	return nil
}

// report ends a report: the contacts now against the last report's.
// TRLC-LINKS: REQ-HD-008
func (s *plainTouch) report() []hal.InputEvent {
	var cur [maxContacts]struct {
		on   bool
		x, y int
	}
	switch {
	case s.slotted:
		for i, c := range s.b {
			cur[i].on, cur[i].x, cur[i].y = c.id >= 0, c.x, c.y
		}
	case s.mtReport:
		if s.axy {
			s.a = append(s.a, image.Pt(s.ax, s.ay))
		}
		for i, p := range s.a {
			if i < maxContacts {
				cur[i].on, cur[i].x, cur[i].y = s.btn || len(s.a) > 0, p.X, p.Y
			}
		}
	default: // single touch: BTN_TOUCH and the last position
		if s.axy {
			s.x, s.y = s.ax, s.ay
		}
		cur[0].on, cur[0].x, cur[0].y = s.btn, s.x, s.y
	}
	s.a, s.axy, s.mtReport = s.a[:0], false, false
	var out []hal.InputEvent
	for i := range cur {
		c, p := cur[i], s.prev[i]
		ev := hal.InputEvent{Source: hal.FromTouch, Kind: hal.TouchEvent, Contact: i, TouchX: c.x, TouchY: c.y, Down: true}
		switch {
		case c.on && !p.on:
		case !c.on && p.on:
			ev.TouchX, ev.TouchY, ev.Down = p.x, p.y, false
		case c.on && max(abs(c.x-p.x), abs(c.y-p.y)) >= moveMinPx:
			ev.Gesture = hal.TouchMove
		default:
			if c.on { // a jitter: the last reported place stays
				cur[i].x, cur[i].y = p.x, p.y
			}
			continue
		}
		out = append(out, ev)
	}
	s.prev = cur
	return out
}

// abs is |v|.
// TRLC-LINKS: REQ-HD-008
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// readTouch reads the touch screen for the F-key layout.
// TRLC-LINKS: REQ-HD-008
func (p *Panel) readTouch(fd int, log func(string, ...any)) {
	s := newPlainTouch()
	var buf [24]byte // struct input_event on arm64: timeval, type, code, value
	for {
		n, err := syscall.Read(fd, buf[:])
		if errors.Is(err, syscall.EINTR) || errors.Is(err, syscall.EAGAIN) {
			continue
		}
		if err != nil || n != len(buf) {
			log("touch screen: read %d bytes: %v", n, err)
			return
		}
		le := binary.LittleEndian
		for _, ev := range s.feed(le.Uint16(buf[16:]), le.Uint16(buf[18:]), int32(le.Uint32(buf[20:]))) { //nolint:gosec // G115: an evdev value is a signed 32-bit field
			if ev.Gesture == hal.TouchMove {
				p.send(ev) // a move may be dropped: the next one carries the place
				continue
			}
			p.touches.Add(1)
			if ev.Down {
				p.click()
			}
			p.sendWait(ev)
		}
	}
}

// sendWait queues an event that must not be lost (a finger's start or
// end), waiting a moment for room.
// TRLC-LINKS: REQ-HD-008
func (p *Panel) sendWait(ev hal.InputEvent) {
	select {
	case p.events <- ev:
	case <-time.After(100 * time.Millisecond):
		p.dropped.Add(1)
	}
}
