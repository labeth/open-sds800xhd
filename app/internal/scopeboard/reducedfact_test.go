package scopeboard

import (
	"testing"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/sample"
)

// The board's fact decides: a board as the app builds it places no screen
// window, says why, and claims no length of record a stopped scope holds
// whole; with the fact it does all three, on both images, and its long
// pictures are reduced.
// TRLC-LINKS: REQ-HD-005
func TestTheFactTurnsTheReducedReadoutOn(t *testing.T) {
	if b := New(nil); b.reduced != reducedReadout {
		t.Errorf("a new board's reduced readout is %v, the fact %v", b.reduced, reducedReadout)
	}
	req := hal.Request{Channels: []int{0}, TimePerDivS: 200e-6, Depth: 10_000_000}
	for _, open := range []bool{false, true} {
		for _, fact := range []bool{false, true} {
			f := newFakePL(open)
			b := fakeBoard(t, f, req)
			b.UseReducedReadout(fact)
			p := b.Profile()
			_, places := b.Readout().(hal.ScreenReader)
			if reason := p.Absent[hal.PartScreenWindow]; places != fact || (reason == "") != fact || (p.RawAccess.WholeMost > 0) != fact {
				t.Errorf("open %v, fact %v: a screen window %v, absent %q, whole most %d", open, fact, places, reason, p.RawAccess.WholeMost)
			}
			if open {
				continue // it reduced plain records before
			}
			w := hal.Window{Channels: []int{0}, Points: screenBuckets, Want: sample.PeakPairs}
			x := &sample.Frame{}
			err := b.Readout().Read(t.Context(), hal.ReadRequest{Windows: []hal.Window{w}}, []*sample.Frame{x}, nil)
			if (err == nil) != fact || fact && x.Len() != 2*screenBuckets {
				t.Errorf("fact %v: a reduced picture of %d values, %v", fact, x.Len(), err)
			}
		}
	}
	if absentParts[hal.PartScreenWindow] == "" {
		t.Error("a checked board took the reason from the others")
	}
}
