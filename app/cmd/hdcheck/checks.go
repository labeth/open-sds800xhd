// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"
)

// pace is how long the checks take; the tests shorten it.
type pace struct {
	answer time.Duration // waiting for an answer
	touch  time.Duration // a touch exercise
	scene  time.Duration // one scene of the software traces
	least  int           // pictures of a scene, whatever the time; 0: twenty
	scenes int           // the first so many scenes; 0: all, and only then a verdict
	rest   time.Duration // the resting hand (U8)
	flick  time.Duration // between two changes of the plane's width
}

// unitPace is the pace on a scope.
var unitPace = pace{
	answer: 3 * time.Minute, touch: 6 * time.Second, scene: 2 * time.Second,
	rest: 10 * time.Minute, flick: 900 * time.Millisecond,
}

// runner runs the checks on a bench.
type runner struct {
	*ui
	regs *registers
	rep  *report
	pace pace
	save func(*report) // after every check

	set    setup // the known signal's acquisition, once prepare found it
	sig    square
	hasSig bool
	width  int               // the plane's columns now
	step   func(what string) // told of every check that starts
}

// newRunner is the checks on b.
// TRLC-LINKS: REQ-HD-020
func newRunner(ctx context.Context, b bench, rep *report, p pace, auto bool, beat func(), save func(*report)) *runner {
	rep.Unit = b.Info()
	return &runner{ui: newUI(ctx, b, beat, auto, p.answer), regs: b.Registers(), rep: rep, pace: p, save: save, width: planeW, step: func(string) {}}
}

// check is one entry of the program.
type check struct {
	id, title string
	alone     bool // needs nobody at the scope
	run       func(r *runner, res *result)
}

// checks is the program, in order. The numbers are those of the design
// (handover/hd/DESIGN.md, section 13); Z is the zoom split. U6 comes before
// the touch checks, and U10, so all that
// needs no hand runs first.
var checks = []check{
	{"U1", "Place of the waveform plane", true, (*runner).checkPlace},
	{"U2", "Ten divisions in 804 columns", true, (*runner).checkNarrow},
	{"U3", "Our picture covers the plane", true, (*runner).checkCover},
	{"Z", "Zoom split of the plane", true, (*runner).checkZoom},
	{tracesID, "Four software traces", true, (*runner).checkSoftware},
	{readoutID, "Reading long records", true, (*runner).checkReadout},
	{"U4", "Touch panel: contacts, rate, jitter, ends", false, (*runner).checkTouch},
	{"U7", "From finger to picture", false, (*runner).checkDrag},
	{"U5", "Text sizes and the size of a pixel", false, (*runner).checkText},
	{"U9", "Second tap and hold are found", false, (*runner).checkHints},
	{"U8", "Resting hand and cables", false, (*runner).checkRest},
}

// run runs the checks that only names (empty: all) and puts the registers
// back, whatever happens in them.
// TRLC-LINKS: REQ-HD-020
func (r *runner) run(only map[string]bool) {
	defer r.finish()
	r.prepare()
	for _, c := range checks {
		if len(only) > 0 && !only[c.id] {
			continue
		}
		res := result{ID: c.id, Title: c.title, Verdict: open}
		switch {
		case r.ctx.Err() != nil:
			res.set(skipped, "The program was stopped before this check.")
		case r.auto && !c.alone:
			res.set(skipped, "Needs a person at the scope: not part of the automatic run.")
		default:
			r.step(c.id + " " + c.title)
			c.run(r, &res)
			r.restore("after " + c.id)
		}
		if r.err != nil {
			res.note("a page could not be shown: %v", r.err)
			r.err = nil
		}
		r.rep.Results = append(r.rep.Results, res)
		r.update()
	}
}

// update writes the report as it stands.
// TRLC-LINKS: REQ-HD-020
func (r *runner) update() {
	r.rep.Writes, r.rep.WritesN = r.regs.log, r.regs.n
	r.rep.Seconds = time.Since(r.rep.Started).Seconds()
	if r.save != nil {
		r.save(r.rep)
	}
	r.beat()
}

// restore puts the plane's registers back to the app's start-up layout.
// TRLC-LINKS: REQ-HD-020
func (r *runner) restore(why string) {
	r.regs.do(why, writeRestore)
	r.width = planeW
}

// finish stops the acquisition and restores the registers; it runs on
// every way out, a panic included.
// TRLC-LINKS: REQ-HD-020
func (r *runner) finish() {
	if err := r.b.Stop(); err != nil {
		r.rep.Results = append(r.rep.Results, result{ID: "-", Title: "Stopping", Verdict: failed, Finding: err.Error()})
	}
	r.restore("end")
	r.rep.Restored = true
}

