// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/render"
)

// contactColors tell the contacts apart, by the panel's number.
var contactColors = [...]render.Color{
	render.RGB(250, 210, 60), render.RGB(240, 110, 200), render.RGB(90, 200, 250), render.RGB(120, 220, 130),
	render.RGB(250, 150, 70), render.RGB(180, 150, 250), render.RGB(230, 230, 230), render.RGB(120, 160, 250),
	render.RGB(250, 110, 110), render.RGB(150, 230, 210),
}

// contactSize is the marker's half side.
const contactSize = 22

// drawContacts repaints p's page and marks every contact with its number.
// TRLC-LINKS: REQ-HD-020
func (r *runner) drawContacts(p page, rs []touchReport) {
	p.draw(r.c)
	last := rs[len(rs)-1]
	for _, c := range last.Contacts {
		col := contactColors[max(0, c.ID)%len(contactColors)]
		fill(r.c, image.Rect(c.X-contactSize, c.Y-contactSize, c.X+contactSize, c.Y+contactSize), col)
		text(r.c, title, c.X-10, c.Y-contactSize-40, strconv.Itoa(c.ID), col)
	}
	text(r.c, "m28", 24, 500, fmt.Sprintf("%d contacts", len(last.Contacts)), colText)
	r.present()
}

// exercise is one touch exercise of U4 with its reports.
// TRLC-LINKS: REQ-HD-020
func (r *runner) exercise(res *result, name string, lines ...string) ([]touchReport, bool) {
	p := page{Title: name, Lines: append(lines, "", fmt.Sprintf("It measures for %.0f seconds from the first touch. Run/Stop goes on.", r.pace.touch.Seconds()))}
	rs, err := r.listen(p, r.pace.touch, false, func(n []touchReport) { r.drawContacts(p, n) })
	if err != nil {
		res.note("the touch panel cannot be read: %v", err)
		return nil, false
	}
	if len(rs) == 0 {
		res.note("%s: no touch arrived.", name)
	}
	return rs, len(rs) > 0
}

// The limits of U4, from the design's rules (section 8): a drag starts at
// 13 px, so a resting finger must stay well under it, and a pinch needs
// two contacts that keep their numbers.
const (
	needContacts = 3   // "three or more contacts cancel"
	needRateHz   = 50  // this program's proposal: a report for every picture at 50 a second
	needJitterPx = 6.5 // half the drag threshold
)

