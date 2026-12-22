// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"image"
	"math"
	"slices"

	"github.com/labeth/open-dso-core/sample"
)

// How the pictures the scope takes of its own screen (the PL's capture of
// the mixed picture, spec 07 §5) are measured: the waveform plane is what
// differs between a picture with the plane shown and one with it hidden, so
// neither the plane's colours nor our own picture matter.

// The assumed place of the plane (spec 07 §3.1, UNVERIFIED there), which U1
// checks.
const (
	planeX, planeY = 19, 50
	planeW, planeH = 1000, 480
	narrowW        = 804
)

// diffMin is the least change of a colour channel (of 255) that counts: a
// capture has 5 bits of red and blue, so 8 is one step.
const diffMin = 40

// column is what one screen column of the plane holds: the first and last
// changed row, top > bot when none.
type column struct{ top, bot int }

// trace is the measured picture of the plane.
type trace struct {
	cols   []column
	x0, x1 int // first and last column of the trace, x1 < x0: none
}

// planeTrace is what shown has and hidden has not, in rows y0 … y1-1.
// TRLC-LINKS: REQ-HD-020
func planeTrace(shown, hidden *image.RGBA, y0, y1 int) trace {
	b := shown.Rect
	t := trace{cols: make([]column, b.Dx()), x0: 0, x1: -1}
	for x := range t.cols {
		t.cols[x] = column{y1, y0 - 1}
	}
	for y := y0; y < y1; y++ {
		p, q := shown.Pix[shown.PixOffset(b.Min.X, y):], hidden.Pix[hidden.PixOffset(b.Min.X, y):]
		for x := range t.cols {
			if differs(p[4*x:4*x+3], q[4*x:4*x+3]) {
				t.cols[x].top = min(t.cols[x].top, y)
				t.cols[x].bot = y
			}
		}
	}
	// The ends: the outermost columns with neighbours inwards, so a single
	// stray pixel is no trace.
	solid := func(x, dir int) bool {
		n := 0
		for i := range 8 {
			if j := x + dir*i; j >= 0 && j < len(t.cols) && t.has(j) {
				n++
			}
		}
		return t.has(x) && n >= 6
	}
	for x := range t.cols {
		if solid(x, 1) {
			t.x0 = x
			break
		}
	}
	for x := len(t.cols) - 1; x >= t.x0; x-- {
		if solid(x, -1) {
			t.x1 = x
			break
		}
	}
	return t
}

// differs reports a visible difference of two pixels.
// TRLC-LINKS: REQ-HD-020
func differs(p, q []uint8) bool {
	for i := range p {
		if d := int(p[i]) - int(q[i]); d >= diffMin || d <= -diffMin {
			return true
		}
	}
	return false
}

// has reports a trace in column x.
// TRLC-LINKS: REQ-HD-020
func (t *trace) has(x int) bool { return t.cols[x].bot >= t.cols[x].top }

// width is the trace's width in columns, 0 without one.
// TRLC-LINKS: REQ-HD-020
func (t *trace) width() int { return max(0, t.x1-t.x0+1) }

// levels are the rows of a square wave's high and low level (means over the
// columns that are no edge) and the columns of its edges.
// TRLC-LINKS: REQ-HD-020
func (t *trace) levels() (high, low float64, edges []float64, ok bool) {
	top, bot := math.MaxInt, -1
	for x := t.x0; x <= t.x1; x++ {
		if t.has(x) {
			top, bot = min(top, t.cols[x].top), max(bot, t.cols[x].bot)
		}
	}
	span := bot - top
	if span < 20 {
		return 0, 0, nil, false
	}
	var hs, ls []float64
	start := -1
	for x := t.x0; x <= t.x1+1; x++ {
		edge := x <= t.x1 && t.has(x) && t.cols[x].bot-t.cols[x].top > span/2
		switch {
		case edge && start < 0:
			start = x
		case !edge && start >= 0:
			edges = append(edges, float64(start+x-1)/2)
			start = -1
		}
		if edge || x > t.x1 || !t.has(x) {
			continue
		}
		mid := float64(t.cols[x].top+t.cols[x].bot) / 2
		if mid < float64(top+bot)/2 {
			hs = append(hs, mid)
		} else {
			ls = append(ls, mid)
		}
	}
	if len(hs) == 0 || len(ls) == 0 {
		return 0, 0, edges, false
	}
	return median(hs), median(ls), edges, true
}

