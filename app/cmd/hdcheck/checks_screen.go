// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"fmt"
	"image"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/render"
)

// textSizes are the design's text sizes, by the height of a capital
// letter, largest first, with a line as the design uses each.
var textSizes = [...]struct {
	cap        int
	face, line string
}{
	{20, "m28", "3.0042 V  277.8 kHz"},
	{16, "m22", "Pk-pk 3.0042 V  1.0000 kHz"},
	{14, "m20", "Period 1.0000 ms  Delay +235 µs"},
	{11, "s16", "Trigger position, Coupling, Peak to peak, 500 mV"},
	{10, "s14", "Bandwidth limit 20 MHz, Tap to switch on, Range used 40 %"},
}

// needCap is the smallest capital the design uses.
const needCap = 10

// The rulers: 60 px are 9 mm in the design (6.65 px a millimetre).
var (
	rulerH = image.Rect(60, 200, 960, 206)
	rulerV = image.Rect(500, 60, 506, 510)
)

// designPxPerMm is the design's figure.
const designPxPerMm = 6.65

// checkText is U5: which text can be read at 600 mm, and how large is a
// pixel?
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkText(res *result) {
	good, answered := 0, 0 // lines read, from the largest on
	for i, s := range textSizes {
		y, ok := r.yes(page{Title: "U5: the size of the text", Lines: []string{
			"Sit or stand as you do at the bench: your eyes about 60 cm from the screen.",
			fmt.Sprintf("Line %d of %d. Can you read it without leaning forward?", i+1, len(textSizes)),
		}, Draw: func(c *render.Image32) {
			text(c, s.face, 60, 240, s.line, colText)
			text(c, s.face, 60, 300, s.line, colDim)
		}}, nil)
		a := "no answer"
		if ok {
			a = map[bool]string{true: "yes", false: "no"}[y]
			answered++
		}
		res.Answers = append(res.Answers, fmt.Sprintf("Capitals of %d px readable at 60 cm? %s", s.cap, a))
		if !ok || !y {
			break
		}
		good++
	}
	if good > 0 {
		res.num("smallest capitals read at 60 cm (needed: 10)", float64(textSizes[good-1].cap), "px")
	}
	w := r.ruler(res, "width", rulerH, 135)
	h := r.ruler(res, "height", rulerV, 68)
	if w > 0 && h > 0 {
		x, y := float64(rulerH.Dx())/w, float64(rulerV.Dy())/h
		res.num("pixels per millimetre across (design: 6.65)", x, "px/mm")
		res.num("pixels per millimetre down (design: 6.65)", y, "px/mm")
		res.num("a touch target of 60 px is wide (design: 9)", 60/x, "mm")
		res.num("a touch target of 60 px is high (design: 9)", 60/y, "mm")
		if !within(x, designPxPerMm, 0.35) || !within(y, designPxPerMm, 0.35) {
			res.note("The pixels are not as large as the design took them to be: its sizes in millimetres need the figures above.")
		}
	}
	switch {
	case good == len(textSizes):
		res.set(passed, "All text sizes of the design are readable, down to capitals of %d px.", needCap)
	case answered == good: // the last line shown got no answer
		res.set(open, "Not answered for capitals of %d px.", textSizes[good].cap)
	default:
		res.set(failed, "Capitals of %d px cannot be read at 60 cm.", textSizes[good].cap)
	}
}

// ruler has the owner measure bar with a real ruler, starting from guess
// millimetres, and returns the millimetres, 0 when not measured.
// TRLC-LINKS: REQ-HD-020
func (r *runner) ruler(res *result, name string, bar image.Rectangle, guess float64) float64 {
	mm := guess
	for range maxPresses {
		k := r.ask(page{Title: "", Draw: func(c *render.Image32) {
			fill(c, bar, colText)
			at := image.Pt(60, 260)
			if bar.Dy() > bar.Dx() {
				at = image.Pt(560, 200)
			}
			text(c, body, at.X, at.Y, "Measure the white bar's "+name+".", colText)
			text(c, body, at.X, at.Y+30, "Set the number with the buttons:", colText)
			text(c, "m28", at.X, at.Y+66, fmt.Sprintf("%.0f mm", mm), colMark)
			text(c, small, at.X, at.Y+110, "No ruler? Press \"This is right\", then \"No\".", colDim)
		}, Options: []string{"1 mm less", "1 mm more", "This is right"}}, nil)
		switch k {
		case 0:
			mm = max(10, mm-1)
		case 1:
			mm++
		case 2:
			if mm == guess {
				if y, ok := r.yes(page{Title: "The " + name, Lines: []string{fmt.Sprintf("Did you really measure %.0f mm with a ruler?", mm)}}, nil); !ok || !y {
					res.note("The %s was not measured.", name)
					return 0
				}
			}
			res.num("measured "+name+" of the bar", mm, "mm")
			return mm
		default:
			res.note("The %s was not measured.", name)
			return 0
		}
	}
	res.note("The %s was not measured: no end of corrections.", name)
	return 0
}

