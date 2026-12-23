// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/render/hdtracebench"
	"github.com/labeth/open-sds800xhd/app/internal/mapengine"
	"github.com/labeth/open-sds800xhd/app/internal/mmio"
	"github.com/labeth/open-sds800xhd/app/internal/mmio/mmiotest"
)

// The scope as the design hopes: every check that needs nobody passes and
// nothing is asked.
// TRLC-LINKS: REQ-HD-020
func TestAutomaticRunOnTheHopedForScope(t *testing.T) {
	f := newFake()
	rep := runChecks(t, f, true, "")
	for _, id := range []string{"U1", "U2", "U3", "Z"} {
		want(t, rep, id, passed)
	}
	for _, id := range []string{"U4", "U5", "U7", "U8", "U9"} {
		want(t, rep, id, skipped)
	}
	if rep.Board.NarrowPlane != "yes" || !rep.Restored {
		t.Errorf("NarrowPlane %q, restored %v", rep.Board.NarrowPlane, rep.Restored)
	}
	r := one(t, rep, "U1")
	if x, y := value(t, r, "plane: first column"), value(t, r, "plane: first row"); x != 19 || !within(y, 50, 1) {
		t.Errorf("plane at %v, %v", x, y)
	}
	if hz := value(t, r, "signal"); !within(hz, 1000, 2) {
		t.Errorf("signal %v Hz", hz)
	}
	u2 := one(t, rep, "U2")
	if w := value(t, u2, "columns with 0x0C4 alone"); !within(w, 804, 1) {
		t.Errorf("narrow width %v", w)
	}
	if len(rep.pics) < 4 {
		t.Errorf("%d pictures", len(rep.pics))
	}
	if f.stops == 0 {
		t.Error("the acquisition was not stopped")
	}
}

// TRLC-LINKS: REQ-HD-020
func TestPlaneSomewhereElse(t *testing.T) {
	for _, at := range []image.Point{{12, 50}, {19, 56}, {22, 47}} {
		f := newFake()
		f.x, f.y = at.X, at.Y
		r := want(t, runChecks(t, f, true, "U1"), "U1", failed)
		if x, y := value(t, r, "plane: first column"), value(t, r, "plane: first row"); x != float64(at.X) || !within(y, float64(at.Y), 1) {
			t.Errorf("measured %v, %v; it is at %v", x, y, at)
		}
	}
}

// TRLC-LINKS: REQ-HD-020
func TestNarrowPlane(t *testing.T) {
	for _, c := range []struct {
		name    string
		mode    int
		pulse   bool
		verdict string
		fact    string
		note    string
	}{
		{"squeezed at once", doesSqueeze, false, passed, "yes", "0x0C4 alone, on a new record: " + squeezed},
		{"squeezed after the pulse", doesSqueeze, true, passed, "yes", "0x08F, on a new record: " + squeezed},
		{"cut", doesCut, false, failed, "no", cut},
		{"ignored", doesNothing, false, failed, "no", unchanged},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFake()
			f.narrow, f.needPulse = c.mode, c.pulse
			rep := runChecks(t, f, true, "U2")
			r := want(t, rep, "U2", c.verdict)
			if rep.Board.NarrowPlane != c.fact {
				t.Errorf("NarrowPlane %q, want %q", rep.Board.NarrowPlane, c.fact)
			}
			if !strings.Contains(strings.Join(r.Notes, "\n"), c.note) {
				t.Errorf("no note %q in %q", c.note, r.Notes)
			}
			if f.columns() != 1000 {
				t.Errorf("left at %d columns", f.columns())
			}
		})
	}
}

// TRLC-LINKS: REQ-HD-020
func TestCoverAndSplitFailures(t *testing.T) {
	f := newFake()
	f.leaks = true
	if r := want(t, runChecks(t, f, true, "U3"), "U3", failed); value(t, r, "pixels of the blue field") == 0 {
		t.Error("no pixel counted")
	}
	f = newFake()
	f.badSplit = true
	want(t, runChecks(t, f, true, "Z"), "Z", failed)
}

