package scopeboard

import (
	"errors"
	"testing"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/sample"
)

// An acquisition mode the board takes changes the record at every timebase and
// depth, or the plan says why it does not: peak detect stores extremes, or notes
// that it has no effect; it never plans them for a record that holds none. The
// average and the enhanced resolution are refused as modes, which has the engine
// work them out.
func TestAnAcceptedModeChangesTheRecord(t *testing.T) {
	r := hal.Request{Channels: on(0b11), TimePerDivS: 2e-6, Depth: 10_000}
	b := fakeBoard(t, newFakePL(false), r)
	peaks, plain := 0, 0
	for _, mask := range []uint{0b1, 0b11, 0b1111} {
		for _, tdiv := range b.Profile().Timebase.TdivS {
			for _, depth := range []int{0, 10_000, 1_000_000} {
				r.Channels, r.TimePerDivS, r.Depth, r.Mode = on(mask), tdiv, depth, hal.Normal
				normal, err := b.Planner().Plan(r)
				if err != nil {
					continue
				}
				r.Mode = hal.PeakDetect
				peak, err := b.Planner().Plan(r)
				switch {
				case err != nil:
					t.Fatalf("channels %b, %g s/div, %d: %v", mask, tdiv, depth, err)
				case peak.Content == sample.ContentSetOf(sample.PeakPairs):
					peaks++
				case peak.Content != normal.Content || peak.Note == "":
					t.Errorf("channels %b, %g s/div, %d: peak detect plans %v, noted %q", mask, tdiv, depth, peak.Content, peak.Note)
				default:
					plain++
				}
				for _, m := range []hal.AcqMode{hal.Average, hal.HighRes} {
					r.Mode = m
					var no *hal.Refusal
					if _, err := b.Planner().Plan(r); !errors.As(err, &no) || no.Feature != hal.ModeRefusal {
						t.Errorf("mode %d at %g s/div: %v", m, tdiv, err)
					}
				}
			}
		}
	}
	if peaks == 0 || plain == 0 {
		t.Errorf("%d peak records, %d without effect: the test sees only one kind", peaks, plain)
	}
}
