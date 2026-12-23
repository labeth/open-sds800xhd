// ENGMODEL-OWNER-UNIT: FU-HD-APP

package app

import (
	"errors"
	"os"
	"time"

	"github.com/labeth/open-dso-core/render"
	"github.com/labeth/open-dso-core/sample"
	"github.com/labeth/open-dso-core/scopeapp"
	"github.com/labeth/open-dso-core/uimodel/gesture"
	coreui "github.com/labeth/open-dso-core/uimodel/panel"
	"github.com/labeth/open-dso-core/uimodel/touchui"
	"github.com/labeth/open-sds800xhd/app/internal/platform"
	"github.com/labeth/open-sds800xhd/app/internal/scopeboard"
)

// touchSwitch turns the touch layout on for one run of the app when it is
// "1": it is being built and has been seen on no unit. Without it the app is
// as it was, in every picture and every register.
const touchSwitch = "OPEN_DSO_TOUCH_GUI"

// touchAsked reports whether the touch layout is switched on.
// TRLC-LINKS: REQ-HD-018
func touchAsked() bool { return os.Getenv(touchSwitch) == "1" }

// errTouch is why the core's own display loop does not run.
var errTouch = errors.New("the touch layout draws the screen (" + touchSwitch + ")")

// touchOptions puts the touch layout in place of the core's display. Call it
// before the board is brought up.
// TRLC-LINKS: REQ-HD-018, REQ-HD-019
func touchOptions(o *scopeapp.Options, b *scopeboard.Board, log *platform.Log, stop <-chan struct{}) {
	b.TakeContacts()
	o.Display.Open = func() (scopeapp.Screen, error) { return nil, errTouch }
	o.Started = func(env *scopeapp.Env) {
		scr, err := b.NewTouchScreen()
		if err != nil {
			log.Printf("touch layout: %v", err)
			return
		}
		g := newTouchGUI(env.UI, scr, b.TouchFacts(), b.HasPlane(), log.Printf)
		g.light = b.Display().Backlight
		g.touched = b.NoteTouch
		log.Printf("touch layout on; proven on a unit: %+v", b.TouchFacts())
		go g.run(env.Frames, b.Contacts(), stop)
	}
}

// touchScreen is where the pictures go: scopeboard.TouchScreen.
type touchScreen interface {
	Begin(f *touchui.Frame) *render.Image32
	Show(f *touchui.Frame) (again bool, err error)
	Blank()
}

// touchPainter draws a view and says what a finger can hit on it. It is the
// core's (slice 7 of the touch design); touch_stub.go has what stands in.
type touchPainter interface {
	RenderHD(sf render.Canvas, f *sample.Frame, v *touchui.View, live bool)
	TargetsHD(m *render.Metrics, v *touchui.View, out []gesture.Target) []gesture.Target
}

// touchActor makes settings of gestures and keeps the layout's own state. It
// is the core's (slice 10); touch_stub.go has what stands in.
type touchActor interface {
	State() *coreui.HDState
	Gesture(ev gesture.Event)
}

// touchModel is what the loop asks of the UI model.
type touchModel interface {
	OnFrame(f *sample.Frame)
	HDView(v *touchui.View, u *coreui.HDState)
	Screen() coreui.Screen
}

// touchFrames are the frames: fanout.Fanout.
type touchFrames interface {
	WithFrame(fn func(*sample.Frame))
}

// touchContacts are the fingers: panel.Contacts.
type touchContacts interface {
	Wake() <-chan struct{}
	Take(dst []gesture.Contact) (n int, reset bool)
}

// The loop's times.
const (
	touchTick    = 15 * time.Millisecond  // holds come due, a new record is seen
	touchPicture = 40 * time.Millisecond  // the least from one picture to the next
	touchStill   = 200 * time.Millisecond // the most while nothing seems to change: a notice, the clock
	touchLiveFor = 300 * time.Millisecond // a record this young is live
	touchMaxHits = 128
	touchMaxTake = 32
	touchMaxDown = 10
)

// touchGUI is the touch layout's loop: contacts to gestures to settings, and
// the view to a picture over its plane. One goroutine runs it.
type touchGUI struct {
	ui    touchModel
	scr   touchScreen
	paint touchPainter
	act   touchActor
	plane bool // an FPGA draws traces
	logf  func(string, ...any)
	light func(level float64) error
	// touched tells the UI model that a finger landed: the screen wakes, or
	// stays awake.
	touched func()

	fingers  *gesture.Fingers
	view     touchui.View
	at       touchui.Frame // where it stands
	targets  []gesture.Target
	events   []gesture.Event
	contacts [touchMaxTake]gesture.Contact
	down     [touchMaxDown]bool  // the contacts on the glass
	clock    time.Time           // the latest time the recogniser was told
	draw     func(*sample.Frame) // g.drawFrame, once: a method value allocates

	mode   coreui.Screen
	lit    bool
	due    bool      // something changed since the last picture
	drawn  time.Time // when the last picture was
	now    time.Time
	seq    uint64
	fresh  time.Time // when seq was new
	paints int       // pictures drawn
}