// A capture without the plane decides nothing by itself: the owner does.
// TRLC-LINKS: REQ-HD-020
func TestBlindCaptureNeedsTheOwner(t *testing.T) {
	f := newFake()
	f.blind = true
	rep := runChecks(t, f, true, "U1,U2,U3,Z")
	for _, id := range []string{"U1", "U2", "U3", "Z"} {
		want(t, rep, id, open)
	}
	if rep.Board.NarrowPlane != unknown {
		t.Errorf("NarrowPlane %q", rep.Board.NarrowPlane)
	}
	f = newFake()
	f.blind = true
	f.owner(t, firstButton) // "Ready", then "Yes"
	rep = runChecks(t, f, false, "U1,U2,U3,Z")
	for _, id := range []string{"U1", "U2", "U3", "Z"} {
		want(t, rep, id, passed)
	}
	if a := one(t, rep, "U2").Answers; len(a) != 3 || !strings.HasSuffix(a[2], "A clean change") {
		t.Errorf("answers %q", a)
	}
}

// The owner and the measurement disagree: nothing is settled.
// TRLC-LINKS: REQ-HD-020
func TestDisagreement(t *testing.T) {
	var r result
	yes, no := true, false
	if f := settle(&r, &yes, &no); f != unknown || r.Verdict != open {
		t.Errorf("fact %s, verdict %s", f, r.Verdict)
	}
	if f := settle(&r, nil, &no); f != "no" || r.Verdict != failed {
		t.Errorf("fact %s, verdict %s", f, r.Verdict)
	}
}

// TRLC-LINKS: REQ-HD-020
func TestNoSignal(t *testing.T) {
	f := newFake()
	f.dead = true
	rep := runChecks(t, f, true, "U1,U2")
	want(t, rep, "U1", open)
	want(t, rep, "U2", open)
}

// U10 gives the readout's times and says what the PL's compressor does to
// a pulse one sample wide, or that the record does not tell.
// TRLC-LINKS: REQ-HD-020
func TestReadoutCheck(t *testing.T) {
	for _, c := range []struct {
		name    string
		readout int
		noRead  bool
		verdict string
		finding string
		kept    float64 // % of the lone samples, about; -1: not stated
	}{
		{"picks", picks, false, measured, compressorPicks, 50},
		{"extremes", keepsExtremes, false, measured, compressorExtremes, 100},
		{"filters", filters, false, open, compressorUnknown, 0},
		{"no noise", silent, false, open, compressorUnknown, -1},
		{"compressor off", off, false, open, compressorUnknown, -1},
		{"no read", picks, true, open, "not known", -1},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFake()
			f.readout, f.noRead = c.readout, c.noRead
			r := want(t, runChecks(t, f, true, readoutID), readoutID, c.verdict)
			if !strings.Contains(r.Finding, c.finding) {
				t.Errorf("finding %q", r.Finding)
			}
			if c.noRead {
				return
			}
			for _, n := range []string{"a MB of the record, raw", "a MB of the record, reduced", "a live picture"} {
				if value(t, r, n) <= 0 {
					t.Errorf("no figure for %q", n)
				}
			}
			if c.kept >= 0 {
				if v := value(t, r, "of them in the compressed"); !within(v, c.kept, 5) {
					t.Errorf("%g %% of the lone samples kept, want about %g", v, c.kept)
				}
			}
			if f.set.Depth != deepDepth || len(f.set.Channels) != 1 {
				t.Errorf("the record asked for is %+v", f.set)
			}
		})
	}
}

