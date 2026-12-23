// ENGMODEL-OWNER-UNIT: FU-HD-APP
package app

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/hal/simboard"
	"github.com/labeth/open-dso-core/render"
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
	if o.Display.Touch != nil || o.Touch != nil {
		t.Error("the options without the switch have a touch layout")
	}
	touchOptions(&o, b, log)
	if o.Display.Touch == nil || o.Touch == nil {
		t.Error("the options with the switch have none")
	}
}

// screenFake keeps the last picture, for the test's goroutine.
type screenFake struct {
	mu   sync.Mutex
	img  *render.Image32 // being drawn
	last *render.Image32
	at   touchui.Frame // of last
}

// TRLC-LINKS: REQ-HD-018
func newScreenFake() *screenFake {
	image := func() *render.Image32 { return render.NewImage32(&render.Metrics1024x600, hal.ARGB8888) }
	return &screenFake{img: image(), last: image()}
}

// TRLC-LINKS: REQ-HD-018
func (s *screenFake) Begin(f *touchui.Frame) render.Canvas {
	s.img.SetUnder(image.Rectangle{})
	if f.Traces == touchui.ByFPGA {
		s.img.SetUnder(f.Plot)
	}
	return s.img
}

// TRLC-LINKS: REQ-HD-018
func (s *screenFake) Show(f *touchui.Frame) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.at, s.img, s.last = *f, s.last, s.img
	return false, nil
}

// TRLC-LINKS: REQ-HD-018
func (s *screenFake) Blank() {}

// TRLC-LINKS: REQ-HD-018
func (s *screenFake) Light(bool) error { return nil }

// TRLC-LINKS: REQ-HD-018
func (s *screenFake) Plane() bool { return true }

// contactsFake is a queue of contacts for the controller.
type contactsFake struct {
	mu   sync.Mutex
	q    []gesture.Contact
	wake chan struct{}
}

// TRLC-LINKS: REQ-HD-019
func (f *contactsFake) Wake() <-chan struct{} { return f.wake }

// TRLC-LINKS: REQ-HD-019
func (f *contactsFake) Take(dst []gesture.Contact) (int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := copy(dst, f.q)
	f.q = f.q[n:]
	return n, false
}

// say is a report of finger 0.
// TRLC-LINKS: REQ-HD-019
func (f *contactsFake) say(at image.Point, down, began bool) {
	f.mu.Lock()
	f.q = append(f.q, gesture.Contact{At: at, Down: down, Began: began, T: time.Now()})
	f.mu.Unlock()
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// The loop, the core's own renderer, controller and UI model, and records of a
// simulated scope of this profile: fingers change what the next picture shows,
// and the plane shows through where the FPGA draws and nowhere else.
// TOUCH_PICTURES names a folder for the pictures; there the plane is magenta.
// TRLC-LINKS: REQ-HD-017, REQ-HD-018, REQ-HD-019
func TestTouchLoopOnASimulatedScope(t *testing.T) {
	profile, demo := demoFiles(t)
	d, err := simdemo.ParseDemo(demo)
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	up, ended := make(chan *scopeapp.Env, 1), make(chan error, 1)
	scr := newScreenFake()
	in := &contactsFake{wake: make(chan struct{}, 1)}
	go func() {
		ended <- simdemo.Run(ctx, profile, d, simdemo.Options{
			Version: "test", Started: func(_ *simboard.Board, env *scopeapp.Env) { up <- env },
			Touch:       func(*scopeapp.Env) coreui.HDOptions { return coreui.HDOptions{Contacts: in} },
			TouchScreen: func() (scopeapp.TouchScreen, error) { return scr, nil },
		})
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
	// until waits for a picture that is ok
	until := func(name string, ok func(at *touchui.Frame) bool) {
		t.Helper()
		for end := time.Now().Add(60 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			scr.mu.Lock()
			if ok(&scr.at) {
				break
			}
			scr.mu.Unlock()
			if time.Now().After(end) {
				t.Fatalf("%s: not in a minute; the picture: %+v", name, scr.at)
			}
		}
		defer scr.mu.Unlock()
		save(t, scr.last, name)
		for y := range 600 {
			for x := range 1024 {
				p := image.Pt(x, y)
				if through := scr.last.At(x, y) == render.Transparent; through && (scr.at.Traces != touchui.ByFPGA || !p.In(scr.at.Plot)) {
					t.Fatalf("%s: %v shows the plane; the plot is %v drawn by %d", name, p, scr.at.Plot, scr.at.Traces)
				}
			}
		}
	}
	tap := func(place func(at *touchui.Frame) image.Rectangle) {
		scr.mu.Lock()
		r := place(&scr.at)
		scr.mu.Unlock()
		at := r.Min.Add(r.Size().Div(2))
		in.say(at, true, true)
		time.Sleep(30 * time.Millisecond)
		in.say(at, false, false)
	}
	cell := func(at *touchui.Frame) image.Rectangle {
		return image.Rect(at.Cells[0].Min.X, at.Cells[0].Min.Y, at.Cells[0].Min.X+80, at.Cells[0].Max.Y)
	}
	until("scope", func(at *touchui.Frame) bool { return at.Traces == touchui.ByFPGA && !at.Dock.Empty() })
	tap(cell) // CH1 is selected at the start: its drawer opens
	until("drawer-still", func(at *touchui.Frame) bool {
		return !at.Drawer.Empty() && !at.Cut.Empty() && at.Traces == touchui.ByFPGA
	})
	tap(func(at *touchui.Frame) image.Rectangle { return at.Cut })
	until("drawer-panned", func(at *touchui.Frame) bool { return at.From != 0 && at.Traces == touchui.BySoftware })
	tap(cell)
	until("closed", func(at *touchui.Frame) bool { return at.Drawer.Empty() && at.Traces == touchui.ByFPGA })
	if r := env.UI.SheetSet("sys.mode", 1, ""); !r.OK {
		t.Fatalf("a light skin: %s", r.Error)
	}
	until("light", func(at *touchui.Frame) bool { return at.Traces == touchui.BySoftware })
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
