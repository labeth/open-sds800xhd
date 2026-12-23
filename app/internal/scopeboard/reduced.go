package scopeboard

import (
	"maps"
	"math"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/sample"
	"github.com/labeth/open-sds800xhd/app/internal/acq"
	"github.com/labeth/open-sds800xhd/app/internal/openpl"
)

// reducedReadout is a fact about the board: a unit has shown that the
// reduced readout gives the record's own extremes. False is "not checked" or
// "failed", and the board then reads records as it did before there was a
// reduced readout, register write for register write
// (TestDefaultReadoutIsUnchanged). Whoever sets it to true names in the
// commit the owner's result file in which hdcheck's U10 says
// "reduced_readout": "yes" (docs/touch-gui/DESIGN.md, section 18 D1). There
// is no user setting and no build tag.
const reducedReadout = false

// The reduced readout: how much of a record a picture is given. They are
// starting values: hdcheck's U10 measures what a read costs on the unit.
const (
	// screenRaw is the samples a channel up to which the live picture is read
	// as samples.
	screenRaw = 100_000
	// screenBuckets is the buckets a longer one is reduced to: four a column
	// of the plot.
	screenBuckets = 4000
	// wholeMost is the samples a channel of the longest record a stopped
	// scope holds as samples (hal.RawAccess.WholeMost); of a longer one it
	// holds the extremes, and reads samples where they are looked at.
	wholeMost = 1_000_000
)

// UseReducedReadout turns the reduced readout on or off whatever the board's
// fact says. It is for the program that checks the fact on a unit (hdcheck)
// and for tests; the app never calls it.
// TRLC-LINKS: REQ-HD-005
func (b *Board) UseReducedReadout(on bool) { b.reduced = on }

// reducedProfile is p with what the reduced readout adds.
// TRLC-LINKS: REQ-HD-005
func reducedProfile(p hal.Profile) hal.Profile {
	p.RawAccess.WholeMost = wholeMost
	p.Absent = maps.Clone(p.Absent)
	delete(p.Absent, hal.PartScreenWindow)
	return p
}

// reducedFacet is the readout of a unit that was checked: it places the
// screen's window too.
type reducedFacet struct{ *readoutFacet }

var _ hal.ScreenReader = reducedFacet{}

// ScreenWindow implements hal.ScreenReader. The board plans every record as
// the screen (timebase S samples, on the open image the record's words) with
// the trigger placed by the committed delay, so the screen's window is the
// whole record, whatever PosFrac says, and there is no room before it for
// PreRoom. It comes as samples up to screenRaw of them, as extremes in
// screenBuckets buckets above with an envelope asked for; a Record window as
// samples up to wholeMost.
// TRLC-LINKS: REQ-HD-005
func (r reducedFacet) ScreenWindow(q hal.ScreenRequest) (hal.Window, error) {
	b := (*Board)(r.readoutFacet)
	if b.eng == nil || !b.stored || (b.state != hal.Ready && b.state != hal.Idle) {
		return hal.Window{}, hal.Refuse("readout", "no stored record: arm and wait for one first")
	}
	w := hal.Window{Role: hal.Main, StartSample: int64(math.Ceil(-b.triggerSample())), Span: int64(b.eng.Timebase().S)}
	if b.open != nil {
		w.StartSample, w.Span = int64(-b.open.rec.Pre), int64(b.open.rec.Words())
	}
	if b.open != nil && !b.open.pl.Has(openpl.CapReducer) {
		return w, nil // an image without the readout's reductions delivers words alone
	}
	if q.Record && w.Span > wholeMost || !q.Record && q.Envelope && w.Span > screenRaw {
		w.Points, w.Want = screenBuckets, sample.PeakPairs
	}
	return w, nil
}

// planStore is the storage of n window plans: the board's own on a checked
// unit, whose pictures allocate nothing.
// TRLC-LINKS: REQ-HD-005
func (b *Board) planStore(n int) []windowPlan {
	if !b.reduced {
		return make([]windowPlan, n)
	}
	if cap(b.plans) < n {
		b.plans = make([]windowPlan, n)
	}
	return b.plans[:n]
}

