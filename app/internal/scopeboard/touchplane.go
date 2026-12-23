// ENGMODEL-OWNER-UNIT: FU-HD-SCOPEBOARD

package scopeboard

import (
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/render"
	"github.com/labeth/open-dso-core/uimodel/touchui"
	"github.com/labeth/open-sds800xhd/app/internal/panel"
)

// What the owner's unit check has shown on a unit. Not checked is false, and
// so is checked and failed. Whoever sets one to true names the result file of
// hdcheck in the commit; there is no setting and no build tag for them.
const (
	narrowPlane = false // U2: the FPGA draws ten divisions in 804 columns
	fastTraces  = false // U6: software draws the traces quickly enough
)

// provenFacts are the facts for the touch layout.
// TRLC-LINKS: REQ-HD-017
func provenFacts() touchui.Board {
	return touchui.Board{NarrowPlane: narrowPlane, FastTraces: fastTraces}
}

// TouchFacts are what this scope is known to do, for the touch layout's
// State.
// TRLC-LINKS: REQ-HD-017
func (b *Board) TouchFacts() touchui.Board { return b.facts }

// HasPlane reports whether an FPGA draws the traces at all: the open image
// does not.
// TRLC-LINKS: REQ-HD-018
func (b *Board) HasPlane() bool { return b.eng != nil && b.open == nil }

// TakeContacts gives the touch screen's fingers as contacts and takes them
// out of the input events, which then have every key, those the F-key interface
// has no job for under the panel's own name. Call it before the bring-up.
// TRLC-LINKS: REQ-HD-019
func (b *Board) TakeContacts() { b.ui.takeContacts, b.ui.names.all = true, true }

// Contacts are the fingers' news; nil without TakeContacts and before the
// bring-up.
// TRLC-LINKS: REQ-HD-019
func (b *Board) Contacts() *panel.Contacts { return b.ui.contacts }

// planeShape is what the waveform plane is to look like. The zero value is
// how the start-up leaves it: 1000 columns, shown.
type planeShape struct {
	hidden bool // software draws the traces, or nothing is to be seen
	narrow bool // 804 columns
}

// shapeOf is the plane that frame f needs: hidden where software draws the
// traces, else as wide as ten of f's divisions.
// TRLC-LINKS: REQ-HD-017, REQ-HD-018
func shapeOf(f *touchui.Frame) (planeShape, error) {
	if f.Traces != touchui.ByFPGA {
		return planeShape{hidden: true}, nil
	}
	switch w := int(10*f.DivPx + 0.5); {
	case f.From != 0:
		return planeShape{hidden: true}, errors.New("the FPGA cannot draw a panned plot")
	case !f.Plot.In(waveArea) || f.Plot.Min != waveArea.Min || f.Plot.Dy() != waveArea.Dy():
		return planeShape{hidden: true}, fmt.Errorf("the plot %v is not on the FPGA's plane %v", f.Plot, waveArea)
	case w == waveArea.Dx():
		return planeShape{}, nil
	case w == 804:
		return planeShape{narrow: true}, nil
	default:
		return planeShape{hidden: true}, fmt.Errorf("no plane of %d columns", w)
	}
}

// setNarrow is the only way to a narrow plane: a board that is not known to
// draw it refuses, and nothing is written.
// TRLC-LINKS: REQ-HD-017
func (b *Board) setNarrow(on bool) error {
	if on && !b.facts.NarrowPlane {
		return hal.Refuse("narrow plane", "not shown to work on a unit (hdcheck U2)")
	}
	b.eng.Map.Narrow(on)
	return nil
}

// TouchScreen shows the touch layout's pictures over the waveform plane. A
// picture and its plane belong together: when the plane changes it is blanked
// first, then the picture is put up, and the plane comes back in its new
// shape. It belongs to the goroutine that draws.
type TouchScreen struct {
	b      *Board
	fb     hal.Framebuffer
	img    *render.Image32
	shape  planeShape
	refuse error // told last
	wait   func(time.Duration)
}

