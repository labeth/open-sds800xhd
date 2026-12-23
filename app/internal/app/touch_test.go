// ENGMODEL-OWNER-UNIT: FU-HD-APP
package app

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/hal/simboard"
	"github.com/labeth/open-dso-core/render"
	"github.com/labeth/open-dso-core/sample"
	"github.com/labeth/open-dso-core/scopeapp"
	"github.com/labeth/open-dso-core/simdemo"
	"github.com/labeth/open-dso-core/uimodel/gesture"
	coreui "github.com/labeth/open-dso-core/uimodel/panel"
	"github.com/labeth/open-dso-core/uimodel/touchui"
	"github.com/labeth/open-sds800xhd/app/internal/platform"
	"github.com/labeth/open-sds800xhd/app/internal/scopeboard"
)

// The switch is off unless it is exactly "1", and off the app's options have
// nothing of the touch layout: the core's own display and touch events.
// TRLC-LINKS: REQ-HD-018
func TestTouchLayoutIsOff(t *testing.T) {
	for v, want := range map[string]bool{"": false, "0": false, "true": false, "11": false, "1": true} {
		t.Setenv(touchSwitch, v)
		if touchAsked() != want {
			t.Errorf("%s=%q: %v", touchSwitch, v, !want)
		}
	}
	b, log := scopeboard.New(&platform.Log{}), &platform.Log{}
	o := options(b, log, "0")
	if o.Display.Open != nil || o.Started != nil {
		t.Error("the options without the switch have a touch layout")
	}
	touchOptions(&o, b, log, nil)
	if o.Display.Open == nil || o.Started == nil {
		t.Error("the options with the switch have none")
	}
}

// screenFake keeps the pictures.
type screenFake struct {
	img    *render.Image32
	at     touchui.Frame
	shown  int
	blanks int
	again  int // how many times Show asks for one more
}

// TRLC-LINKS: REQ-HD-018
func newScreenFake() *screenFake {
	return &screenFake{img: render.NewImage32(&render.Metrics1024x600, hal.ARGB8888)}
}

// TRLC-LINKS: REQ-HD-018
func (s *screenFake) Begin(f *touchui.Frame) *render.Image32 {
	s.at = *f
	s.img.SetUnder(image.Rectangle{})
	if f.Traces == touchui.ByFPGA {
		s.img.SetUnder(f.Plot)
	}
	return s.img
}

// TRLC-LINKS: REQ-HD-018
func (s *screenFake) Show(*touchui.Frame) (bool, error) {
	s.shown++
	if s.again > 0 {
		s.again--
		return true, nil
	}
	return false, nil
}

// TRLC-LINKS: REQ-HD-018
func (s *screenFake) Blank() { s.blanks++ }

// modelFake is a UI model with two channels on.
type modelFake struct {
	screen coreui.Screen
	seen   []uint64
	skin   bool // of its own colours
}

// TRLC-LINKS: REQ-HD-018
func (m *modelFake) OnFrame(f *sample.Frame) { m.seen = append(m.seen, f.Seq) }

// TRLC-LINKS: REQ-HD-018
func (m *modelFake) Screen() coreui.Screen { return m.screen }

// TRLC-LINKS: REQ-HD-018
func (m *modelFake) HDView(v *touchui.View, u *coreui.HDState) {
	v.Reset()
	v.State = touchui.State{Drawer: u.Drawer != "", Focus: u.Focus, Panned: u.Panned, On: [4]bool{true, true}, OwnColours: m.skin, Board: u.Board}
	v.Window = [2]float64{0, 1}
}

type frameFake struct{ f *sample.Frame }

// TRLC-LINKS: REQ-HD-018
func (f *frameFake) WithFrame(fn func(*sample.Frame)) { fn(f.f) }

// fingersFake is a queue of contacts.
type fingersFake struct {
	q     []gesture.Contact
	reset bool
}

// TRLC-LINKS: REQ-HD-018
func (f *fingersFake) Wake() <-chan struct{} { return nil }

// TRLC-LINKS: REQ-HD-018
func (f *fingersFake) Take(dst []gesture.Contact) (int, bool) {
	n, r := copy(dst, f.q), f.reset
	f.q, f.reset = f.q[n:], false
	return n, r
}

// loop is a touchGUI over fakes with a clock of its own.
type loop struct {
	g      *touchGUI
	ui     *modelFake
	scr    *screenFake
	frames *frameFake
	in     *fingersFake
	now    time.Time
	lights []float64
	landed int
}