// checkTouch is U4: how many contacts, how often, how steady, and does
// each contact keep its number?
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkTouch(res *result) {
	hands, ok := r.exercise(res, "U4, 1 of 6: all fingers",
		"Put all ten fingers on the glass, one after the other,", "and keep them there. Each should show its own number.")
	if !ok {
		res.Finding = "No touch was measured."
		return
	}
	all := touchStatsOf(hands)
	res.num("contacts at once", float64(all.Most), "")
	res.note("event protocol %c; contacts at once lasted %d reports; %d queue overflows", all.Protocol, all.MostIn, all.Dropped)

	done := 1
	var misses []string // the limits missed
	limit := func(ok bool, what string) {
		if !ok {
			misses = append(misses, what)
		}
	}
	limit(all.Most >= needContacts, fmt.Sprintf("at least %d contacts at once", needContacts))
	r.lifted(res, "all fingers", all, limit)
	if move, ok := r.exercise(res, "U4, 2 of 6: one moving finger", "Draw quick circles with one finger, without lifting it."); ok {
		done++
		s := touchStatsOf(move)
		if s.PeriodMs > 0 {
			hz := 1000 / s.PeriodMs
			res.num("reports per second, one finger", hz, "Hz")
			res.num("longest time between reports (99 %)", s.WorstMs, "ms")
			limit(hz >= needRateHz, fmt.Sprintf("%d reports a second", needRateHz))
		}
		res.num("times the finger was lost in one stroke", float64(len(tracksOf(move))-1), "")
	}
	if rest, ok := r.exercise(res, "U4, 3 of 6: one resting finger", "Lay one finger on the glass and keep it still."); ok {
		done++
		longest := &touchTrack{}
		for _, t := range tracksOf(rest) {
			if t.Dur >= longest.Dur {
				longest = t
			}
		}
		worst, rms := longest.jitter()
		res.num("resting finger: farthest from its middle", worst, "px")
		res.num("resting finger: spread (rms)", rms, "px")
		res.num("resting finger: travel from the landing", longest.Travel, "px")
		limit(worst <= needJitterPx && longest.Travel < dragPx, fmt.Sprintf("a rest within %.1f px", needJitterPx))
	}
	if two, ok := r.exercise(res, "U4, 4 of 6: two crossing fingers", "Slide two fingers past each other, closely, several times,", "without lifting them. Watch that each keeps its number."); ok {
		done++
		s := touchStatsOf(two)
		if s.PeriodMs > 0 {
			res.num("reports per second, two fingers", 1000/s.PeriodMs, "Hz")
		}
		res.num("two fingers: numbers exchanged", float64(s.Swaps), "")
		res.num("two fingers: contacts seen in all (2 = none lost)", float64(len(tracksOf(two))), "")
		limit(s.Swaps == 0, "numbers kept when fingers cross")
	}
	kept := r.eye(res, "Each finger kept its number when they crossed?",
		page{Title: "U4: the numbers", Lines: []string{"Did each finger keep its number while the two crossed?"}}, nil)
	limit(kept == nil || *kept, "numbers kept when fingers cross, as seen")
	if r.checkLift(res, limit) {
		done++
	}
	if r.checkLost(res, limit) {
		done++
	}
	switch {
	case len(misses) > 0:
		res.set(failed, "The panel misses a limit of the design's rules: %s.", strings.Join(misses, "; "))
	case done < 6: // an exercise is missing
		res.set(open, "Only a part of the exercises was done: see the numbers.")
	default:
		res.set(passed, "%d contacts at once, each with its own number until it lifts, quick and steady enough for the design's rules.", all.Most)
	}
}

// lifted waits until no finger is down after an exercise that ended with s:
// one that stays is an end that never came.
// TRLC-LINKS: REQ-HD-020
func (r *runner) lifted(res *result, name string, s touchStats, limit func(bool, string)) {
	left := s.Left
	if left > 0 {
		left = r.settle(page{Title: "U4: lift all fingers", Lines: []string{"Take every finger off the glass. This page goes on by itself."}}, left)
	}
	res.num(name+": contacts that never ended", float64(left), "")
	limit(left == 0, "an end for every finger")
}

// settle shows p until the panel reports no contact, and returns how many
// are left when that takes too long.
// TRLC-LINKS: REQ-HD-020
func (r *runner) settle(p page, left int) int {
	r.show(p)
	ch, err := r.b.Touch()
	if err != nil {
		return left
	}
	end := time.NewTimer(2 * r.pace.touch)
	defer end.Stop()
	tk := time.NewTicker(tickEvery)
	defer tk.Stop()
	r.opened()
	for left > 0 {
		select {
		case <-r.ctx.Done():
			return left
		case <-end.C:
			return left
		case <-tk.C:
			r.beat()
		case rep, ok := <-ch:
			if !ok {
				return left
			}
			left = len(rep.Contacts)
		}
	}
	return 0
}

// checkLift is U4's fifth exercise: a finger that lifts first ends, and the
// others keep their numbers (three fingers and more).
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkLift(res *result, limit func(bool, string)) bool {
	rs, ok := r.exercise(res, "U4, 5 of 6: the first finger lifts first",
		"Put three fingers down, one after the other, well apart, and keep them there.",
		"Lift the first one, then put it down again. Then lift the second one.", "The others keep their numbers.")
	if !ok {
		return false
	}
	s := touchStatsOf(rs)
	res.num("lifting: contacts at once", float64(s.Most), "")
	res.num("lifting: numbers changed", float64(s.Renamed), "")
	limit(s.Renamed == 0, "a number kept until its finger lifts")
	r.lifted(res, "lifting", s, limit)
	if s.Protocol == protoA {
		res.note("The panel sends lists, not slots: the app keeps the numbers by the driver's ids, or else by place.")
	}
	if s.Most < 3 || !someLift(rs) {
		res.note("Lifting: three fingers were not down at once, or none lifted before the others: not answered.")
		return false
	}
	return true
}

