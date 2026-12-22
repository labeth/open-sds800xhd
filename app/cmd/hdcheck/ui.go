// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"context"
	"image"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/render"
	coreui "github.com/labeth/open-dso-core/uimodel/panel"
)

// The pages' colours: plain, high contrast, none of them a trace's.
var (
	colBack   = render.RGB(14, 18, 24)
	colBar    = render.RGB(38, 48, 60)
	colText   = render.RGB(236, 240, 244)
	colDim    = render.RGB(160, 172, 184)
	colButton = render.RGB(68, 98, 127)
	colMark   = render.RGB(255, 90, 200)
	colGrid   = render.RGB(120, 128, 136)
)

// page is one screen: a title and lines of text, or, with See, the
// waveform plane showing through See with two lines over it; and what the
// owner can answer.
type page struct {
	Title   string
	Lines   []string
	See     image.Rectangle
	Draw    func(c *render.Image32)
	Options []string // at most three
}

// The page's layout.
const (
	buttonY, buttonH = 540, 56
	noAnswer         = -1
)

// answerKeys are the front panel keys that answer beside the buttons, in
// the options' order, with their names on the panel.
var answerKeys = [...]struct{ key, label string }{
	{coreui.KeyRunStop, "Run/Stop"}, {coreui.KeySingle, "Single"}, {coreui.KeyMenu, "Menu"},
}

// buttonRect is where button i of n stands.
// TRLC-LINKS: REQ-HD-020
func buttonRect(i, n int) image.Rectangle {
	w := (1000 - 12*(n-1)) / n
	x := planeX + i*(w+12)
	return image.Rect(x, buttonY, x+w, buttonY+buttonH)
}

// fill paints r.
// TRLC-LINKS: REQ-HD-020
func fill(c *render.Image32, r image.Rectangle, col render.Color) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c.SetPixel(x, y, col)
		}
	}
}

// draw paints the page.
// TRLC-LINKS: REQ-HD-020
func (p *page) draw(c *render.Image32) {
	c.Fill(colBack)
	if p.See.Empty() {
		text(c, title, 24, 14, p.Title, colText)
		for i, l := range p.Lines {
			text(c, body, 24, 68+30*i, l, colText)
		}
	} else {
		fill(c, p.See, render.Transparent)
		for i, l := range p.Lines {
			text(c, small, 24, 1+23*i, l, colText)
		}
	}
	if p.Draw != nil {
		p.Draw(c)
	}
	for i, o := range p.Options {
		r := buttonRect(i, len(p.Options))
		fill(c, r, colButton)
		text(c, body, (r.Min.X+r.Max.X-width(body, o))/2, r.Min.Y+1, o, colText)
		k := "or key " + answerKeys[i].label
		text(c, small, (r.Min.X+r.Max.X-width(small, k))/2, r.Min.Y+29, k, colText)
	}
}

// ui shows pages and takes answers.
type ui struct {
	ctx    context.Context //nolint:containedctx // the program's one lifetime: every wait of a page ends with it
	b      bench
	c      *render.Image32
	beat   func() // tells the guardian that the program lives
	auto   bool   // nobody answers
	answer time.Duration
	err    error  // the last picture that could not be shown
	opened func() // a page is up and takes answers: the tests act on it
}

// newUI is the pages on bench b.
// TRLC-LINKS: REQ-HD-020
func newUI(ctx context.Context, b bench, beat func(), auto bool, answer time.Duration) *ui {
	return &ui{ctx: ctx, b: b, c: render.NewImage32(&render.Metrics1024x600, hal.ARGB8888), beat: beat, auto: auto, answer: answer, opened: func() {}}
}

// show puts page p up.
// TRLC-LINKS: REQ-HD-020
func (u *ui) show(p page) {
	p.draw(u.c)
	u.present()
}

// present puts the canvas up.
// TRLC-LINKS: REQ-HD-020
func (u *ui) present() {
	u.beat()
	if err := u.b.Show(u.c); err != nil {
		u.err = err
	}
}

// drain forgets the keys and touches of the page before.
// TRLC-LINKS: REQ-HD-020
func (u *ui) drain() {
	for {
		select {
		case _, ok := <-u.b.Events():
			if !ok {
				return
			}
		default:
			return
		}
	}
}

// tickEvery is how often a page's tick runs while it waits.
const tickEvery = 150 * time.Millisecond