// TRLC-LINKS: REQ-HD-018
func newLoop(facts touchui.Board, plane bool) *loop {
	l := &loop{ui: &modelFake{}, scr: newScreenFake(), frames: &frameFake{}, in: &fingersFake{}, now: time.Now()}
	l.g = newTouchGUI(l.ui, l.scr, facts, plane, func(string, ...any) {})
	l.g.light = func(v float64) error { l.lights = append(l.lights, v); return nil }
	l.g.touched = func() { l.landed++ }
	l.pass(0)
	return l
}

// pass lets d go by in the loop's own steps.
// TRLC-LINKS: REQ-HD-018
func (l *loop) pass(d time.Duration) {
	for end := l.now.Add(d); ; l.now = l.now.Add(touchTick) {
		l.g.input(l.in)
		l.g.tick(l.in, l.now)
		l.g.step(l.frames, l.now)
		if !l.now.Before(end) {
			return
		}
	}
}

// TRLC-LINKS: REQ-HD-018
func (l *loop) contact(x, y int, down, began bool) {
	l.in.q = append(l.in.q, gesture.Contact{At: image.Pt(x, y), Down: down, Began: began, T: l.now})
}

// TRLC-LINKS: REQ-HD-018
func (l *loop) tap(at image.Point) {
	l.contact(at.X, at.Y, true, true)
	l.pass(50 * time.Millisecond)
	l.contact(at.X, at.Y, false, false)
	l.pass(100 * time.Millisecond)
}

// TRLC-LINKS: REQ-HD-018
func centre(r image.Rectangle) image.Point { return r.Min.Add(r.Size().Div(2)) }

// Taps change the layout through the contacts, the recogniser and the
// targets, and the next picture has it.
// TRLC-LINKS: REQ-HD-017, REQ-HD-018, REQ-HD-019
func TestTouchLoopTaps(t *testing.T) {
	l := newLoop(touchui.Board{}, true)
	if l.scr.shown != 1 || l.scr.at.Traces != touchui.ByFPGA || l.scr.img.Under() != l.scr.at.Plot {
		t.Fatalf("the first picture: %d, %+v", l.scr.shown, l.scr.at)
	}
	l.tap(centre(l.scr.at.Cells[0]))
	if l.scr.at.Drawer.Empty() || l.scr.at.Divisions != 8 || l.scr.at.Traces != touchui.ByFPGA {
		t.Errorf("a channel's cell: %+v", l.scr.at)
	}
	l.tap(centre(l.scr.at.Cut))
	if l.scr.at.From == 0 || l.scr.at.Traces != touchui.BySoftware || !l.scr.img.Under().Empty() {
		t.Errorf("the cut mark: %+v", l.scr.at)
	}
	l.tap(centre(l.scr.at.Cells[0]))
	if !l.scr.at.Drawer.Empty() || l.scr.at.From != 0 {
		t.Errorf("the cell again: %+v", l.scr.at)
	}
	l.tap(centre(l.scr.at.Cells[touchui.CellTools]))
	if l.scr.at.HeadCells[touchui.HeadLeave].Empty() || l.scr.at.Traces != touchui.BySoftware {
		t.Errorf("Focus: %+v", l.scr.at)
	}
	l.tap(centre(l.scr.at.HeadCells[touchui.HeadLeave]))
	if l.scr.at.Dock.Empty() || l.scr.at.Traces != touchui.ByFPGA {
		t.Errorf("Focus left: %+v", l.scr.at)
	}
	if l.landed != 5 {
		t.Errorf("%d landings told, 5 made", l.landed)
	}
	// A finger that a reset took away does nothing when it lifts.
	at := centre(l.scr.at.Cells[0])
	l.contact(at.X, at.Y, true, true)
	l.pass(50 * time.Millisecond)
	l.in.reset = true
	l.contact(at.X, at.Y, true, false)
	l.contact(at.X, at.Y, false, false)
	l.pass(100 * time.Millisecond)
	if !l.scr.at.Drawer.Empty() {
		t.Error("a tap across a reset")
	}
}

// recorder is an actor that notes what it is given.
type recorder struct {
	touchActor
	kinds []gesture.Kind
}

// TRLC-LINKS: REQ-HD-019
func (r *recorder) Gesture(ev gesture.Event) { r.kinds = append(r.kinds, ev.Kind) }

