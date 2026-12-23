// ENGMODEL-OWNER-UNIT: FU-HD-PANEL
package panel

import (
	"fmt"
	"strings"
	"testing"

	"github.com/labeth/open-dso-core/hal"
)

// raw is one struct input_event without its time.
type raw struct {
	typ, code uint16
	val       int32
}

// The events the streams below are written in, named as the kernel's.
// TRLC-LINKS: REQ-HD-019
func slot(n int32) raw { return raw{evAbs, absMTSlot, n} }

// TRLC-LINKS: REQ-HD-019
func track(n int32) raw { return raw{evAbs, absMTTrackID, n} }

// TRLC-LINKS: REQ-HD-019
func mtx(n int32) raw { return raw{evAbs, absMTX, n} }

// TRLC-LINKS: REQ-HD-019
func mty(n int32) raw { return raw{evAbs, absMTY, n} }

// TRLC-LINKS: REQ-HD-019
func btn(n int32) raw { return raw{evKey, btnTouch, n} }

var (
	syn     = raw{evSyn, synReport, 0}
	mt      = raw{evSyn, synMT, 0}
	dropped = raw{evSyn, 3, 0} // SYN_DROPPED
)

// say writes an event in a word: "+0@100,200" a landing, "~0@..." a move,
// "-0@..." an end.
// TRLC-LINKS: REQ-HD-019
func say(ev hal.InputEvent) string {
	sign := "-"
	if ev.Down {
		sign = "+"
		if ev.Gesture == hal.TouchMove {
			sign = "~"
		}
	}
	return fmt.Sprintf("%s%d@%d,%d", sign, ev.Contact, ev.TouchX, ev.TouchY)
}

// replay feeds a stream and returns what each report said.
// TRLC-LINKS: REQ-HD-019
func replay(s testStream, evs ...raw) string {
	var out []string
	for _, e := range evs {
		for _, ev := range s.feed(e.typ, e.code, e.val) {
			out = append(out, say(ev))
		}
	}
	return strings.Join(out, " ")
}

// step is a stretch of a stream and what it must say.
type step struct {
	name string
	evs  []raw
	want string
}

// TRLC-LINKS: REQ-HD-019
func runSteps(t *testing.T, steps []step) {
	t.Helper()
	s := newTestStream()
	for _, st := range steps {
		if got := replay(s, st.evs...); got != st.want {
			t.Errorf("%s: %q, want %q", st.name, got, st.want)
		}
	}
}

// Fault 1: the finger in a slot lifts and another lands between two reports.
// The kernel sends only the new tracking id: it is an end and a landing, not
// a move across the screen.
// TRLC-LINKS: REQ-HD-019
func TestFaultChangedTrackingID(t *testing.T) {
	runSteps(t, []step{
		{"lands", []raw{slot(0), track(7), mtx(100), mty(100), btn(1), syn}, "+0@100,100"},
		{"another finger", []raw{track(8), mtx(700), mty(400), syn}, "-0@100,100 +0@700,400"},
		{"lift and landing in one report", []raw{track(-1), track(9), mtx(300), syn}, "-0@700,400 +0@300,400"},
		{"the same place", []raw{track(10), syn}, "-0@300,400 +0@300,400"},
		{"lifts", []raw{track(-1), btn(0), syn}, "-0@300,400"},
	})
}

// Fault 2: a protocol A report lists the fingers that are down, so the
// second moves up in the list when the first lifts: it is still contact 1.
// TRLC-LINKS: REQ-HD-019
func TestFaultRenumberedContacts(t *testing.T) {
	runSteps(t, []step{
		{"two land", []raw{mtx(100), mty(100), mt, mtx(600), mty(300), mt, btn(1), syn}, "+0@100,100 +1@600,300"},
		{"the first lifts", []raw{mtx(604), mty(300), mt, syn}, "-0@100,100 ~1@604,300"},
		{"a third takes the free number", []raw{mtx(610), mty(300), mt, mtx(200), mty(200), mt, syn}, "~1@610,300 +0@200,200"},
		{"all lift", []raw{btn(0), mt, syn}, "-0@200,200 -1@610,300"},
	})
	runSteps(t, []step{
		{"two land, with ids", []raw{track(4), mtx(100), mty(100), mt, track(5), mtx(110), mty(100), mt, btn(1), syn}, "+0@100,100 +1@110,100"},
		{"the first lifts, the second jumps to its place", []raw{track(5), mtx(100), mty(100), mt, syn}, "-0@100,100 ~1@100,100"},
		{"lifts", []raw{btn(0), mt, syn}, "-1@100,100"},
	})
}

// Fault 3: after SYN_DROPPED events are missing: what is left up to the next
// report is not a report, and a finger that lifted meanwhile must end. This
// reader has no device to ask, so every contact ends.
// TRLC-LINKS: REQ-HD-019
func TestFaultSynDropped(t *testing.T) {
	runSteps(t, []step{
		{"lands", []raw{slot(0), track(7), mtx(100), mty(100), btn(1), syn}, "+0@100,100"},
		{"the rest of a lost report", []raw{dropped, mtx(900), syn}, "-0@100,100"},
		{"a move of a finger not known", []raw{mtx(400), syn}, ""},
		{"a new finger", []raw{track(8), mtx(500), mty(200), syn}, "+0@500,200"},
	})
}

// Fault 4: slots past the tenth are not the tenth finger.
// TRLC-LINKS: REQ-HD-019
func TestFaultExtraSlots(t *testing.T) {
	runSteps(t, []step{
		{"the tenth", []raw{slot(9), track(7), mtx(100), mty(100), btn(1), syn}, "+9@100,100"},
		{"the eleventh lands", []raw{slot(10), track(8), mtx(900), mty(500), syn}, ""},
		{"and lifts", []raw{track(-1), syn}, ""},
		{"slots that cannot be", []raw{slot(-1), track(30), mtx(5), slot(1 << 30), track(31), mtx(6), syn}, ""},
		{"the tenth moves", []raw{slot(9), mtx(120), syn}, "~9@120,100"},
		{"and lifts", []raw{track(-1), btn(0), syn}, "-9@120,100"},
	})
}

// A fifth, found while reading: the kernel names a slot only when it
// changes, so the first finger's events come without one, in slot 0. The
// second finger's landing must not end it.
// TRLC-LINKS: REQ-HD-019
func TestFaultUnnamedSlot(t *testing.T) {
	runSteps(t, []step{
		{"lands, no slot named", []raw{track(7), mtx(100), mty(100), btn(1), syn}, "+0@100,100"},
		{"a second", []raw{slot(1), track(8), mtx(600), mty(300), syn}, "+1@600,300"},
		{"the first lifts", []raw{slot(0), track(-1), syn}, "-0@100,100"},
		{"the second lifts", []raw{slot(1), track(-1), btn(0), syn}, "-1@600,300"},
	})
}