// frameTime is a little more than the panel takes for a frame: whether the PL
// blanks the plane at once or with the next frame is not known, so the picture
// waits this long for it.
const frameTime = 20 * time.Millisecond

// NewTouchScreen is the screen of the touch layout; an error when the board
// has no framebuffer.
// TRLC-LINKS: REQ-HD-018
func (b *Board) NewTouchScreen() (*TouchScreen, error) {
	fb := (*displayFacet)(b).Framebuffer()
	if fb == nil {
		return nil, hal.Refuse("touch layout", "the board has no framebuffer")
	}
	return &TouchScreen{b: b, fb: fb, img: render.NewImage32(&render.Metrics1024x600, hal.ARGB8888), wait: time.Sleep}, nil
}

// Canvas is what the picture is drawn on, after Begin.
// TRLC-LINKS: REQ-HD-018
func (s *TouchScreen) Canvas() *render.Image32 { return s.img }

// Begin gives the canvas for a picture of frame f. Where the FPGA draws the
// traces the plot is transparent and Under is its place; else Under is empty.
// TRLC-LINKS: REQ-HD-018
func (s *TouchScreen) Begin(f *touchui.Frame) render.Canvas {
	s.img.SetUnder(image.Rectangle{})
	if shape, err := shapeOf(f); err == nil && !shape.hidden {
		s.img.SetUnder(f.Plot)
	}
	return s.img
}

// Show puts up the picture drawn for frame f and gives the plane its shape.
// again asks for another picture soon: the plane is still blank. An error is
// told once; the plane is blank then.
// TRLC-LINKS: REQ-HD-017, REQ-HD-018
func (s *TouchScreen) Show(f *touchui.Frame) (again bool, err error) {
	want, err := shapeOf(f)
	if err == nil && want.narrow && !s.b.facts.NarrowPlane {
		want, err = planeShape{hidden: true}, hal.Refuse("narrow plane", "not shown to work on a unit (hdcheck U2)")
	}
	again = s.present(want)
	if err != nil && s.refuse != nil && err.Error() == s.refuse.Error() {
		return again, nil
	}
	s.refuse = err
	return again, err
}

// Blank puts up a black screen without a plane (the screen saver, the light
// off).
// TRLC-LINKS: REQ-HD-018
func (s *TouchScreen) Blank() {
	s.img.SetUnder(image.Rectangle{})
	s.img.Fill(render.Color(0xff000000))
	s.present(planeShape{hidden: true})
}

// Light switches the panel's light.
// TRLC-LINKS: REQ-HD-018
func (s *TouchScreen) Light(on bool) error {
	level := 0.0
	if on {
		level = 1
	}
	return s.b.Display().Backlight(level)
}

// Plane reports whether an FPGA draws traces under the picture.
// TRLC-LINKS: REQ-HD-018
func (s *TouchScreen) Plane() bool { return s.b.HasPlane() }

// present is the order of it all.
// TRLC-LINKS: REQ-HD-018
func (s *TouchScreen) present(want planeShape) (again bool) {
	if !s.b.HasPlane() {
		s.copy()
		return false
	}
	if want.hidden {
		want.narrow = s.shape.narrow // a hidden plane keeps its width
	}
	m, was := s.b.eng.Map, s.shape
	if want != was && !was.hidden {
		m.Hide(true)
		s.wait(frameTime)
	}
	s.copy()
	if want.narrow != was.narrow {
		// what the plane holds was drawn at the old width: it comes back with
		// the next picture
		s.shape.hidden = true
		if s.b.setNarrow(want.narrow) != nil {
			return false
		}
		s.shape.narrow = want.narrow
		return true
	}
	if was.hidden && !want.hidden {
		m.Hide(false)
	}
	s.shape = want
	return false
}

// copy copies the picture to the panel.
// TRLC-LINKS: REQ-HD-018
func (s *TouchScreen) copy() {
	dst, stride := s.fb.Back(), s.fb.Stride()
	const row = 4 * 1024
	for y := range 600 {
		copy(dst[y*stride:(y+1)*stride], s.img.Pix[y*row:(y+1)*row])
	}
	_ = s.fb.Present() // a failed copy shows at the next picture
}