// newTouchGUI is the loop over the parts of env's scope.
// TRLC-LINKS: REQ-HD-018
func newTouchGUI(ui touchModel, scr touchScreen, facts touchui.Board, plane bool, logf func(string, ...any)) *touchGUI {
	g := &touchGUI{
		ui: ui, scr: scr, paint: &stubPainter{}, plane: plane, logf: logf,
		light: func(float64) error { return nil }, touched: func() {},
		fingers: gesture.New(), lit: true, due: true,
		targets: make([]gesture.Target, 0, touchMaxHits), events: make([]gesture.Event, 0, touchMaxHits),
	}
	st := &coreui.HDState{Board: facts, Layout: touchui.LayoutOf}
	g.act = &stubActor{st: st, view: &g.view}
	g.draw = g.drawFrame
	return g
}

// run is the loop until stop. The light is on when it ends.
// TRLC-LINKS: REQ-HD-018, REQ-HD-019
func (g *touchGUI) run(frames touchFrames, contacts touchContacts, stop <-chan struct{}) {
	t := time.NewTicker(touchTick)
	defer t.Stop()
	var woken <-chan struct{}
	if contacts != nil {
		woken = contacts.Wake()
	}
	for {
		select {
		case <-stop:
			g.setLight(true)
			return
		case <-woken:
			g.input(contacts)
		case <-t.C:
			g.tick(contacts, time.Now())
		}
		g.step(frames, time.Now())
	}
}

// input takes the contacts that wait.
// TRLC-LINKS: REQ-HD-019
func (g *touchGUI) input(contacts touchContacts) {
	for {
		n, reset := contacts.Take(g.contacts[:])
		if reset {
			g.down = [touchMaxDown]bool{}
			g.gestures(g.fingers.Reset(g.clock, g.events[:0])) // not now: what comes next is older
		}
		for _, c := range g.contacts[:n] {
			if c.ID >= 0 && c.ID < touchMaxDown {
				g.down[c.ID] = c.Down
			}
			if c.T.After(g.clock) {
				g.clock = c.T
			}
			if c.Began {
				g.touched()
			}
			if g.mode != coreui.ScreenOn || g.ui.Screen() != coreui.ScreenOn {
				// it wakes the screen and does nothing else: without its
				// landing the finger gives nothing until it lifts
				c.Began = false
			}
			g.gestures(g.fingers.Contact(c, g.targets, g.events[:0]))
		}
		if n == 0 {
			return
		}
	}
}

// tick lets a hold come due. The recogniser's time must not run ahead of the
// contacts, which are stamped by the kernel and may come late: it would take
// a tap's landing and end for one instant, and drop it. So the contacts that
// wait go first, and with no finger down, when nothing can come due, the
// recogniser is not told the time.
// TRLC-LINKS: REQ-HD-019
func (g *touchGUI) tick(contacts touchContacts, now time.Time) {
	if contacts != nil {
		g.input(contacts)
	}
	if g.down == [touchMaxDown]bool{} {
		return
	}
	g.clock = now
	g.gestures(g.fingers.Tick(now, g.events[:0]))
}

// gestures hands evs on.
// TRLC-LINKS: REQ-HD-019
func (g *touchGUI) gestures(evs []gesture.Event) {
	for _, ev := range evs {
		g.act.Gesture(ev)
		g.due = true
	}
	g.events = evs[:0]
}

// step draws a picture when one is due.
// TRLC-LINKS: REQ-HD-018
func (g *touchGUI) step(frames touchFrames, now time.Time) {
	if m := g.ui.Screen(); m != g.mode {
		g.mode, g.due = m, true
		if m != coreui.ScreenOn {
			g.scr.Blank()
			g.gestures(g.fingers.Reset(g.clock, g.events[:0]))
		}
		if m == coreui.ScreenOff {
			g.setLight(false)
		}
	}
	if g.mode != coreui.ScreenOn || now.Sub(g.drawn) < touchPicture {
		return
	}
	g.now = now
	frames.WithFrame(g.draw)
	g.setLight(true) // after its picture is up
}

// drawFrame draws the record f, nil before the first, if there is anything
// new to see. It runs under the frames' lock.
// TRLC-LINKS: REQ-HD-017, REQ-HD-018
func (g *touchGUI) drawFrame(f *sample.Frame) {
	if f != nil && f.Seq != g.seq {
		g.seq, g.fresh, g.due = f.Seq, g.now, true
	}
	if !g.due && g.now.Sub(g.drawn) < touchStill {
		return
	}
	g.due, g.drawn = false, g.now
	if f != nil {
		g.ui.OnFrame(f)
	}
	u := g.act.State()
	u.Frame = f
	g.ui.HDView(&g.view, u)
	u.Frame = nil
	if !g.plane {
		g.view.State.OwnColours = true // nobody else draws the traces
	}
	g.at = touchui.LayoutOf(g.view.State)
	g.paint.RenderHD(g.scr.Begin(&g.at), f, &g.view, f != nil && g.now.Sub(g.fresh) < touchLiveFor)
	again, err := g.scr.Show(&g.at)
	if err != nil {
		g.logf("touch layout: %v", err)
	}
	g.due = again
	g.targets = g.paint.TargetsHD(&render.Metrics1024x600, &g.view, g.targets[:0])
	g.paints++
}

// setLight switches the panel's light.
// TRLC-LINKS: REQ-HD-018
func (g *touchGUI) setLight(on bool) {
	if on == g.lit {
		return
	}
	level := 0.0
	if on {
		level = 1
	}
	if err := g.light(level); err != nil {
		g.logf("touch layout: backlight: %v", err)
	}
	g.lit = on
}
