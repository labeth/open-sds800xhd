// ENGMODEL-OWNER-UNIT: FU-HD-PANEL
package panel

import (
	"time"

	"github.com/labeth/open-dso-core/hal"
)

// testStream is a touchState that gives today's input events.
type testStream struct{ s *touchState }

// TRLC-LINKS: REQ-HD-019
func (t testStream) feed(typ, code uint16, val int32) []hal.InputEvent {
	var out []hal.InputEvent
	for _, c := range t.s.feed(typ, code, val, time.Time{}) {
		if !c.extra {
			out = append(out, touchEvent(c.Contact, c.Down))
		}
	}
	return out
}

// TRLC-LINKS: REQ-HD-019
func newTestStream() testStream { return testStream{newTouchState()} }
