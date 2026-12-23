// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"math"
	"slices"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/sample"
)

// readoutID is the check of the record readout.
const readoutID = "U10"

// The record U10 reads: one channel, as many samples as start the PL's
// compressor, which spec 03 §4.3 documents from 10 M samples on.
const (
	deepDepth = 10_000_000
	deepTdiv  = 1e-3
	// timedSamples is the stretch read both ways against the clock.
	timedSamples = 4_000_000
	// timedReads is how often.
	timedReads = 3
	// detailSamples is a short stretch from inside the record, as a zoom
	// window reads it.
	detailSamples = 4096
)

// checkReadout is U10: what does a MB of a record cost to read, as it is
// and reduced while it is moved, and what does the PL's compressor do to a
// pulse one sample wide? It also settles the fact ReducedReadout: whether the
// reduced picture is the record's own (judgeReduced). Every register write is the app's own readout
// (spec 03 §4.3); a read without the compressor comes last, which leaves
// the compressor off.
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkReadout(res *result) {
	q := r.set
	q.Channels, q.TdivS, q.Depth = []int{0}, deepTdiv, deepDepth
	if !r.begin(res, q) {
		return
	}
	r.clearPage("U10: reading a long record")
	if _, err := r.b.Acquire(r.ctx); err != nil {
		res.set(open, "No long record was taken: %v.", err)
		return
	}
	if err := r.b.Stop(); err != nil {
		res.note("stopping the acquisition: %v", err)
	}
	whole, err := r.b.Window(hal.ScreenRequest{Envelope: true})
	if err != nil {
		res.set(open, "The long record cannot be read: %v.", err)
		return
	}
	res.num("samples of the record", float64(whole.Span), "")
	read := func(w hal.Window) (*sample.Frame, time.Duration, bool) {
		r.beat()
		w.Channels = []int{0}
		f := &sample.Frame{}
		begin := time.Now()
		if err := r.b.Read(r.ctx, w, f, r.beat); err != nil {
			res.note("a read of %d samples failed: %v", w.Span, err)
			return nil, 0, false
		}
		return f, time.Since(begin), true
	}

	// the compressor first: the reads after it switch it off
	picked := whole
	picked.Points, picked.Want = 0, 0
	compressed, _, okC := read(picked)

	part := hal.Window{StartSample: whole.StartSample, Span: min(whole.Span, timedSamples)}
	raw, reduced := part, part
	raw.Want = sample.RawFullRate
	reduced.Points, reduced.Want = whole.Points, sample.PeakPairs
	okT := reduced.Points > 0
	if !okT {
		res.note("the record is too short to be reduced")
	}
	for _, x := range []struct {
		name string
		w    hal.Window
	}{{"raw", raw}, {"reduced while moved", reduced}} {
		best := time.Duration(math.MaxInt64)
		for i := 0; i < timedReads && okT; i++ {
			_, d, ok := read(x.w)
			best, okT = min(best, d), ok
		}
		if okT {
			res.num("a MB of the record, "+x.name, ms(best)/(2*float64(x.w.Span)/1e6), "ms")
		}
	}
	var picture *sample.Frame
	if okT {
		if f, d, ok := read(whole); ok {
			picture = f
			res.num("a live picture of one channel of this record", ms(d), "ms")
		}
	}

	detail := hal.Window{StartSample: whole.StartSample + whole.Span/2, Span: min(whole.Span/2, detailSamples), Want: sample.RawFullRate}
	short, _, _ := read(detail)
	whole.Points, whole.Want = 0, sample.RawFullRate
	all, _, okA := read(whole)
	if !okC || !okA {
		res.set(open, "The readout's times are measured or noted; what the compressor does is not known.")
		return
	}
	found := judgeCompressor(res, compressed, all)
	if found != compressorUnknown && picture != nil && short != nil {
		// Only then is all known to hold every sample: a compressor still
		// running would spoil it and the picture alike.
		r.rep.Board.ReducedReadout = judgeReduced(res, picture, short, all, int(detail.StartSample-whole.StartSample))
	}
	r.beat()
	switch {
	case !okT:
		res.set(open, "The readout's times are not measured. The compressor: %s.", found)
	case found == compressorUnknown:
		res.set(open, "The readout's times are measured. The compressor: %s.", found)
	default:
		res.set(measured, "The readout's times are measured. The compressor: %s.", found)
	}
}

// What the compressor was found to do.
const (
	compressorPicks    = "it picks every n-th sample, so a pulse one sample wide can be lost"
	compressorExtremes = "it keeps the least and the greatest sample, so a pulse one sample wide stays"
	compressorUnknown  = "not answered"
)

// judgeCompressor holds compressed, a record as the PL's compressor
// delivered it, against all, every sample of the same stored record, and
// writes how much of it each explanation accounts for.
// TRLC-LINKS: REQ-HD-020
func judgeCompressor(res *result, compressed, all *sample.Frame) string {
	n := int(math.Round(compressed.SampleS / all.SampleS))
	c, x := codesOf(compressed), codesOf(all)
	if n < 2 || len(c) < 2 || len(x) < 2*n {
		res.note("the compressor did not run: %d values for %d samples", len(c), len(x))
		return compressorUnknown
	}
	res.num("samples to one value of the compressor", float64(n), "")
	picks := func(c []uint16, s int) float64 {
		return share(c, 1, func(i int) (bool, bool) { return isPick(c, x, i, n, s) })
	}
	extremes := func(c []uint16, s int) float64 {
		return share(c, 2, func(i int) (bool, bool) { return isPair(c, x, i, n, s) })
	}
	head := c[:min(len(c), 20_000)]
	shift := bestShift(2*n+8, func(s int) float64 { return picks(head, s) })
	pick := picks(c, shift)
	pairShift := bestShift(2*n+8, func(s int) float64 { return extremes(head, s) })
	pairs := extremes(c, pairShift)
	if pairs > pick {
		shift = pairShift
	}
	res.num("values that are every n-th sample", 100*pick, "%")
	res.num("pairs of values that are the extremes of their samples", 100*pairs, "%")
	peaks, kept := lonePeaks(c, x, n, shift)
	res.num("samples that stand out alone", float64(peaks), "")
	if peaks > 0 {
		res.num("of them in the compressed record", 100*float64(kept)/float64(peaks), "%")
	}
	// The right explanation accounts for all but the ends; noise of a few
	// codes keeps the wrong one far from it.
	const all1, wrong = 0.999, 0.98
	switch {
	case pick >= all1 && pairs < wrong:
		return compressorPicks
	case pairs >= all1 && pick < wrong:
		return compressorExtremes
	case pick >= all1:
		res.note("the signal is too quiet: both explanations fit it")
	default:
		res.note("neither explanation fits: the compressor may filter")
	}
	return compressorUnknown
}

