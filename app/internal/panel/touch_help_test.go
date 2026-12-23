// ENGMODEL-OWNER-UNIT: FU-HD-PANEL
package panel

import (
	"testing"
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

// stream is a reader as the tests feed it.
type stream interface {
	feed(typ, code uint16, val int32) []hal.InputEvent
}

// bothReaders runs a test on the plain reader, which ships, and on the touch
// layout's.
// TRLC-LINKS: REQ-HD-008, REQ-HD-019
func bothReaders(t *testing.T, test func(*testing.T, stream)) {
	t.Helper()
	t.Run("plain", func(t *testing.T) { test(t, newPlainTouch()) })
	t.Run("layout", func(t *testing.T) { test(t, newTestStream()) })
}