// someLift reports whether a finger lifted out of three or more while
// others stayed.
// TRLC-LINKS: REQ-HD-020
func someLift(rs []touchReport) bool {
	for i := range rs {
		if i > 0 && len(rs[i-1].Contacts) >= 3 && len(rs[i].Contacts) > 0 && len(rs[i].Contacts) < len(rs[i-1].Contacts) {
			return true
		}
	}
	return false
}

// checkLost is U4's sixth exercise: the program leaves the panel's events
// unread until the kernel's queue overflows (SYN_DROPPED), and then has to
// know again which fingers are down, as the app has to after a stall.
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkLost(res *result, limit func(bool, string)) bool {
	p := page{Title: "U4, 6 of 6: lost reports", Lines: []string{
		"Put three fingers down and move them in small circles all the time.",
		fmt.Sprintf("After %.0f seconds the program stops listening, on purpose: the marks stand still.", (r.pace.touch / 2).Seconds()),
		"In that time lift ONE finger and go on with the others.",
		"Then the marks come back.", "", "Run/Stop goes on.",
	}}
	held := false
	var first time.Time // the fingers get a while to land
	rs, err := r.listen(p, 3*r.pace.touch/2, false, func(n []touchReport) {
		r.drawContacts(p, n)
		if first.IsZero() {
			first = time.Now()
		}
		if !held && time.Since(first) >= r.pace.touch/2 && len(n[len(n)-1].Contacts) > 0 {
			held = true
			r.b.HoldTouch(r.pace.touch / 2)
		}
	})
	if err != nil || len(rs) == 0 {
		res.note("Lost reports: no touch arrived.")
		return false
	}
	s := touchStatsOf(rs)
	res.num("lost reports: queue overflows", float64(s.Dropped), "")
	r.lifted(res, "lost reports", s, limit)
	if s.Dropped == 0 {
		res.note("Lost reports: the kernel's queue did not overflow (did the fingers move?): not answered.")
		return false
	}
	res.num("lost reports: state not read again", float64(s.Unread), "")
	limit(s.Unread == 0, "the state of the slots read again after lost reports")
	right := r.eye(res, "After the pause, did the marks show just the fingers that were on the glass?",
		page{Title: "U4: after the pause", Lines: []string{"When the marks came back: was there one for each finger on the glass,", "and none for the finger that you had lifted?"}}, nil)
	limit(right == nil || *right, "the right fingers after lost reports")
	return right != nil
}