// ask shows p and returns the option chosen, noAnswer when nobody chose
// one in time or nobody is there to. tick, when not nil, runs meanwhile
// (new records for the plane, a page that changes).
// TRLC-LINKS: REQ-HD-020
func (u *ui) ask(p page, tick func()) int {
	u.show(p)
	if u.auto {
		return noAnswer
	}
	u.drain()
	end := time.NewTimer(u.answer)
	defer end.Stop()
	tk := time.NewTicker(tickEvery)
	defer tk.Stop()
	press := newPresses(len(p.Options))
	events := u.b.Events()
	u.opened()
	for {
		select {
		case <-u.ctx.Done():
			return noAnswer
		case <-end.C:
			return noAnswer
		case <-tk.C:
			u.beat()
			if tick != nil {
				tick()
			}
		case ev, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			if a := press.take(ev); a != noAnswer {
				return a
			}
		}
	}
}

// yes asks a question with "yes" and "no"; ok is false without an answer.
// TRLC-LINKS: REQ-HD-020
func (u *ui) yes(p page, tick func()) (yes, ok bool) {
	p.Options = []string{"Yes", "No", "Cannot say"}
	switch u.ask(p, tick) {
	case 0:
		return true, true
	case 1:
		return false, true
	}
	return false, false
}

// presses turns events into answers: a key at once, a button when the
// finger that went down on it lifts on it.
type presses struct {
	n    int
	down map[int]int // contact → button
}

// newPresses is for n options.
// TRLC-LINKS: REQ-HD-020
func newPresses(n int) *presses { return &presses{n: n, down: map[int]int{}} }

// take is the option ev chooses, or noAnswer.
// TRLC-LINKS: REQ-HD-020
func (p *presses) take(ev hal.InputEvent) int {
	switch ev.Kind {
	case hal.KeyEvent:
		for i := range p.n {
			if ev.Down && ev.Key == answerKeys[i].key {
				return i
			}
		}
	case hal.TouchEvent:
		if ev.Gesture == hal.TouchMove {
			return noAnswer
		}
		at := noAnswer
		for i := range p.n {
			if image.Pt(ev.TouchX, ev.TouchY).In(buttonRect(i, p.n)) {
				at = i
			}
		}
		if ev.Down {
			p.down[ev.Contact] = at
			return noAnswer
		}
		was, ok := p.down[ev.Contact]
		delete(p.down, ev.Contact)
		if ok && was == at {
			return at
		}
	case hal.KnobEvent, hal.Overload:
	}
	return noAnswer
}

// listen shows p and collects the touch panel's reports for d from the
// first contact on, waiting for that as long as for an answer. live, when
// not nil, runs for every batch of new reports. The key Run/Stop ends it.
// TRLC-LINKS: REQ-HD-020
func (u *ui) listen(p page, d time.Duration, atOnce bool, live func(fresh []touchReport)) ([]touchReport, error) {
	u.show(p)
	ch, err := u.b.Touch()
	if err != nil {
		return nil, err
	}
	for len(ch) > 0 {
		<-ch
	}
	u.drain()
	wait := u.answer
	if atOnce {
		wait = d
	}
	end := time.NewTimer(wait)
	defer end.Stop()
	tk := time.NewTicker(tickEvery)
	defer tk.Stop()
	var rs []touchReport
	events := u.b.Events()
	u.opened()
	for {
		select {
		case <-u.ctx.Done():
			return rs, nil
		case <-end.C:
			return rs, nil
		case <-tk.C:
			u.beat()
		case ev, ok := <-events:
			if !ok {
				events = nil
			} else if ev.Kind == hal.KeyEvent && ev.Down && ev.Key == answerKeys[0].key {
				return rs, nil
			}
		case r, ok := <-ch:
			if !ok {
				return rs, nil
			}
			if len(rs) == 0 && len(r.Contacts) == 0 {
				continue // the last page's finger lifting
			}
			if len(rs) == 0 && !atOnce {
				end.Reset(d)
			}
			k := len(rs)
			rs = append(rs, r)
			for more := true; more; { // a slow picture takes the newest
				select {
				case r, ok := <-ch:
					if more = ok; ok {
						rs = append(rs, r)
					}
				default:
					more = false
				}
			}
			if live != nil {
				live(rs[k:])
			}
		}
	}
}