// A slow picture or a busy processor brings the contacts late, stamped before
// the loop's last step. A tap is still a tap, after a reset too, and a finger
// that rests still holds. (Found in the simulator on a loaded host: the
// recogniser's time had run ahead, and every other tap was cancelled.)
// TRLC-LINKS: REQ-HD-019
func TestTouchLoopLateContacts(t *testing.T) {
	for _, late := range []time.Duration{0, 5 * time.Millisecond, 100 * time.Millisecond, 300 * time.Millisecond, 700 * time.Millisecond} {
		for _, reset := range []bool{false, true} {
			l := newLoop(touchui.Board{}, true)
			rec := &recorder{touchActor: l.g.act}
			l.g.act = rec
			at := centre(l.scr.at.Cells[0])
			for range 3 {
				l.pass(time.Second)
				l.in.reset = reset
				say := func(down, began bool, ago time.Duration) {
					l.in.q = append(l.in.q, gesture.Contact{At: at, Down: down, Began: began, T: l.now.Add(-ago)})
				}
				say(true, true, late+80*time.Millisecond)
				say(false, false, late)
				l.pass(50 * time.Millisecond)
			}
			tap := []gesture.Kind{gesture.Press, gesture.Tap}
			if want := slices.Concat(tap, tap, tap); !slices.Equal(rec.kinds, want) {
				t.Errorf("%v late, reset %v: %v, want %v", late, reset, rec.kinds, want)
			}
			rec.kinds = nil
			l.contact(at.X, at.Y, true, true)
			l.pass(gesture.HoldAfter + 2*touchTick)
			if want := []gesture.Kind{gesture.Press, gesture.Hold}; !slices.Equal(rec.kinds, want) {
				t.Errorf("%v late, reset %v: at rest %v, want %v", late, reset, rec.kinds, want)
			}
		}
	}
}

// Without an FPGA that draws, and in a skin of its own colours, software
// draws and nothing shows through.
// TRLC-LINKS: REQ-HD-018
func TestTouchLoopSoftware(t *testing.T) {
	if l := newLoop(touchui.Board{}, false); l.scr.at.Traces != touchui.BySoftware || !l.scr.img.Under().Empty() {
		t.Errorf("no plane: %+v", l.scr.at)
	}
	l := newLoop(touchui.Board{}, true)
	l.ui.skin = true
	l.pass(touchStill)
	if l.scr.at.Traces != touchui.BySoftware {
		t.Errorf("a light skin: %+v", l.scr.at)
	}
}

// The pace: a new record or a change draws within touchPicture, nothing new
// within touchStill, and a plane that is not back yet at once.
// TRLC-LINKS: REQ-HD-018
func TestTouchLoopPace(t *testing.T) {
	l := newLoop(touchui.Board{}, true)
	l.pass(10 * touchStill)
	if n := l.scr.shown; n < 9 || n > 12 {
		t.Errorf("%d pictures in 2 s of nothing", n)
	}
	n := l.scr.shown
	for i := range 100 { // a record every 15 ms for 1.5 s
		l.frames.f = &sample.Frame{Seq: uint64(i + 1)}
		l.pass(0)
		l.now = l.now.Add(touchTick)
	}
	if got := l.scr.shown - n; got < 30 || got > 38 {
		t.Errorf("%d pictures in 1.5 s of records", got)
	}
	if !slices.IsSorted(l.ui.seen) {
		t.Error("records out of order")
	}
	l.pass(touchStill)
	n, l.scr.again = l.scr.shown, 1
	l.pass(touchStill + 3*touchPicture)
	if got := l.scr.shown - n; got < 2 {
		t.Errorf("%d pictures where the plane asked for one more", got)
	}
}

// Asleep the screen is black without its plane, and dark when it is off; the
// finger that wakes it does nothing else, and the light follows the picture.
// TRLC-LINKS: REQ-HD-018, REQ-HD-019
func TestTouchLoopSleeps(t *testing.T) {
	l := newLoop(touchui.Board{}, true)
	cell := centre(l.scr.at.Cells[0])
	l.ui.screen = coreui.ScreenSaver
	l.pass(touchStill)
	l.ui.screen = coreui.ScreenOff
	shown := l.scr.shown
	l.pass(2 * touchStill)
	if l.scr.shown != shown || l.scr.blanks != 2 || !slices.Equal(l.lights, []float64{0}) {
		t.Fatalf("off: %d pictures, %d black, lights %v", l.scr.shown-shown, l.scr.blanks, l.lights)
	}
	l.contact(cell.X, cell.Y, true, true)
	l.pass(0)
	if l.landed != 1 {
		t.Fatal("the landing is not told")
	}
	l.ui.screen = coreui.ScreenOn
	l.pass(touchPicture)
	if l.scr.shown == shown || !slices.Equal(l.lights, []float64{0, 1}) {
		t.Errorf("awake: %d pictures, lights %v", l.scr.shown-shown, l.lights)
	}
	l.contact(cell.X, cell.Y, false, false)
	l.pass(touchStill)
	if !l.scr.at.Drawer.Empty() {
		t.Error("the finger that woke the screen opened a drawer")
	}
	l.tap(cell)
	if l.scr.at.Drawer.Empty() {
		t.Error("the next tap does nothing")
	}
}

