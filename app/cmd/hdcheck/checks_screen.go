// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"context"
	"fmt"
	"image"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/labeth/open-dso-core/render"
	"github.com/labeth/open-dso-core/render/hdtracebench"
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

// tracesID is the check of the software traces.
const tracesID = "U6"

// checkSoftware is U6: is the touch layout's own trace drawer
// (render.HDTracer) fast enough, with the acquisition stopped and with it
// running?
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkSoftware(res *result) {
	n := min(4, r.rep.Unit.Channels)
	q := setup{VoltsDiv: r.set.VoltsDiv, OffsetV: r.set.OffsetV, LevelV: r.set.LevelV, TdivS: r.set.TdivS}
	for c := range n {
		q.Channels = append(q.Channels, c)
	}
	if !r.begin(res, q) {
		return
	}
	back, present, err := r.b.Screen()
	if err != nil {
		res.Finding = "Not measured: " + err.Error() + "."
		return
	}
	scenes := slices.DeleteFunc(hdtracebench.Scenes(), func(s hdtracebench.Scene) bool { return s.Stress })
	if r.pace.scenes > 0 {
		scenes = scenes[:min(r.pace.scenes, len(scenes))]
	}
	o := hdtracebench.Options{
		Back: back, Present: present, Each: r.pace.scene, Least: r.pace.least, Scenes: scenes,
		Next: func(hdtracebench.Scene) bool { r.beat(); return r.ctx.Err() == nil },
	}
	r.regs.do(tracesID+": plane hidden, the processor draws", writeBlank)
	if r.step != nil {
		r.step(tracesID + ", plane hidden")
	}
	if err := r.b.Stop(); err != nil {
		res.note("stopping the acquisition: %v", err)
	}
	still := hdtracebench.Run(io.Discard, o)
	r.beat()
	running, records, rate := r.whileAcquiring(res, func() []hdtracebench.Times { return hdtracebench.Run(io.Discard, o) })
	r.restore(tracesID + ": plane shown again")
	r.rep.Board.FastTraces = judgeTraces(res, traceRuns{
		still: still, running: running, records: records, rate: rate,
		channels: n, scenes: len(scenes), short: r.pace.scenes > 0 || r.ctx.Err() != nil,
	})
}

// whileAcquiring runs draw while records are taken and read one after the
// other, as the app does beside its display, and counts them.
// TRLC-LINKS: REQ-HD-020
func (r *runner) whileAcquiring(res *result, draw func() []hdtracebench.Times) (ts []hdtracebench.Times, records int, rate float64) {
	ctx, stop := context.WithCancel(r.ctx)
	defer stop()
	var err error
	var wg sync.WaitGroup
	begin := time.Now()
	wg.Go(func() {
		// The board belongs to this goroutine until it ends: the drawing
		// touches the framebuffer's memory alone.
		for ctx.Err() == nil {
			if _, e := r.b.Acquire(ctx); e != nil {
				if ctx.Err() == nil {
					err = e
				}
				return
			}
			records++
		}
	})
	ts = draw()
	rate = float64(records) / time.Since(begin).Seconds()
	stop()
	wg.Wait()
	if err != nil {
		res.note("the acquisition ended early: %v", err)
		records = 0
	}
	return ts, records, rate
}

// traceRuns is what U6 measured.
type traceRuns struct {
	still, running []hdtracebench.Times // the acquisition stopped, running
	records        int                  // read during running; 0: it did not run
	rate           float64              // of them a second
	channels       int
	scenes         int  // in a complete run
	short          bool // not all scenes: no verdict
}

// judgeTraces writes the figures into res and returns the fact
// Board.FastTraces: the design's rule (section 13) must hold in both runs.
// TRLC-LINKS: REQ-HD-020
func judgeTraces(res *result, m traceRuns) string {
	for _, run := range []struct {
		name string
		ts   []hdtracebench.Times
	}{{"stopped", m.still}, {"acquiring", m.running}} {
		for _, t := range run.ts {
			name := run.name + ", " + t.Scene.Name + ": "
			res.num(name+"pictures a second it could draw", t.Rate(), "/s")
			res.num(name+"of one core at 25 a second", 100*t.Share(), "%")
			res.num(name+"traces alone, median", ms(t.Traces), "ms")
			res.num(name+"slow pictures", ms(t.Worst), "ms")
		}
	}
	res.num("channels acquired", float64(m.channels), "")
	res.num("records read a second while drawing", m.rate, "/s")
	res.note("Measured with the touch layout's own trace drawer, always four traces of made-up signals, today's interface around them.")
	res.note("Enough: every scene at %d pictures a second from at most %.0f %% of one core, its slowest one in twenty under %d ms.",
		hdtracebench.WantRate, 100*hdtracebench.WantShare, 1000/hdtracebench.WantRate)
	still, running := hdtracebench.Fast(m.still), hdtracebench.Fast(m.running)
	switch {
	case m.short || len(m.still) < m.scenes || len(m.running) < m.scenes:
		res.set(open, "Not all scenes were drawn: no verdict.")
	case !still:
		res.set(failed, "Four software traces are too slow, even with the acquisition stopped.")
		return "no"
	case m.records == 0:
		res.set(open, "Fast enough with the acquisition stopped; no record was read beside it, so the other half is not known.")
	case !running:
		res.set(failed, "Four software traces are fast enough only with the acquisition stopped.")
		return "no"
	case m.channels < 4:
		res.set(measured, "Fast enough, but only %d channels were acquired: a four-channel scope must confirm it.", m.channels)
	default:
		res.set(passed, "Four software traces are fast enough, with the acquisition stopped and running.")
		return "yes"
	}
	return unknown
}

// ms is d in milliseconds.
// TRLC-LINKS: REQ-HD-020
func ms(d time.Duration) float64 { return d.Seconds() * 1000 }