// U10 says that the reduced readout is right only where the picture and a
// short stretch are the record's own and the record is known to be whole.
// TRLC-LINKS: REQ-HD-020
func TestReducedReadoutFact(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(*fakeScope)
		want string
	}{
		{"right", func(*fakeScope) {}, "yes"},
		{"a bucket misses its peak", func(f *fakeScope) { f.badPair = true }, "no"},
		{"a stretch from elsewhere", func(f *fakeScope) { f.badShort = true }, "no"},
		{"the compressor not told", func(f *fakeScope) { f.readout = off }, unknown},
		{"no read", func(f *fakeScope) { f.noRead = true }, unknown},
	} {
		f := newFake()
		c.set(f)
		if got := runChecks(t, f, true, readoutID).Board.ReducedReadout; got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// U6 draws with the acquisition stopped and running, on the display's own
// path; a short run gives figures and no verdict.
// TRLC-LINKS: REQ-HD-020
func TestSoftwareTraces(t *testing.T) {
	f := newFake()
	rep := runChecks(t, f, true, tracesID)
	r := want(t, rep, tracesID, open)
	for _, run := range []string{"stopped", "acquiring"} {
		if value(t, r, run+", 1000 columns, 5 k: pictures") <= 0 {
			t.Errorf("nothing measured with the acquisition %s", run)
		}
	}
	if value(t, r, "channels") != 4 || value(t, r, "records read") <= 0 {
		t.Errorf("no records beside the drawing\n%s", rep.text())
	}
	if rep.Board.FastTraces != unknown || f.shows < 8 {
		t.Errorf("fact %s after %d pictures", rep.Board.FastTraces, f.shows)
	}
}

// Both runs must be fast enough, on four channels, for the fact to be yes.
// TRLC-LINKS: REQ-HD-020
func TestSoftwareTracesVerdict(t *testing.T) {
	quick := []hdtracebench.Times{{Picture: 15 * time.Millisecond, Worst: 30 * time.Millisecond}}
	slow := []hdtracebench.Times{{Picture: 25 * time.Millisecond, Worst: 30 * time.Millisecond}}
	jerky := []hdtracebench.Times{{Picture: 15 * time.Millisecond, Worst: 50 * time.Millisecond}}
	for _, c := range []struct {
		name          string
		m             traceRuns
		fact, verdict string
	}{
		{"both", traceRuns{still: quick, running: quick, records: 9, channels: 4}, "yes", passed},
		{"two channels", traceRuns{still: quick, running: quick, records: 9, channels: 2}, unknown, measured},
		{"slow beside the acquisition", traceRuns{still: quick, running: slow, records: 9, channels: 4}, "no", failed},
		{"jerky beside the acquisition", traceRuns{still: quick, running: jerky, records: 9, channels: 4}, "no", failed},
		{"slow alone", traceRuns{still: slow, running: slow, channels: 4}, "no", failed},
		{"no records", traceRuns{still: quick, running: quick, channels: 4}, unknown, open},
		{"short", traceRuns{still: quick, running: quick, records: 9, channels: 4, short: true}, unknown, open},
		{"stopped halfway", traceRuns{still: quick, records: 9, channels: 4}, unknown, open},
	} {
		c.m.scenes = 1
		var r result
		if fact := judgeTraces(&r, c.m); fact != c.fact || r.Verdict != c.verdict {
			t.Errorf("%s: fact %s, verdict %s, want %s, %s", c.name, fact, r.Verdict, c.fact, c.verdict)
		}
	}
}

// strokes feeds reports 10 ms apart from the program's time on.
func (f *fakeScope) strokes(n int, at func(i int) []contact) {
	t0 := time.Now()
	for i := range n {
		f.touch <- touchReport{T: t0.Add(time.Duration(i-n) * 10 * time.Millisecond), Protocol: protoB, Contacts: at(i)}
	}
}

func fingers(n int) []contact {
	var cs []contact
	for i := range n {
		cs = append(cs, contact{Slot: i, ID: i, X: 60 + 90*i, Y: 300})
	}
	return cs
}

// touchCase is what the panel and the owner do in U4.
type touchCase struct {
	name           string
	most, jitter   int
	swap           bool // two crossing fingers change numbers
	renumber       bool // a finger that lifts moves the others down
	stuck          bool // the last finger's end never comes
	together       bool // the owner lifts all three at once
	still          bool // the queue does not overflow
	unread         bool // the driver does not say what is down
	verdict, blame string
}

// TRLC-LINKS: REQ-HD-020, REQ-HD-019
func TestTouchCheck(t *testing.T) {
	for _, c := range []touchCase{
		{name: "good panel", most: 10, jitter: 1, verdict: passed, blame: "until it lifts"},
		{name: "two contacts only", most: 2, jitter: 1, verdict: failed, blame: "3 contacts"},
		{name: "restless", most: 10, jitter: 9, verdict: failed, blame: "a rest"},
		{name: "numbers exchanged", most: 10, jitter: 1, swap: true, verdict: failed, blame: "cross"},
		{name: "numbers move down", most: 10, jitter: 1, renumber: true, verdict: failed, blame: "until its finger lifts"},
		{name: "an end is missing", most: 10, jitter: 1, stuck: true, verdict: failed, blame: "an end for every finger"},
		{name: "all lift together", most: 10, jitter: 1, together: true, verdict: open},
		{name: "nothing lost", most: 10, jitter: 1, still: true, verdict: open},
		{name: "state not told", most: 10, jitter: 1, unread: true, verdict: failed, blame: "read again"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFake()
			rep := newReport("test")
			r := newRunner(t.Context(), f, rep, fast, false, func() {}, nil)
			res := result{ID: "U4", Verdict: open}
			opened := watchPages(r)
			done := make(chan struct{})
			go func() {
				defer close(done)
				r.checkTouch(&res)
			}()
			f.useTouch(t, c, opened)
			select {
			case <-done:
			case <-time.After(60 * time.Second):
				t.Fatal("the check does not end")
			}
			rep.Results = append(rep.Results, res)
			want(t, rep, "U4", c.verdict)
			if !strings.Contains(res.Finding, c.blame) {
				t.Errorf("finding %q does not say %q", res.Finding, c.blame)
			}
			if got := value(t, &res, "contacts at once"); got != float64(c.most) {
				t.Errorf("%v contacts", got)
			}
			if hz := value(t, &res, "reports per second, one"); !within(hz, 100, 1) {
				t.Errorf("%v reports a second", hz)
			}
			for name, bad := range map[string]bool{"lifting: numbers changed": c.renumber, "lifting: contacts that never": c.stuck} {
				if got := value(t, &res, name); (got > 0) != bad {
					t.Errorf("%s: %v", name, got)
				}
			}
		})
	}
}

