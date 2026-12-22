// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"image"
	"math"

	"github.com/labeth/open-dso-core/render"
)

// screenRect is the whole panel.
var screenRect = image.Rect(0, 0, 1024, 600)

// clearPage shows the plane through everything but the rows below 545, so
// it is seen wherever it is; the text stands below it.
// TRLC-LINKS: REQ-HD-020
func (r *runner) clearPage(what string) {
	r.c.Fill(render.Transparent)
	fill(r.c, image.Rect(0, 545, 1024, 600), colBack)
	text(r.c, body, 24, 558, what, colText)
	r.present()
}

// look measures the plane: a picture with it shown and one with it hidden.
// fresh takes a new record first.
// TRLC-LINKS: REQ-HD-020
func (r *runner) look(fresh bool) (shown, hidden *image.RGBA, err error) {
	r.regs.do("look: plane shown", writeShow)
	if fresh {
		if _, err := r.b.Acquire(r.ctx); err != nil {
			return nil, nil, err
		}
	}
	shown, hidden = image.NewRGBA(screenRect), image.NewRGBA(screenRect)
	r.beat()
	if err := r.b.Capture(shown); err != nil {
		return nil, nil, err
	}
	r.regs.do("look: plane hidden", writeBlank)
	err = r.b.Capture(hidden)
	r.regs.do("look: plane shown again", writeShow)
	return shown, hidden, err
}

// place is the plane as a picture shows it.
type place struct {
	x0, width float64 // columns
	y0        float64 // the row its top row is on, from both levels
	gain      float64 // height of the signal over what the record says
	edges     []float64
	x1        float64
}

// placeOf compares the picture's trace with the record's signal; ok is
// false when no square wave is in the picture.
// TRLC-LINKS: REQ-HD-020
func placeOf(t *trace, s *square) (place, bool) {
	hi, lo, edges, ok := t.levels()
	if !ok || t.width() < 100 {
		return place{}, false
	}
	return place{
		x0: float64(t.x0), x1: float64(t.x1), width: float64(t.width()),
		y0: ((hi - s.high) + (lo - s.low)) / 2, gain: (lo - hi) / (s.low - s.high), edges: edges,
	}, true
}

// noTrace is the remark when the capture does not show the plane.
const noTrace = "The scope's own capture of the screen does not show the trace, so only the owner's answer counts."

// oddTrace is the remark when it shows something else.
const oddTrace = "The scope's own capture shows a trace, but not the known square wave: look at the picture."

// measurePlace looks at the plane and finds the known signal in it, trying
// twice, for a record that changed between the pictures.
// TRLC-LINKS: REQ-HD-020
func (r *runner) measurePlace(res *result, pic string, fresh bool) (place, bool) {
	if !r.hasSig {
		return place{}, false
	}
	why := noTrace
	for try := range 2 {
		shown, hidden, err := r.look(fresh)
		if err != nil {
			res.note("%s: %v", pic, err)
			return place{}, false
		}
		t := planeTrace(shown, hidden, 0, 545)
		p, ok := placeOf(&t, &r.sig)
		if ok || !fresh || try == 1 {
			r.rep.picture(res, pic, shown)
		}
		if ok || !fresh {
			return p, ok
		}
		if t.width() > 0 {
			why = oddTrace
		}
	}
	res.note("%s", why)
	return place{}, false
}

// grid draws the ten by eight divisions of a plane of w columns at the
// assumed place, and marks beside it at the rows of the signal's levels.
// TRLC-LINKS: REQ-HD-020
func (r *runner) grid(c *render.Image32, w int) {
	for i := range 11 {
		x := planeX + min(w-1, i*w/10)
		for y := planeY; y < planeY+planeH; y += 6 {
			fill(c, image.Rect(x, y, x+1, y+3), colGrid)
		}
	}
	for i := range 9 {
		y := planeY + min(planeH-1, i*planeH/8)
		for x := planeX; x < planeX+w; x += 6 {
			fill(c, image.Rect(x, y, x+3, y+1), colGrid)
		}
	}
	if !r.hasSig {
		return
	}
	for _, row := range []float64{r.sig.high, r.sig.low} {
		y := planeY + int(math.Round(row))
		fill(c, image.Rect(1, y-1, planeX-1, y+1), colMark)
		fill(c, image.Rect(planeX+w+1, y-1, min(1024, planeX+w+17), y+1), colMark)
	}
}