// readReduced reads window p as the extremes of p.reduce buckets, taken
// while the samples are moved. Those of plain samples are in the order in
// which the samples first reached them; a peak-detect record's pairs do not
// say which came first (peakFrame), and they are held apart too, as the
// frame's display envelope.
// TRLC-LINKS: REQ-HD-005
func (b *Board) readReduced(sel acq.Selection, p windowPlan, f *sample.Frame, yield func()) error {
	h := b.eng.Timebase()
	peak := peakActive(h)
	var t sample.Trace
	if s := f.Traces[:0]; cap(s) > 0 {
		t = s[:1][0]
	}
	win, bucket, err := b.eng.ReadExtremes(sel, p.ch, p.k, p.n, acq.Reduction{Points: p.reduce, Pairs: peak}, t.Codes16, yield)
	if err != nil {
		return err
	}
	// SampleS, TriggerAt and WinPoints count codes, half a pair each
	// (sample.PeakPairs).
	code := float64(bucket) / 2
	*f = sample.Frame{
		Traces:    append(f.Traces[:0], sample.Trace{}),
		Content:   sample.PeakPairs,
		Flags:     sample.Ordered,
		CaptureS:  1 / (h.R * 1e6),
		AcqDecim:  1,
		Depth:     h.D * h.Delta,
		WinPoints: int(math.Round(float64(h.S) / code)),
		TriggerAt: win.TriggerAt / code,
		TrigKind:  b.trigKind(),
		Seq:       b.seq,
		ContentID: uint64(b.epoch)<<32 | b.seq,
		Status:    b.status,
		Snapshot:  sample.Settings{TdivS: h.TimeDiv, DisplayedS: h.TimeDiv, Norm: true},
	}
	f.SampleS = f.CaptureS * code
	sc := b.eng.Scale(p.ch)
	out := sample.Trace{
		Ch: p.ch, Format: format12, Codes16: win.Words, Valid: len(win.Words),
		Scale:       sample.Scale{PerCode: sc.PerCode, Zero: sc.Zero, OffsetV: sc.OffsetV},
		CodesPerDiv: codesPerDiv,
	}
	if peak {
		n := len(win.Words) / 2
		out.Max16, out.Min16 = grow(t.Max16, n), grow(t.Min16, n)
		for i := range n {
			out.Min16[i], out.Max16[i] = win.Words[2*i], win.Words[2*i+1]
		}
		f.Flags = 0
		f.Flags.Set(sample.Envelope, true)
	}
	f.Traces[0] = out
	return nil
}

// placePairs orders the pairs w of frame f; with
// follow each in the order it likely had (orderPairs), else unflagged: the
// record's pairs do not say which came first.
// TRLC-LINKS: REQ-HD-005
func placePairs(f *sample.Frame, w []uint16, follow bool) {
	orderPairs(w, follow)
	f.Flags.Set(sample.Ordered, follow)
}

// orderPairs puts the (maximum, minimum) pairs the open image delivers, of a
// peak-detect record's words (spec 20 §5.3) and of the readout engine's
// buckets (§6.4), as (minimum, maximum); with follow, each in the order that
// goes on from the value before it. The engine does not say which came
// first: a pair so placed reads as one edge, not as a spike on each, as the
// small scopes place the pairs of their readout.
// TRLC-LINKS: REQ-HD-005
func orderPairs(w []uint16, follow bool) {
	for i := 0; i+1 < len(w); i += 2 {
		w[i], w[i+1] = min(w[i], w[i+1]), max(w[i], w[i+1])
	}
	if !follow || len(w) < 4 {
		return
	}
	far := func(a, b int) int { return max(a-b, b-a) }
	next := (int(w[2]) + int(w[3])) / 2
	if far(int(w[0]), next) < far(int(w[1]), next) {
		w[0], w[1] = w[1], w[0] // the first pair leads into the second
	}
	for i := 2; i+1 < len(w); i += 2 {
		if prev := int(w[i-1]); far(int(w[i+1]), prev) < far(int(w[i]), prev) {
			w[i], w[i+1] = w[i+1], w[i]
		}
	}
}