// useTouch does U4's six exercises and answers its questions.
func (f *fakeScope) useTouch(t *testing.T, c touchCase, opened <-chan struct{}) {
	t.Helper()
	page := func(rs ...[]contact) {
		next(t, opened)
		f.strokes(len(rs), func(i int) []contact { return rs[i] })
	}
	stage := func(n int, at func(i int) []contact) {
		var rs [][]contact
		for i := range n {
			rs = append(rs, at(i))
		}
		page(rs...)
	}
	stage(30, func(int) []contact { return fingers(c.most) })
	page(nil) // lift all
	stage(30, func(i int) []contact { return []contact{{ID: 1, X: 100 + 10*i, Y: 200}} })
	stage(30, func(i int) []contact { return []contact{{ID: 1, X: 300 + i%2*c.jitter, Y: 200}} })
	stage(30, func(i int) []contact {
		a, b := contact{ID: 1, X: 100, Y: 200}, contact{ID: 2, X: 400, Y: 200}
		if c.swap && i >= 15 {
			a.X, b.X = b.X, a.X
		}
		return []contact{a, b}
	})
	next(t, opened) // did they keep their numbers?
	f.tap(firstButton)
	three := fingers(3)
	two := three[1:]
	if c.renumber {
		two = slices.Clone(two)
		for i := range two {
			two[i].ID, two[i].Slot = i, i
		}
	}
	lift := [][]contact{three, three, two, two, nil}
	if c.together {
		lift = [][]contact{three, three, nil}
	}
	if c.stuck {
		lift[len(lift)-1] = two[1:]
	}
	page(lift...)
	if c.stuck {
		next(t, opened) // lift all: it waits in vain
	}
	next(t, opened) // lost reports
	for len(f.held) == 0 && t.Context().Err() == nil {
		f.touch <- touchReport{T: time.Now(), Protocol: protoB, Contacts: three}
		time.Sleep(5 * time.Millisecond)
	}
	now := touchReport{T: time.Now(), Protocol: protoB, Contacts: three[1:], Dropped: !c.still, Unread: c.unread}
	if c.unread {
		now.Contacts = nil
	}
	f.touch <- now
	f.touch <- touchReport{T: time.Now(), Protocol: protoB}
	if !c.still {
		next(t, opened) // the right marks?
		f.tap(firstButton)
	}
}

// watchPages reports every page of r that takes answers.
func watchPages(r *runner) <-chan struct{} {
	ch := make(chan struct{}, 1000)
	r.opened = func() { ch <- struct{}{} }
	return ch
}