// maxPresses bounds a ruler's corrections, so that a key or a contact that
// is stuck does not keep the page.
const maxPresses = 100

// needFPS is the design's proposal for software traces.
const needFPS = 25

// checkSoftware is U6: how many pictures a second with four traces drawn
// by the processor?
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkSoftware(res *result) {
	n := min(4, r.rep.Unit.Channels)
	q := setup{VoltsDiv: r.set.VoltsDiv, OffsetV: r.set.OffsetV, LevelV: r.set.LevelV, TdivS: r.set.TdivS}
	for c := range n {
		q.Channels = append(q.Channels, c)
	}
	if n < 4 {
		res.note("This scope has %d channels: the number for four must come from a four-channel one.", n)
	}
	if !r.begin(res, q) {
		return
	}
	hud := render.HUD{NumChans: r.rep.Unit.Channels, TdivS: q.TdivS, TrigPosFrac: 0.5, TrigRising: true, Running: true}
	for c := range n {
		hud.Ch[c] = render.Channel{VdivV: q.VoltsDiv, Probe: 1, Show: true}
	}
	hud.UI.Layout.Touch = true
	// Today's renderer without a hardware plane under it draws the traces
	// itself, in our picture.
	sf := render.NewImage32(&render.Metrics1024x600, hal.ARGB8888)
	var acquire, draw, present, drawOnly []float64
	took := func(list *[]float64, t0 time.Time) time.Time {
		now := time.Now()
		*list = append(*list, now.Sub(t0).Seconds()*1000)
		return now
	}
	r.regs.do("U6: plane hidden, the processor draws", writeBlank)
	begin := time.Now()
	for (time.Since(begin) < r.pace.draw || len(present) < 3) && r.ctx.Err() == nil {
		r.beat()
		t := time.Now()
		f, err := r.b.Acquire(r.ctx)
		if err != nil {
			res.note("acquisition: %v", err)
			break
		}
		t = took(&acquire, t)
		// An open input is a flat line, which is drawn faster than a signal:
		// every channel gets the known signal.
		for i := 1; i < len(f.Traces); i++ {
			t := f.Traces[0]
			t.Ch = f.Traces[i].Ch
			f.Traces[i] = t
		}
		hud.SampleS = f.SampleS
		render.Render(sf, f, hud, true)
		t1 := took(&draw, t)
		if err := r.b.Show(sf); err != nil {
			r.err = err
			break
		}
		took(&present, t1)
		drawOnly = append(drawOnly, time.Since(t).Seconds()*1000)
	}
	k, sec := len(present), time.Since(begin).Seconds()
	r.restore("U6: plane shown again")
	if k < 3 {
		res.Finding = "Not measured: too few pictures."
		return
	}
	all := float64(k) / sec
	can := 1000 / median(drawOnly)
	res.num("traces", float64(n), "")
	res.num("pictures per second, with new records", all, "/s")
	res.num("pictures per second the processor could draw", can, "/s")
	res.num("record: acquire and read, median", median(acquire), "ms")
	res.num("draw a picture, median", median(draw), "ms")
	res.num("draw a picture, 95 %", quantile(draw, 0.95), "ms")
	res.num("put it on the screen, median", median(present), "ms")
	res.note("Every trace is drawn from channel 1's record, so that no channel is an easy flat line.")
	res.note("Measured with today's whole screen, drawn afresh each time. The new interface's own trace drawer (slice 1) is not in this program yet; measure again with it.")
	switch {
	case can >= needFPS && all < needFPS:
		res.set(open, "The processor could draw %.0f pictures a second, but records came at only %.0f a second: not settled.", can, all)
	case all >= needFPS && n == 4:
		r.rep.Board.FastTraces = "yes"
		res.set(passed, "%.0f pictures a second with %d software traces; %d are needed.", all, n, needFPS)
	case all >= needFPS:
		res.set(measured, "%.0f pictures a second, but with only %d traces.", all, n)
	default:
		r.rep.Board.FastTraces = "no"
		res.set(failed, "%.0f pictures a second with %d software traces; %d are needed.", all, n, needFPS)
	}
}