// One pass of the loop with a picture allocates nothing.
// TRLC-LINKS: REQ-HD-018
func TestTouchLoopAllocatesNothing(t *testing.T) {
	for name, plane := range map[string]bool{"plane": true, "software": false} {
		l := newLoop(touchui.Board{}, plane)
		f := &sample.Frame{Seq: 1, SampleS: 1e-9}
		for ch := range 2 {
			tr := sample.Trace{Ch: ch, Valid: 1000, Codes16: make([]uint16, 1000), Format: scopeboard.New(nil).Profile().Format}
			f.Traces = append(f.Traces, tr)
		}
		l.frames.f = f
		l.ui.seen = make([]uint64, 0, 1000)
		rest := []gesture.Contact{{At: image.Pt(400, 300), Down: true}} // a finger rests on the plot
		if n := testing.AllocsPerRun(30, func() {
			f.Seq++
			rest[0].T, l.in.q = l.now, rest
			l.now = l.now.Add(touchPicture)
			l.g.input(l.in)
			l.g.tick(l.in, l.now)
			l.g.step(l.frames, l.now)
		}); n != 0 {
			t.Errorf("%s: %v allocations a picture", name, n)
		}
		if l.g.paints < 30 {
			t.Errorf("%s: %d pictures", name, l.g.paints)
		}
	}
}

// The loop over the core's own UI model and records of a simulated scope of
// this profile, in the layouts whose plane differs. TOUCH_PICTURES names a
// folder for the pictures; where the plane shows through they are magenta.
// TRLC-LINKS: REQ-HD-017, REQ-HD-018
func TestTouchLoopOnASimulatedScope(t *testing.T) {
	profile, demo := demoFiles(t)
	d, err := simdemo.ParseDemo(demo)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	up, ended := make(chan *scopeapp.Env, 1), make(chan error, 1)
	go func() {
		ended <- simdemo.Run(ctx, profile, d, simdemo.Options{Version: "test", Started: func(_ *simboard.Board, env *scopeapp.Env) { up <- env }})
	}()
	var env *scopeapp.Env
	select {
	case env = <-up:
	case err := <-ended:
		stop()
		t.Fatalf("the demo ended before it started: %v", err)
	}
	defer func() {
		stop()
		if err := <-ended; err != nil {
			t.Errorf("the demo ended: %v", err)
		}
	}()
	scr := newScreenFake()
	g := newTouchGUI(env.UI, scr, touchui.Board{}, true, t.Logf)
	now := time.Now()
	picture := func(name string) {
		t.Helper()
		now = now.Add(touchStill)
		g.step(env.Frames, now)
		save(t, scr.img, name)
		at := scr.at
		for y := range 600 {
			for x := range 1024 {
				p := image.Pt(x, y)
				if through := scr.img.At(x, y) == render.Transparent; through != (at.Traces == touchui.ByFPGA && p.In(at.Plot)) {
					t.Fatalf("%s: %v shows the plane: %v; the plot is %v drawn by %d", name, p, through, at.Plot, at.Traces)
				}
			}
		}
	}
	for end := time.Now().Add(60 * time.Second); g.seq == 0 && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		now = now.Add(touchStill)
		g.step(env.Frames, now)
	}
	if g.seq == 0 {
		t.Fatal("no record in a minute")
	}
	st := g.act.State()
	picture("scope")
	st.Drawer, st.Page = "ch1", 1
	picture("drawer-still")
	st.Panned = true
	picture("drawer-panned")
	st.Panned, st.Drawer = false, ""
	st.Focus = true
	picture("focus")
	st.Focus = false
	if r := env.UI.SheetSet("sys.mode", 1, ""); !r.OK {
		t.Fatalf("a light skin: %s", r.Error)
	}
	picture("light")
	if scr.at.Traces != touchui.BySoftware {
		t.Error("the FPGA draws a light skin's traces")
	}
	st.Drawer = "ch1"
	picture("light-drawer")
	st.Board = touchui.Board{NarrowPlane: true}
	picture("light-drawer-squeezed")
}

// save writes a picture to the folder TOUCH_PICTURES names.
// TRLC-LINKS: REQ-HD-018
func save(t *testing.T, img *render.Image32, name string) {
	t.Helper()
	dir := os.Getenv("TOUCH_PICTURES")
	if dir == "" {
		return
	}
	out := image.NewRGBA(image.Rect(0, 0, 1024, 600))
	for y := range 600 {
		for x := range 1024 {
			c := img.At(x, y)
			if c == render.Transparent {
				c = render.RGB(120, 0, 120)
			}
			out.SetRGBA(x, y, color.RGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 255})
		}
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, out); err != nil {
		t.Error(err)
	}
	if err := f.Close(); err != nil {
		t.Error(err)
	}
}