// planePage is a page with the plane, w columns wide, under our grid.
// TRLC-LINKS: REQ-HD-020
func (r *runner) planePage(w int, lines ...string) page {
	return page{
		Lines: lines, See: image.Rect(planeX, planeY, planeX+w, planeY+planeH),
		Draw: func(c *render.Image32) { r.grid(c, w) },
	}
}

// live keeps the plane's picture new while a page waits.
// TRLC-LINKS: REQ-HD-020
func (r *runner) live() {
	if _, err := r.b.Acquire(r.ctx); err != nil && r.ctx.Err() == nil {
		r.err = err
	}
}

// begin stages the known signal again for a check.
// TRLC-LINKS: REQ-HD-020
func (r *runner) begin(res *result, q setup) bool {
	if err := r.b.Configure(q); err != nil {
		res.note("the acquisition could not be set up: %v", err)
		return false
	}
	return true
}

// checkPlace is U1: is the plane at (19, 50), 1000 columns wide, and does
// a known trace sit on our grid?
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkPlace(res *result) {
	if !r.begin(res, r.set) {
		return
	}
	r.clearPage("U1: measuring the place of the waveform plane")
	var auto *bool
	if p, ok := r.measurePlace(res, "u1-plane", true); ok {
		miss, wrong := fit(p.edges, r.sig.edges, p.x0, planeW, p.x1)
		good := within(p.x0, planeX, 1) && within(p.width, planeW, 2) && within(p.y0, planeY, 2) &&
			within(p.gain, 1, 0.02) && wrong == 0
		auto = &good
		res.num("plane: first column (expected 19)", p.x0, "px")
		res.num("plane: columns (expected 1000)", p.width, "px")
		res.num("plane: first row (expected 50)", p.y0, "px")
		res.num("height of the trace over the record's", p.gain, "")
		res.num("edges: largest miss on ten divisions", miss, "px")
		res.num("edges: missing or too many", float64(wrong), "")
		res.num("signal", r.sig.freqHz, "Hz")
	}
	eye := r.eye(res, "Trace on the grid and level with the pink marks?", r.planePage(planeW,
		"U1. The yellow trace should reach both ends of the grid, and its top and bottom should be level with the short pink marks",
		"at the left and right edge. With a 1 kHz signal every rising step stands on a vertical line. Is it so?"), r.live)
	settle(res, auto, eye)
	switch {
	case res.Verdict == passed:
		res.Finding = "The plane is where the software expects it: (19, 50), 1000 columns."
	case auto != nil && !*auto:
		res.Finding = "The plane is not where the software expects it: see the numbers."
	case auto == nil && eye == nil:
		res.Finding = "Nothing decided it: no trace in the scope's own capture, and no answer."
	default:
		res.Finding = "The trace does not sit on the grid: see the picture and the answer."
	}
}

// How the plane answered the narrow mode.
const (
	squeezed  = "ten divisions in 804 columns"
	cut       = "the first eight divisions, cut at 804 columns"
	unchanged = "still ten divisions in 1000 columns"
	otherwise = "none of the expected pictures"
)

// shapeOf names what the plane shows in the narrow mode.
// TRLC-LINKS: REQ-HD-020
func shapeOf(p *place, s *square) string {
	_, wrongNarrow := fit(p.edges, s.edges, p.x0, narrowW, p.x1)
	_, wrongWide := fit(p.edges, s.edges, p.x0, planeW, p.x1)
	switch {
	case within(p.width, narrowW, 3) && wrongNarrow == 0:
		return squeezed
	case within(p.width, narrowW, 3) && wrongWide == 0:
		return cut
	case within(p.width, planeW, 3) && wrongWide == 0:
		return unchanged
	}
	return otherwise
}

// checkNarrow is U2: does MAP 0x0C4 = 804 draw ten correct divisions, with
// what else, and does it flicker?
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkNarrow(res *result) {
	if !r.begin(res, r.set) {
		return
	}
	r.clearPage("U2: measuring the plane with 804 columns")
	auto, latch := r.measureNarrow(res)
	narrow := func() {
		r.regs.do("U2: 804 columns", writeNarrow)
		if latch {
			r.regs.do("U2: display update", writeLatch)
		}
		r.width = narrowW
	}
	narrow()
	r.live()
	eye := r.eye(res, "All ten divisions of the trace inside the narrow grid?", r.planePage(narrowW,
		"U2. The trace should now fill the narrow grid: ten divisions, both ends inside, the same number of steps as before,",
		"level with the pink marks. Nothing should show right of the grid. Is it so?"), r.live)
	fact := settle(res, auto, eye)
	r.rep.Board.NarrowPlane = fact
	switch fact {
	case "yes":
		res.Finding = "The scope draws ten correct divisions in 804 columns."
		r.flicker(res, narrow)
	case "no":
		res.Finding = "The scope does not draw ten correct divisions in 804 columns."
	default:
		res.Finding = "Not settled whether the scope draws ten divisions in 804 columns."
	}
	r.restore("U2: back to 1000 columns")
	r.clearPage("U2: back to 1000 columns")
	if p, ok := r.measurePlace(res, "u2-back", true); ok {
		res.num("columns after going back (expected 1000)", p.width, "px")
		if !within(p.width, planeW, 3) {
			res.note("The plane did not come back to 1000 columns: switch the scope off and on.")
			res.Verdict = failed
		}
	}
}