// checkDrag is U7: how long from the finger's report to the picture that
// shows it?
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkDrag(res *result) {
	if !r.begin(res, r.set) {
		return
	}
	p := r.planePage(planeW, "U7. Drag the pink bar left and right for some seconds, slowly and quickly. The scope measures from the panel's report",
		"to the picture. Watch how far the bar stays behind the finger. Run/Stop goes on.")
	bar := func(x int) image.Rectangle { return image.Rect(x-8, planeY, x+8, planeY+planeH) }
	p.Draw = func(c *render.Image32) {
		r.grid(c, planeW)
		fill(c, bar(512), colMark)
	}
	var delays, frames []float64
	at := 512
	var before time.Time
	rs, err := r.listen(p, 2*r.pace.touch, false, func(n []touchReport) {
		last := n[len(n)-1]
		if len(last.Contacts) == 0 {
			before = time.Time{}
			return
		}
		// Only the bar's columns change: what a drag must repaint in the new
		// interface, at the least.
		fill(r.c, bar(at), render.Transparent)
		at = min(max(last.Contacts[0].X, planeX+8), planeX+planeW-8)
		fill(r.c, bar(at), colMark)
		r.present()
		now := time.Now()
		delays = append(delays, now.Sub(last.T).Seconds()*1000)
		if !before.IsZero() {
			frames = append(frames, now.Sub(before).Seconds()*1000)
		}
		before = now
	})
	if err != nil || len(delays) < 20 {
		res.note("%d pictures measured, 20 are needed: %v", len(delays), err)
		res.Finding = "Not measured: too few movements."
		return
	}
	res.num("reports in all", float64(len(rs)), "")
	res.num("finger to picture, median", median(delays), "ms")
	res.num("finger to picture, 95 %", quantile(delays, 0.95), "ms")
	res.num("time between two pictures, median", median(frames), "ms")
	res.note("From the kernel's time of the touch report to the return of the page flip. The panel's own scan and the controller's delay before the report are not in it.")
	feel := []string{"Direct", "A little behind", "Too slow"}
	a := "no answer"
	if k := r.ask(page{Title: "U7: how it felt", Lines: []string{"How did the bar follow your finger?"}, Options: feel}, nil); k != noAnswer {
		a = feel[k]
	}
	res.Answers = append(res.Answers, "How did the bar follow the finger? "+a)
	res.set(measured, "%.0f ms from the touch report to the picture (median), felt: %s.", median(delays), a)
}

// checkRest is U8: what do a resting hand and a cable do on the glass in
// ten minutes?
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkRest(res *result) {
	mins := r.pace.rest.Minutes()
	p := page{Title: "U8: hand and cables on the glass", Lines: []string{
		fmt.Sprintf("This page waits %.0f minutes. Work as you would at the bench:", mins),
		"rest the edge of your hand on the glass while you turn a knob, let the",
		"probe cable lie across the screen, lean the probe against the frame.",
		"Do not touch anything on purpose.", "",
		"The key Run/Stop ends it early.",
	}}
	began := time.Now()
	rs, err := r.listen(p, r.pace.rest, true, nil)
	if err != nil {
		res.note("the touch panel cannot be read: %v", err)
		res.Finding = "Not measured."
		return
	}
	ts := tracksOf(rs)
	taps, holds, drags, many := 0, 0, 0, 0
	var longest time.Duration
	for _, t := range ts {
		longest = max(longest, t.Dur)
		switch {
		case t.Travel >= dragPx:
			drags++
		case t.Dur >= holdFor:
			holds++
		default:
			taps++
		}
	}
	for i, x := range rs {
		if len(x.Contacts) >= needContacts && (i == 0 || len(rs[i-1].Contacts) < needContacts) {
			many++
		}
	}
	res.num("minutes watched", time.Since(began).Minutes(), "min")
	res.num("contacts", float64(len(ts)), "")
	res.num("contacts that moved 13 px or more (could drag)", float64(drags), "")
	res.num("contacts longer than 600 ms, still (could hold)", float64(holds), "")
	res.num("short, still contacts (could tap)", float64(taps), "")
	res.num("longest contact", longest.Seconds(), "s")
	res.num("times with three or more contacts (all is cancelled)", float64(many), "")
	res.set(measured, "%d contacts in %.1f minutes; %d of them moved far enough to drag something that lies under them.",
		len(ts), time.Since(began).Minutes(), drags)
	if len(ts) == 0 {
		res.note("Nothing at all touched the glass: did a hand or a cable rest on it?")
	}
}

// The rules of the design's recogniser that U9 uses.
const holdFor = 600 * time.Millisecond

// The mock-up of U9: one dock cell with the arrow, and Undo with its mark,
// at the places and sizes of the design (section 3).
var (
	cellRect = image.Rect(0, 530, 240, 600)
	undoRect = image.Rect(964, 0, 1024, 50)
)