// scales are the V/div the program chooses from.
var scales = []float64{5, 2, 1, 0.5, 0.2, 0.1, 0.05, 0.02}

// signalTdiv is the time/div of the known signal: at 1 kHz, the usual
// frequency of a probe compensation output, every rising edge stands on a
// division line.
const signalTdiv = 1e-3

// prepare finds the known signal on channel 1.
// TRLC-LINKS: REQ-HD-020
func (r *runner) prepare() {
	lines := []string{
		"This program checks what the new touch interface needs from this scope.",
		"It changes no setting. At the end you switch the scope off and on.",
		"",
		"Connect a probe to channel 1, set it to 1x, and put its tip on the",
		"probe compensation output at the front (a square wave of about 1 kHz).",
	}
	for {
		r.ask(page{Title: "Unit check", Lines: lines, Options: []string{"Ready"}}, nil)
		if r.ctx.Err() != nil {
			return
		}
		err := r.findSignal()
		if err == nil {
			r.hasSig = true
			return
		}
		again := r.ask(page{
			Title: "No usable signal on channel 1",
			Lines: []string{
				err.Error() + ".", "",
				"Check the probe. Without the signal the program can only ask you",
				"what you see; it cannot measure the plane.",
			},
			Options: []string{"Try again", "Go on without"},
		}, nil)
		if again != 0 {
			r.set = setup{Channels: []int{0}, VoltsDiv: 1, TdivS: signalTdiv}
			return
		}
	}
}

// findSignal looks for a square wave from coarse to fine and sets the
// scale, position and level that show it over about five divisions.
// TRLC-LINKS: REQ-HD-020
func (r *runner) findSignal() error {
	last := errors.New("no square wave found")
	for _, vd := range []float64{2, 0.5, 0.1} {
		q := setup{Channels: []int{0}, VoltsDiv: vd, TdivS: signalTdiv}
		s, err := r.recordOf(q)
		if err != nil {
			last = err
			continue
		}
		mid, span := (s.hiV+s.loV)/2, s.hiV-s.loV
		for _, v := range scales {
			if v >= span/5 {
				q.VoltsDiv = v
			}
		}
		q.OffsetV, q.LevelV = -mid, mid
		if s, err = r.recordOf(q); err != nil {
			last = err
			continue
		}
		if n := len(s.edges); n < 4 || n > 60 {
			last = fmt.Errorf("the signal has %d edges on the screen at 1 ms/div; 4 to 60 are needed", n)
			continue
		}
		r.set, r.sig = q, s
		return nil
	}
	return last
}

// recordOf acquires with q and reads the signal from the record.
// TRLC-LINKS: REQ-HD-020
func (r *runner) recordOf(q setup) (square, error) {
	r.beat()
	if err := r.b.Configure(q); err != nil {
		return square{}, err
	}
	f, err := r.b.Acquire(r.ctx)
	if err != nil {
		return square{}, err
	}
	s, ok := signalOf(f)
	if !ok || s.high < 1 || s.low > planeH-2 {
		return square{}, fmt.Errorf("no square wave found at %g V/div", q.VoltsDiv)
	}
	return s, nil
}

// settle joins what the program measured with what the owner saw. A nil is
// no statement. Two that disagree settle nothing.
// TRLC-LINKS: REQ-HD-020
func settle(res *result, instrument, eye *bool) (fact string) {
	switch {
	case instrument == nil && eye == nil:
		return unknown
	case instrument != nil && eye != nil && *instrument != *eye:
		res.Verdict = open
		res.note("The measurement and the owner's answer disagree: look at the pictures.")
		return unknown
	}
	v := instrument
	if v == nil {
		v = eye
	}
	if *v {
		res.Verdict = passed
		return "yes"
	}
	res.Verdict = failed
	return "no"
}

// eye asks question q with a page and keeps the answer in res.
// TRLC-LINKS: REQ-HD-020
func (r *runner) eye(res *result, q string, p page, tick func()) *bool {
	y, ok := r.yes(p, tick)
	a := "no answer"
	if ok {
		a = map[bool]string{true: "yes", false: "no"}[y]
	} else if r.auto {
		return nil
	}
	res.Answers = append(res.Answers, q+" "+a)
	if !ok {
		return nil
	}
	return &y
}

// within reports |a − b| ≤ d.
// TRLC-LINKS: REQ-HD-020
func within(a, b, d float64) bool { return math.Abs(a-b) <= d }