// next waits for the next page.
func next(t *testing.T, opened <-chan struct{}) {
	t.Helper()
	select {
	case <-opened:
	case <-time.After(30 * time.Second):
		t.Fatal("no page")
	}
}

// TRLC-LINKS: REQ-HD-020
func TestDragCheck(t *testing.T) {
	f := newFake()
	r := newRunner(t.Context(), f, newReport("test"), fast, false, func() {}, nil)
	r.set = setup{Channels: []int{0}, VoltsDiv: 1, TdivS: signalTdiv}
	res := result{ID: "U7"}
	opened := watchPages(r)
	done := make(chan struct{})
	go func() { defer close(done); r.checkDrag(&res) }()
	next(t, opened)
	for i := range 40 {
		f.touch <- touchReport{T: time.Now().Add(-20 * time.Millisecond), Contacts: []contact{{ID: 1, X: 100 + 10*i, Y: 300}}}
		time.Sleep(15 * time.Millisecond)
	}
	next(t, opened)
	f.events <- key(0)
	<-done
	if res.Verdict != measured {
		t.Fatalf("%+v", res)
	}
	if d := value(t, &res, "finger to picture, median"); d < 20 || d > 500 {
		t.Errorf("%v ms", d)
	}
}

// TRLC-LINKS: REQ-HD-020
func TestRestCheck(t *testing.T) {
	f := newFake()
	r := newRunner(t.Context(), f, newReport("test"), fast, false, func() {}, nil)
	res := result{ID: "U8"}
	opened := watchPages(r)
	done := make(chan struct{})
	go func() { defer close(done); r.checkRest(&res) }()
	next(t, opened)
	f.strokes(100, func(i int) []contact {
		var cs []contact
		if i > 10 && i < 90 {
			cs = append(cs, contact{ID: 1, X: 500, Y: 500}) // rests 0.8 s
		}
		if i > 20 && i < 30 {
			cs = append(cs, contact{ID: 2, X: 100 + 3*i, Y: 500}) // slides 27 px
		}
		if i > 40 && i < 43 {
			cs = append(cs, contact{ID: 3, X: 100, Y: 100})
		}
		return cs
	})
	<-done
	for name, n := range map[string]float64{"contacts": 3, "contacts that moved": 1, "contacts longer": 1, "short": 1, "times with three": 0} {
		if got := value(t, &res, name); got != n {
			t.Errorf("%s: %v, want %v", name, got, n)
		}
	}
	f.noPad = true
	res = result{}
	r.checkRest(&res)
	if res.Finding != "Not measured." {
		t.Errorf("without a panel: %q", res.Finding)
	}
}

// TRLC-LINKS: REQ-HD-020
func TestTextCheck(t *testing.T) {
	f := newFake()
	r := newRunner(t.Context(), f, newReport("test"), fast, false, func() {}, nil)
	opened := watchPages(r)
	answer := func(run func(*result), keys ...int) result {
		res := result{ID: "U5"}
		done := make(chan struct{})
		go func() { defer close(done); run(&res) }()
		for _, k := range keys {
			next(t, opened)
			f.events <- key(k)
		}
		<-done
		return res
	}
	// All five lines read; 135 + 1 mm; the height taken as it is, measured.
	res := answer(r.checkText, 0, 0, 0, 0, 0, 1, 2, 2, 0)
	if res.Verdict != passed || value(t, &res, "smallest capitals") != 10 {
		t.Errorf("%+v", res)
	}
	if v := value(t, &res, "pixels per millimetre across"); !within(v, 900.0/136, 0.001) {
		t.Errorf("across %v", v)
	}
	// The third line is too small; the rulers are not measured.
	res = answer(r.checkText, 0, 0, 1, 2, 1, 2, 1)
	if res.Verdict != failed || value(t, &res, "smallest capitals") != 16 {
		t.Errorf("%+v", res)
	}
	r.answer = 50 * time.Millisecond
	res = answer(r.checkText)
	if res.Verdict != open {
		t.Errorf("without an answer: %+v", res)
	}
}