// extent is the first and last row in y0 … y1-1 that holds any of the
// trace (4 columns at least, so stray pixels do not count).
// TRLC-LINKS: REQ-HD-020
func extent(shown, hidden *image.RGBA, y0, y1 int) (first, last int, ok bool) {
	b := shown.Rect
	for y := y0; y < y1; y++ {
		p, q := shown.Pix[shown.PixOffset(b.Min.X, y):], hidden.Pix[hidden.PixOffset(b.Min.X, y):]
		n := 0
		for x := range b.Dx() {
			if differs(p[4*x:4*x+3], q[4*x:4*x+3]) {
				n++
			}
		}
		if n < 4 {
			continue
		}
		if !ok {
			first, ok = y, true
		}
		last = y
	}
	return first, last, ok
}

// square is the record of a square wave as the plane should draw it: the
// rows of its levels inside the plane, 0 at the top, and the places of its
// edges as fractions of the ten divisions.
type square struct {
	high, low float64   // rows in the plane
	edges     []float64 // 0 … 1
	hiV, loV  float64
	freqHz    float64
}

// rowOf is the plane's row of a 12-bit display code: 8 codes a row from
// 0xF7F at the top (spec 07 §3.1).
// TRLC-LINKS: REQ-HD-020
func rowOf(code float64) float64 { return (0xF7F - code) / 8 }

// signalOf reads the levels and the edges out of a record. ok is false
// when it holds no square wave of at least 100 codes with 2 edges.
// TRLC-LINKS: REQ-HD-020
func signalOf(f *sample.Frame) (square, bool) {
	if f == nil || len(f.Traces) == 0 || f.Traces[0].Valid < 100 || f.WinPoints < 100 {
		return square{}, false
	}
	t := &f.Traces[0]
	v := make([]float64, t.Valid)
	for i := range v {
		v[i] = float64(t.Word(i) >> t.Format.Shift)
	}
	s := slices.Clone(v)
	slices.Sort(s)
	q := max(1, len(s)/10)
	lo, hi := median(s[:2*q]), median(s[len(s)-2*q:])
	if hi-lo < 100 {
		return square{}, false
	}
	out := square{high: rowOf(hi), low: rowOf(lo)}
	volts := func(code float64) float64 { return t.Scale.Volts(code * float64(int(1)<<t.Format.Shift)) }
	out.hiV, out.loV = volts(hi), volts(lo)
	// Edges: from beyond a quarter to beyond three quarters, at the middle.
	up := v[0] > (hi+lo)/2
	mid, last := (hi+lo)/2, 0
	for i, x := range v {
		if up && x < lo+(hi-lo)/4 || !up && x > lo+3*(hi-lo)/4 {
			for j := i; j > last; j-- { // back to the middle's crossing
				if (v[j-1] > mid) != (x > mid) {
					at := (float64(j)-0.5-f.TriggerAt)/float64(f.WinPoints) + 0.5
					if at >= 0 && at <= 1 {
						out.edges = append(out.edges, at)
					}
					break
				}
			}
			up, last = !up, i
		}
	}
	if n := len(out.edges); n >= 3 && f.SampleS > 0 {
		k := (n - 1) / 2 * 2 // whole periods
		out.freqHz = float64(k/2) / ((out.edges[k] - out.edges[0]) * float64(f.WinPoints) * f.SampleS)
	}
	return out, len(out.edges) >= 2
}

// fit is how well measured edges sit where a drawing of width columns from
// x0 would put them: the largest miss in pixels over the edges that should
// be there, and how many are missing or too many.
// TRLC-LINKS: REQ-HD-020
func fit(measuredCols, edges []float64, x0, columns, x1 float64) (miss float64, wrong int) {
	const margin = 6 // edges at the very ends may be cut
	near := func(list []float64, x float64) float64 {
		d := math.Inf(1)
		for _, m := range list {
			d = min(d, math.Abs(m-x))
		}
		return d
	}
	var want []float64
	for _, e := range edges {
		if x := x0 + e*columns; x < x1+margin {
			want = append(want, x)
		}
	}
	for _, x := range want {
		if x < x0+margin || x > x1-margin {
			continue
		}
		if d := near(measuredCols, x); d > matchPx {
			wrong++
		} else {
			miss = max(miss, d)
		}
	}
	for _, m := range measuredCols {
		if m > x0+margin && m < x1-margin && near(want, m) > matchPx {
			wrong++
		}
	}
	return miss, wrong
}

// matchPx is how far an edge may be from where it belongs to count as it.
const matchPx = 4

// median of v, which it sorts; 0 for none.
// TRLC-LINKS: REQ-HD-020
func median(v []float64) float64 { return quantile(v, 0.5) }

// quantile is the q quantile of v, which it sorts; 0 for none.
// TRLC-LINKS: REQ-HD-020
func quantile(v []float64, q float64) float64 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	return v[min(len(v)-1, int(q*float64(len(v))))]
}
