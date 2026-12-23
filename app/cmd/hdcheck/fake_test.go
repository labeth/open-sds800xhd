// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/render"
	"github.com/labeth/open-dso-core/sample"
	coreui "github.com/labeth/open-dso-core/uimodel/panel"
	"github.com/labeth/open-sds800xhd/app/internal/mmio"
	"github.com/labeth/open-sds800xhd/app/internal/mmio/mmiotest"
)

// How the simulated FPGA takes 804 columns.
const (
	doesSqueeze = iota
	doesCut
	doesNothing
)

// How the simulated PL compresses a long record.
const (
	picks = iota
	keepsExtremes
	filters
	silent // it picks, from a record without noise
	off
)

// fakeScope is a scope without hardware: a square wave on channel 1, a
// waveform plane that obeys the registers the program writes (in one of
// several ways, for nobody here knows the real one), and a panel fed by
// the test.
type fakeScope struct {
	bus    *mmiotest.Bus // MAP
	acq    *mmiotest.Bus
	regs   *registers
	events chan hal.InputEvent
	touch  chan touchReport
	noPad  bool
	held   chan time.Duration // what HoldTouch was asked for

	x, y      int // where the plane really is
	narrow    int
	needPulse bool // the width needs the display update
	leaks     bool // the plane shines through our picture
	blind     bool // the capture has no plane in it
	dead      bool // no signal
	badSplit  bool
	readout   int  // what the PL's compressor does: one of the below
	noRead    bool // the long record cannot be read
	badPair   bool // a bucket of the reduced picture misses its peak
	badShort  bool // a short stretch comes from elsewhere

	mu    sync.Mutex
	set   setup
	page  []byte
	shows int
	stops int
}

func newFake() *fakeScope {
	bus, acq := mmiotest.New(), mmiotest.New()
	f := &fakeScope{
		bus: bus, acq: acq, regs: newRegisters(mmio.NewPlane("acq", acq), mmio.NewPlane("map", bus)), x: 19, y: 50,
		events: make(chan hal.InputEvent, 256), touch: make(chan touchReport, 4096), held: make(chan time.Duration, 8), page: make([]byte, 1024*600*4),
	}
	f.set.VoltsDiv = 1
	return f
}

// frame is the record: 1 kHz, 0 to 3 V, rising at the trigger.
func (f *fakeScope) frame(ch int) *sample.Frame {
	const n = 4000
	q := f.set
	format := sample.CodeFormat{Bits: 12, Shift: 4, Storage: sample.U16}
	t := sample.Trace{Ch: ch, Format: format, Codes16: make([]uint16, n), Valid: n, CodesPerDiv: 480 * 16}
	per := q.VoltsDiv / (480 * 16)
	t.Scale = sample.Scale{Zero: 0x800 * 16, PerCode: per, OffsetV: q.OffsetV}
	dt := 10 * q.TdivS / n
	for i := range t.Codes16 {
		v := 0.0
		if ph := math.Mod((float64(i)-n/2)*dt*1000+1000, 1); ph < 0.5 && !f.dead {
			v = 3
		}
		code := 0x800 + (v+q.OffsetV)/q.VoltsDiv*480
		t.Codes16[i] = uint16(min(max(code, 0x80), 0xF7F)) << 4
	}
	return &sample.Frame{Traces: []sample.Trace{t}, SampleS: dt, WinPoints: n, TriggerAt: n / 2}
}

func (f *fakeScope) Info() unitInfo {
	return unitInfo{Model: "fake", Hardware: "0x30", ADC: "none", Vendor: "none", Channels: 4}
}

// Screen shows the page itself, as the app's framebuffer does.
func (f *fakeScope) Screen() ([]byte, func() error, error) {
	back := make([]byte, len(f.page))
	return back, func() error {
		f.mu.Lock()
		defer f.mu.Unlock()
		copy(f.page, back)
		f.shows++
		return nil
	}, nil
}

func (f *fakeScope) Show(c *render.Image32) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	copy(f.page, c.Pix)
	f.shows++
	return nil
}

// columns is the plane's width, from the writes in their order.
func (f *fakeScope) columns() int {
	w, next := 1000, 1000
	for _, x := range f.bus.Writes {
		switch {
		case x.Off == 4*0x0C4:
			next = int(x.V)
			if !f.needPulse {
				w = next
			}
		case x.Off == 4*0x08F && x.V == 1:
			w = next
		}
	}
	return w
}