// hintPage is the mock-up with a task.
// TRLC-LINKS: REQ-HD-020
func hintPage(task string, done bool) page {
	return page{Draw: func(c *render.Image32) {
		fill(c, image.Rect(0, 0, 1024, 50), colBar)
		fill(c, image.Rect(0, 530, 1024, 600), colBar)
		fill(c, cellRect, colButton)
		text(c, body, 12, 532, "1  500 mV", render.RGB(250, 210, 60))
		text(c, small, 12, 562, "DC  1x", colText)
		text(c, body, 130, 532, "pp 3.00 V", colText)
		for i := range 7 { // the arrow: a second tap opens the drawer
			fill(c, image.Rect(222-i, 538+i, 223+i, 539+i), colText)
		}
		text(c, small, 972, 12, "Undo", colText)
		for i := range 8 { // the corner mark: it can be held
			fill(c, image.Rect(1023-i, 42+i, 1024, 43+i), colText)
		}
		text(c, body, 60, 200, task, colText)
		text(c, small, 60, 240, "Nothing on this page does any harm. The key Run/Stop gives up.", colDim)
		if done {
			text(c, title, 60, 290, "Found.", render.RGB(120, 220, 130))
		}
	}}
}

// checkHints is U9: does the owner find the second tap on a selected cell
// and the hold on Undo, from the small marks alone?
// TRLC-LINKS: REQ-HD-020
func (r *runner) checkHints(res *result) {
	r.ask(page{Title: "U9: two small marks", Lines: []string{
		"The next two pages show a part of the new screen and a task. Nothing",
		"explains how it is done: that is the question. Take your time.",
	}, Options: []string{"Start"}}, nil)
	found := 0
	for _, h := range []struct{ name, task, way string }{
		{"channel settings", "Channel 1 is selected. Open its settings.", "tapping the selected cell at the bottom left"},
		{"list of steps", "Open the list of the steps that can be undone.", "holding Undo at the top right"},
	} {
		start := time.Now()
		tries, ok := r.task(h.task, h.name == "list of steps")
		took := time.Since(start).Seconds()
		if ok {
			found++
			r.show(hintPage(h.task, true))
			res.num("time until the "+h.name+" was found", took, "s")
		} else {
			res.note("The way to the %s (%s) was not found.", h.name, h.way)
		}
		res.num("touches before the "+h.name+" was found", float64(tries), "")
	}
	res.note("One person who has read about the design is a weak test: better let someone try who has not.")
	if found == 2 {
		res.set(passed, "Both the second tap and the hold were found from their marks.")
		return
	}
	res.set(failed, "%d of the 2 marks were understood.", found)
}

// task shows a task until it is done: a tap on the cell, or a hold on Undo.
// It gives the touches before it, and whether it was done.
// TRLC-LINKS: REQ-HD-020
func (r *runner) task(what string, hold bool) (tries int, ok bool) {
	r.show(hintPage(what, false))
	r.drain()
	end := time.NewTimer(r.pace.answer)
	defer end.Stop()
	tk := time.NewTicker(tickEvery / 3)
	defer tk.Stop()
	target := cellRect
	if hold {
		target = undoRect
	}
	at := image.Pt(math.MinInt32, 0)
	var since time.Time
	r.opened()
	for {
		select {
		case <-r.ctx.Done():
			return tries, false
		case <-end.C:
			return tries, false
		case <-tk.C:
			r.beat()
			if hold && !since.IsZero() && at.In(target) && time.Since(since) >= holdFor {
				return tries, true
			}
		case ev, open := <-r.b.Events():
			switch {
			case !open || ev.Kind == hal.KeyEvent && ev.Down && ev.Key == answerKeys[0].key:
				return tries, false
			case ev.Kind != hal.TouchEvent:
			case ev.Gesture == hal.TouchMove:
				if math.Hypot(float64(ev.TouchX-at.X), float64(ev.TouchY-at.Y)) >= dragPx {
					since = time.Time{} // no hold any more
				}
			case ev.Down:
				at, since = image.Pt(ev.TouchX, ev.TouchY), time.Now()
			default:
				in := at.In(target)
				if held := !since.IsZero() && time.Since(since) >= holdFor; in && held == hold {
					return tries, true
				}
				tries++
				since = time.Time{}
			}
		}
	}
}