// measureNarrow writes 804 columns, alone and then with the display update
// pulse, and reads what the plane shows. latch says that the pulse was
// needed.
// TRLC-LINKS: REQ-HD-020
func (r *runner) measureNarrow(res *result) (auto *bool, latch bool) {
	for _, step := range []struct {
		name, pic string
		latch     bool
	}{
		{"0x0C4 alone", "u2-narrow", false},
		{"0x0C4 and the display update pulse 0x08F", "u2-narrow-pulse", true},
	} {
		r.regs.do("U2: 804 columns", writeNarrow)
		if step.latch {
			r.regs.do("U2: display update", writeLatch)
		}
		r.width = narrowW
		if held, ok := r.measurePlace(res, step.pic+"-held", false); ok {
			res.note("%s, on the record already drawn: %s.", step.name, shapeOf(&held, &r.sig))
		}
		p, ok := r.measurePlace(res, step.pic, true)
		if !ok {
			return nil, true // unseen: the pulse is documented and does no harm
		}
		shape := shapeOf(&p, &r.sig)
		res.note("%s, on a new record: %s.", step.name, shape)
		res.num("columns with "+step.name, p.width, "px")
		res.num("first column with "+step.name, p.x0, "px")
		good := shape == squeezed && within(p.x0, planeX, 1)
		auto = &good
		if good {
			return auto, step.latch
		}
	}
	return auto, true
}

// flicker lets the owner watch the change of width, our picture changing
// with it: directly, and with the plane hidden in between.
// TRLC-LINKS: REQ-HD-020
func (r *runner) flicker(res *result, narrow func()) {
	if r.auto {
		return
	}
	for _, way := range []struct {
		name string
		hide bool
	}{{"directly", false}, {"with the plane hidden during the change", true}} {
		n := 0
		lines := []string{
			"U2. The width changes " + way.name + ", about once a second, and our grid with it.",
			"Look at the moment of the change. What do you see?",
		}
		opts := []string{"A clean change", "A short flash", "A wrong picture"}
		change := func() {
			n++
			if n%max(1, int(r.pace.flick/tickEvery)) != 0 {
				return
			}
			if way.hide {
				r.regs.do("U2: hidden for the change", writeBlank)
			}
			p := r.planePage(planeW, lines...)
			if r.width == planeW {
				p = r.planePage(narrowW, lines...)
			}
			p.Options = opts
			if r.width == planeW {
				narrow()
			} else {
				r.regs.do("U2: 1000 columns", writeWide, writeLatch)
				r.width = planeW
			}
			r.show(p)
			r.live()
			if way.hide {
				r.regs.do("U2: shown again", writeShow)
			}
		}
		p := r.planePage(r.width, lines...)
		p.Options = opts
		a := "no answer"
		if k := r.ask(p, change); k != noAnswer {
			a = opts[k]
		}
		res.Answers = append(res.Answers, "Change of width "+way.name+": "+a)
	}
}

// The patches of U3.
var (
	patchSolid = image.Rect(300, 80, 500, 500)
	patchHalf  = image.Rect(600, 80, 800, 500)
	colSolid   = render.RGB(24, 64, 160)
)

// halfGrey is mid grey at half opacity.
const halfGrey = render.Color(0x80808080)

// checkCover is U3: does our picture cover the plane where it is opaque?
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkCover(res *result) {
	if !r.begin(res, r.set) {
		return
	}
	paint := func(c *render.Image32) {
		fill(c, patchSolid, colSolid)
		fill(c, patchHalf, halfGrey)
	}
	p := page{Lines: []string{
		"U3. The blue field must be plain blue: no trace may shine through it. (The grey field right of it is half transparent",
		"on purpose and only photographed.) Is the blue field free of any trace?",
	}, See: image.Rect(planeX, planeY, planeX+planeW, planeY+planeH), Draw: paint}
	r.show(p)
	auto := r.measureCover(res)
	settle(res, auto, r.eye(res, "Blue field free of any trace?", p, r.live))
	switch res.Verdict {
	case passed:
		res.Finding = "An opaque part of our picture hides the plane."
	case failed:
		res.Finding = "The plane shines through an opaque part of our picture."
	default:
		res.Finding = "Not settled whether our picture hides the plane."
	}
}