// plane is the waveform plane's picture, transparent where empty.
func (f *fakeScope) plane() *image.RGBA {
	img := image.NewRGBA(screenRect)
	if v, _ := f.bus.Last(4 * 0x0FF); v == 1 || f.blind {
		return img
	}
	w := f.columns()
	span := float64(w)
	switch f.narrow {
	case doesCut:
		span = 1000
	case doesNothing:
		w, span = 1000, 1000
	}
	yellow := color.RGBA{250, 220, 20, 255}
	part := func(y0, rows int, from, to float64) {
		fr := f.frame(0)
		prev := -1
		for col := range w {
			at := from + (to-from)*float64(col)/span
			i := min(int(at*float64(fr.WinPoints)), fr.WinPoints-1)
			y := y0 + int(rowOf(float64(fr.Traces[0].Codes16[i]>>4)))*rows/480
			if prev < 0 {
				prev = y
			}
			for yy := min(prev, y); yy <= max(prev, y)+1; yy++ {
				img.SetRGBA(f.x+col, f.y+yy, yellow)
			}
			prev = y
		}
	}
	if z := f.set.ZoomS; z > 0 {
		top := 135
		if f.badSplit {
			top = 240
		}
		part(0, 115, 0, 1)
		h := z / (10 * f.set.TdivS) / 2
		part(top, 345, 0.5-h, 0.5+h)
		return img
	}
	part(0, 480, 0, 1)
	return img
}

func (f *fakeScope) Capture(dst *image.RGBA) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	pl := f.plane()
	for i := 0; i < len(dst.Pix); i += 4 {
		a := uint32(f.page[i+3])
		if f.leaks && pl.Pix[i+3] != 0 {
			a = 128
		}
		for c := range 3 {
			ui := uint32(f.page[i+2-c])
			v := (ui*a + uint32(pl.Pix[i+c])*(255-a)) / 255
			dst.Pix[i+c] = uint8(v) &^ 7 // the capture's RGB565
		}
		dst.Pix[i+3] = 255
	}
	return nil
}

func (f *fakeScope) Configure(s setup) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.set = s
	return nil
}

func (f *fakeScope) Acquire(context.Context) (*sample.Frame, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.set.Channels) == 0 {
		return nil, errors.New("not configured")
	}
	fr := f.frame(0)
	for _, c := range f.set.Channels[1:] {
		fr.Traces = append(fr.Traces, f.frame(c).Traces...)
	}
	return fr, nil
}

func (f *fakeScope) Stop() error                   { f.stops++; return nil }
func (f *fakeScope) Events() <-chan hal.InputEvent { return f.events }
func (f *fakeScope) Registers() *registers         { return f.regs }

func (f *fakeScope) Touch() (<-chan touchReport, error) {
	if f.noPad {
		return nil, errors.New("no panel")
	}
	return f.touch, nil
}

func (f *fakeScope) HoldTouch(d time.Duration) { f.held <- d }

// fast is a pace for the tests.
var fast = pace{answer: 5 * time.Second, touch: 400 * time.Millisecond, scene: time.Millisecond, least: 2, scenes: 2, rest: 500 * time.Millisecond, flick: tickEvery}

// The places a finger presses to choose the first or last button whatever
// their number.
var firstButton, lastButton = image.Pt(30, 560), image.Pt(1010, 560)

// tap is a finger going down and up at p.
func (f *fakeScope) tap(p image.Point) {
	f.events <- hal.InputEvent{Kind: hal.TouchEvent, TouchX: p.X, TouchY: p.Y, Down: true}
	f.events <- hal.InputEvent{Kind: hal.TouchEvent, TouchX: p.X, TouchY: p.Y}
}

// owner presses the same place again and again until the test ends.
func (f *fakeScope) owner(t *testing.T, p image.Point) {
	t.Helper()
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-done:
				return
			case <-time.After(20 * time.Millisecond):
				if len(f.events) < 10 {
					f.tap(p)
				}
			}
		}
	})
	t.Cleanup(func() { close(done); wg.Wait() })
}

// runChecks runs the named checks on f and returns the report.
func runChecks(t *testing.T, f *fakeScope, auto bool, only string) *report {
	t.Helper()
	set, err := onlySet(only)
	if err != nil {
		t.Fatal(err)
	}
	rep := newReport("test")
	r := newRunner(t.Context(), f, rep, fast, auto, func() {}, nil)
	r.run(set)
	checkWrites(t, f)
	if t.Failed() {
		t.Log(rep.text())
	}
	return rep
}

// one is the only result with that id.
func one(t *testing.T, rep *report, id string) *result {
	t.Helper()
	for i := range rep.Results {
		if rep.Results[i].ID == id {
			return &rep.Results[i]
		}
	}
	t.Fatalf("no result %s", id)
	return nil
}

func want(t *testing.T, rep *report, id, verdict string) *result {
	t.Helper()
	r := one(t, rep, id)
	if r.Verdict != verdict {
		t.Errorf("%s is %s, want %s\n%s", id, r.Verdict, verdict, rep.text())
	}
	return r
}