// TRLC-LINKS: REQ-HD-020
func TestHintCheck(t *testing.T) {
	f := newFake()
	p := fast
	r := newRunner(t.Context(), f, newReport("test"), p, false, func() {}, nil)
	res := result{ID: "U9"}
	opened := watchPages(r)
	done := make(chan struct{})
	go func() { defer close(done); r.checkHints(&res) }()
	next(t, opened)
	f.events <- key(0) // Start
	next(t, opened)
	f.tap(image.Pt(500, 300))
	f.tap(image.Pt(100, 560)) // the cell
	next(t, opened)
	f.tap(image.Pt(1000, 20)) // a tap on Undo is not it
	f.events <- hal.InputEvent{Kind: hal.TouchEvent, TouchX: 1000, TouchY: 20, Down: true}
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the check does not end")
	}
	if res.Verdict != passed || value(t, &res, "touches before the channel") != 1 || value(t, &res, "touches before the list") != 1 {
		t.Errorf("%+v", res)
	}
}

// Stopped in the middle, the rest is skipped and the registers are back.
// TRLC-LINKS: REQ-HD-020
func TestStoppedInTheMiddle(t *testing.T) {
	f := newFake()
	ctx, cancel := context.WithCancel(t.Context())
	rep := newReport("test")
	r := newRunner(ctx, f, rep, fast, true, func() {}, func(rep *report) {
		if len(rep.Results) == 1 {
			cancel()
		}
	})
	r.run(nil)
	want(t, rep, "U1", passed)
	want(t, rep, "U2", skipped)
	checkWrites(t, f)
}

// A panic in a check still puts the registers back.
// TRLC-LINKS: REQ-HD-020
func TestPanicRestores(t *testing.T) {
	f := newFake()
	rep := newReport("test")
	r := newRunner(t.Context(), f, rep, fast, true, func() {}, func(*report) { panic("full") })
	r.regs.do("test", writeNarrow, writeBlank)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("no panic")
			}
		}()
		r.run(nil)
	}()
	checkWrites(t, f)
}

// The restoring writes are the app's own, in its order.
// TRLC-LINKS: REQ-HD-020
func TestRestoreIsTheAppsLayout(t *testing.T) {
	ours, app := mmiotest.New(), mmiotest.New()
	newRegisters(mmio.NewPlane("acq", mmiotest.New()), mmio.NewPlane("map", ours)).do("test", writeRestore)
	e := mapengine.New(mmio.NewPlane("map", app), mmio.NewPlane("acq", mmiotest.New()), 4)
	e.ZoomSplit(false)
	e.PixelMapping()
	e.ShowWaveforms(true)
	if !slices.Equal(ours.Writes, app.Writes) {
		t.Errorf("ours %v\napp  %v", ours.Writes, app.Writes)
	}
}

// TRLC-LINKS: REQ-HD-020
func TestReportFile(t *testing.T) {
	f := newFake()
	rep := runChecks(t, f, true, "U1,U2")
	rep.End = "complete"
	z, err := rep.zip(true)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, e := range zr.File {
		r, err := e.Open()
		if err != nil {
			t.Fatal(err)
		}
		var b bytes.Buffer
		if _, err := b.ReadFrom(r); err != nil {
			t.Fatal(err)
		}
		files[e.Name] = b.Bytes()
	}
	if !strings.Contains(string(files["result.txt"]), "U2  PASS") || !strings.Contains(string(files["result.txt"]), "Cannot be checked safely") {
		t.Errorf("result.txt:\n%s", files["result.txt"])
	}
	var back report
	if err := json.Unmarshal(files["result.json"], &back); err != nil {
		t.Fatal(err)
	}
	if len(back.Results) != 2 || back.Board.NarrowPlane != "yes" || len(back.Writes) == 0 || back.Writes[0].Source == "" || len(back.NotSafe) != len(notSafe) {
		t.Errorf("result.json: %+v", back)
	}
	for _, c := range back.Results {
		for _, n := range c.Pictures {
			if !bytes.HasPrefix(files[n], []byte("\x89PNG")) {
				t.Errorf("no picture %s", n)
			}
		}
	}
	if small, err := rep.zip(false); err != nil || len(small) > 100_000 {
		t.Errorf("without pictures %d bytes, %v", len(small), err)
	}
}