// judgeReduced holds the reduced picture and a short stretch, read from
// sample at on, against all, every sample of the same stored record: "yes" if
// each bucket is its samples' extremes in the order they were reached and the
// stretch is the record's.
// TRLC-LINKS: REQ-HD-020
func judgeReduced(res *result, picture, short, all *sample.Frame, at int) string {
	x, p, s := codesOf(all), codesOf(picture), codesOf(short)
	n := int(math.Round(2 * picture.SampleS / all.SampleS))
	if n < 2 || len(p) != 2*((len(x)+n-1)/n) || len(s) == 0 || at+len(s) > len(x) {
		res.note("the reduced picture: %d values in buckets of %d for %d samples, a stretch of %d", len(p), n, len(x), len(s))
		return "no"
	}
	bad := 0
	for b := range len(p) / 2 {
		in := x[b*n : min(len(x), (b+1)*n)]
		lo, hi := slices.Min(in), slices.Max(in)
		if slices.Index(in, hi) < slices.Index(in, lo) {
			lo, hi = hi, lo
		}
		if p[2*b] != lo || p[2*b+1] != hi {
			bad++
		}
	}
	res.num("buckets of the reduced picture that are not their samples' extremes", float64(bad), "")
	same := slices.Equal(s, x[at:at+len(s)])
	if !same {
		res.note("a stretch of %d samples read alone is not the record's", len(s))
	}
	if bad > 0 || !same {
		return "no"
	}
	return "yes"
}

// bestShift tries the offsets 0, ±1 … ±most of the compressed values
// against the samples and returns the one with the best share: where the PL's
// first value stands in the record is not documented to the sample.
// TRLC-LINKS: REQ-HD-020
func bestShift(most int, share func(shift int) float64) (at int) {
	best := -1.0
	for s := range 2*most + 1 {
		shift := (s + 1) / 2
		if s%2 == 0 {
			shift = -shift
		}
		if v := share(shift); v > best {
			best, at = v, shift
		}
	}
	return at
}

// share is the part of the values, step apart, that ok accounts for, of
// those it can judge (in).
// TRLC-LINKS: REQ-HD-020
func share(c []uint16, step int, ok func(i int) (fits, in bool)) float64 {
	fits, total := 0, 0
	for i := 0; i+step <= len(c); i += step {
		if f, in := ok(i); in {
			total++
			if f {
				fits++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(fits) / float64(total)
}

// isPick reports that value i is sample n·i + shift.
// TRLC-LINKS: REQ-HD-020
func isPick(c, x []uint16, i, n, shift int) (fits, in bool) {
	at := n*i + shift
	if at < 0 || at >= len(x) {
		return false, false
	}
	return c[i] == x[at], true
}

// isPair reports that values i and i + 1 are, in either order, the
// extremes of the 2n samples from n·i + shift.
// TRLC-LINKS: REQ-HD-020
func isPair(c, x []uint16, i, n, shift int) (fits, in bool) {
	from := n*i + shift
	if from < 0 || from+2*n > len(x) {
		return false, false
	}
	lo, hi := x[from], x[from]
	for _, v := range x[from+1 : from+2*n] {
		lo, hi = min(lo, v), max(hi, v)
	}
	return min(c[i], c[i+1]) == lo && max(c[i], c[i+1]) == hi, true
}

// lonePeaks counts the samples that stand above the 2n to each side by
// loneCodes or more, pulses one sample wide as noise makes them, and those
// whose value is among the compressed values about their place.
// TRLC-LINKS: REQ-HD-020
func lonePeaks(c, x []uint16, n, shift int) (peaks, kept int) {
	for i := 2 * n; i+2*n < len(x); i++ {
		at := (i - shift) / n
		if at < 2 || at+2 >= len(c) || !standsOut(x[i-2*n:i+2*n+1], 2*n) {
			continue
		}
		peaks++
		if slices.Contains(c[at-1:at+2], x[i]) {
			kept++
		}
	}
	return peaks, kept
}

// standsOut reports sample i of x to be loneCodes above every other.
// TRLC-LINKS: REQ-HD-020
func standsOut(x []uint16, i int) bool {
	const by = loneCodes << 4 // a code is left-aligned in 16 bits (spec 03 §5)
	for k, v := range x {
		if k != i && int(x[i]) < int(v)+by {
			return false
		}
	}
	return true
}

// loneCodes is how many codes a lone sample stands out by.
const loneCodes = 4

// codesOf is the frame's one trace.
// TRLC-LINKS: REQ-HD-020
func codesOf(f *sample.Frame) []uint16 {
	if len(f.Traces) == 0 {
		return nil
	}
	return f.Traces[0].Codes16[:min(f.Traces[0].Valid, len(f.Traces[0].Codes16))]
}