// value is a number of a result by the start of its name.
func value(t *testing.T, r *result, name string) float64 {
	t.Helper()
	for _, n := range r.Numbers {
		if strings.HasPrefix(n.Name, name) {
			return n.Value
		}
	}
	t.Fatalf("%s has no number %q", r.ID, name)
	return 0
}

// checkWrites holds every write against the documented table and the end
// state against the start-up layout.
func checkWrites(t *testing.T, f *fakeScope) {
	t.Helper()
	for _, w := range f.acq.Writes {
		if w != (mmiotest.Write{Off: 4 * 0x089, V: 0}) {
			t.Errorf("ACQ write %#x = %d is not in the table", w.Off/4, w.V)
		}
	}
	if len(f.acq.Writes) == 0 {
		t.Error("the acquisition's zoom is not switched off")
	}
	allowed := map[mmiotest.Write]bool{}
	for _, l := range [][]regWrite{writeNarrow, writeWide, writeLatch, writeBlank, writeShow, writeRestore} {
		for _, w := range l {
			allowed[mmiotest.Write{Off: uint32(4 * w.Idx), V: uint32(w.Val)}] = true
		}
	}
	for _, w := range f.bus.Writes {
		if !allowed[w] {
			t.Errorf("write %#x = %d is not in the table", w.Off/4, w.V)
		}
	}
	end := map[int]uint16{}
	for _, w := range writeRestore {
		if w.Idx < idxACQ {
			end[w.Idx] = w.Val
		}
	}
	for idx, v := range end {
		if got, ok := f.bus.Last(uint32(4 * idx)); !ok || got != uint32(v) {
			t.Errorf("MAP 0x%03X ends at %d, want %d", idx, got, v)
		}
	}
	for _, w := range f.bus.Writes {
		if _, ok := end[int(w.Off/4)]; !ok {
			t.Errorf("MAP 0x%03X is written and never restored", w.Off/4)
		}
	}
}

// key is the front panel key that answers with option i.
func key(i int) hal.InputEvent {
	return hal.InputEvent{Kind: hal.KeyEvent, Key: []string{coreui.KeyRunStop, coreui.KeySingle, coreui.KeyMenu}[i], Down: true}
}

// fakeSamples is the long record: noise of some codes, one sample in 97
// standing out alone.
func (f *fakeScope) fakeSamples() []uint16 {
	x := make([]uint16, 40_000)
	v := uint32(7)
	for i := range x {
		v = v*1664525 + 1013904223
		x[i] = 0x8000 + uint16(v>>27)<<4
		if i%97 == 0 {
			x[i] = 0xC000
		}
		if f.readout == silent {
			x[i] = 0x8000
		}
	}
	return x
}

func (f *fakeScope) Window(q hal.ScreenRequest) (hal.Window, error) {
	w := hal.Window{StartSample: -20_000, Span: 40_000}
	if q.Envelope {
		w.Points, w.Want = 400, sample.PeakPairs
	}
	return w, nil
}

// Read delivers the long record, full rate, reduced, or as the PL's
// compressor does it, whose first value is the record's third sample.
func (f *fakeScope) Read(_ context.Context, w hal.Window, dst *sample.Frame, yield func()) error {
	if f.noRead {
		return errors.New("timed out")
	}
	yield()
	x := f.fakeSamples()[w.StartSample+20_000:][:w.Span]
	*dst = sample.Frame{Content: sample.RawFullRate, SampleS: 1e-9, CaptureS: 1e-9}
	if w.Span < 20_000 && f.badShort {
		x[0]++
	}
	if w.Want == sample.PeakPairs {
		n := (len(x) + w.Points - 1) / w.Points
		dst.Content, dst.SampleS = sample.PeakPairs, float64(n)/2*1e-9
		var c []uint16
		for in := range slices.Chunk(x, n) {
			a, b := slices.Min(in), slices.Max(in)
			if slices.Index(in, b) < slices.Index(in, a) {
				a, b = b, a
			}
			c = append(c, a, b)
		}
		if f.badPair {
			c[7]--
		}
		x = c
	}
	if w.Want == 0 && f.readout != off {
		dst.SampleS, dst.Content = 2e-9, sample.RawDecimated
		var c []uint16
		for i := 2; i+4 <= len(x); i += 4 {
			switch f.readout {
			case picks, silent:
				c = append(c, x[i], x[i+2])
			case keepsExtremes:
				c = append(c, slices.Max(x[i:i+4]), slices.Min(x[i:i+4]))
			case filters:
				c = append(c, x[i]/2+x[i+1]/2, x[i+2]/2+x[i+3]/2)
			}
		}
		x = c
	}
	dst.Traces = []sample.Trace{{Codes16: x, Valid: len(x)}}
	return nil
}