// measureCover looks for the plane inside the solid patch.
// TRLC-LINKS: REQ-HD-020
func (r *runner) measureCover(res *result) *bool {
	shown, hidden, err := r.look(true)
	if err != nil {
		res.note("%v", err)
		return nil
	}
	r.rep.picture(res, "u3-cover", shown)
	t := planeTrace(shown, hidden, planeY, planeY+planeH)
	seen := 0
	for x := planeX; x < patchSolid.Min.X; x++ {
		if t.has(x) {
			seen++
		}
	}
	if seen <= (patchSolid.Min.X-planeX)/2 { // no trace beside the field either
		res.note(noTrace)
		return nil
	}
	through := 0
	blue := []uint8{24, 64, 160} // colSolid
	for y := patchSolid.Min.Y; y < patchSolid.Max.Y; y++ {
		for x := patchSolid.Min.X; x < patchSolid.Max.X; x++ {
			i := shown.PixOffset(x, y)
			if p := shown.Pix[i : i+3]; differs(p, hidden.Pix[i:i+3]) || differs(p, blue) {
				through++
			}
		}
	}
	res.num("pixels of the blue field that are not blue", float64(through), "")
	good := through == 0
	return &good
}

// The rows of the split (spec 07 §7.4): 115 above, a gap of 20, 345 below.
const splitTop, splitGap = 115, 20

// checkZoom is Z: does the split put the whole signal above and the
// magnified part below, where the specs say?
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkZoom(res *result) {
	q := r.set
	q.ZoomS = 2 * q.TdivS
	if !r.begin(res, q) {
		return
	}
	r.clearPage("Z: measuring the zoom split")
	var auto *bool
	if shown, hidden, err := r.look(true); err != nil {
		res.note("%v", err)
	} else if r.hasSig {
		r.rep.picture(res, "z-split", shown)
		auto = r.measureSplit(res, shown, hidden)
	}
	split := planeY + splitTop
	p := page{Lines: []string{
		"Z. Above: the whole signal, small. Below: two divisions of it, large. The dark band between them should be free",
		"of any trace, and each part should stay on its own side. Is it so?",
	}, See: image.Rect(planeX, planeY, planeX+planeW, planeY+planeH), Draw: func(c *render.Image32) {
		fill(c, image.Rect(planeX, split, planeX+planeW, split+1), colMark)
		fill(c, image.Rect(planeX, split+splitGap-1, planeX+planeW, split+splitGap), colMark)
	}}
	settle(res, auto, r.eye(res, "Two windows, nothing between the pink lines?", p, r.live))
	switch res.Verdict {
	case passed:
		res.Finding = "The plane splits into rows 0 to 114 and 135 to 479."
	case failed:
		res.Finding = "The split is not where the specs say."
	default:
		res.Finding = "Not settled where the split is."
	}
	if r.begin(res, r.set) { // the app's own way back: a commit without a zoom window
		r.live()
	}
}

// measureSplit compares the rows that hold a trace, above and below the
// middle of the gap, with where the split should put the signal.
// TRLC-LINKS: REQ-HD-020
func (r *runner) measureSplit(res *result, shown, hidden *image.RGBA) *bool {
	const middle = planeY + splitTop + splitGap/2
	good, seen := true, false
	for _, w := range []struct {
		name      string
		from, to  int // rows of the screen searched
		top, rows float64
	}{
		{"upper", 0, middle, 0, splitTop},
		{"lower", middle, 545, splitTop + splitGap, planeH - splitTop - splitGap},
	} {
		hi, lo := planeY+w.top+r.sig.high*w.rows/planeH, planeY+w.top+r.sig.low*w.rows/planeH
		res.note("%s window: rows %.0f to %.0f expected.", w.name, hi, lo)
		first, last, ok := extent(shown, hidden, w.from, w.to)
		if !ok {
			good = false
			res.note("%s window: no trace seen.", w.name)
			continue
		}
		seen = true
		res.num(w.name+" window: first row of the trace", float64(first), "px")
		res.num(w.name+" window: last row of the trace", float64(last), "px")
		good = good && within(float64(first), hi, 5) && within(float64(last), lo, 5)
	}
	if !seen {
		res.note(noTrace)
		return nil
	}
	return &good
}
