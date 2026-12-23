// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/render"
	"github.com/labeth/open-dso-core/sample"
	"github.com/labeth/open-sds800xhd/app/internal/mmio"
	"github.com/labeth/open-sds800xhd/app/internal/platform"
	"github.com/labeth/open-sds800xhd/app/internal/scopeboard"
)

// setup is an acquisition the checks ask for.
type setup struct {
	Channels        []int
	VoltsDiv        float64
	OffsetV, LevelV float64 // of the first channel; the trigger's level
	TdivS           float64
	Depth           int     // the record's samples; 0: the app's choice
	ZoomS           float64 // the zoom window's span about the centre; 0: none
}

// bench is the scope as the checks see it: the real one (scopeBench) or
// the tests' simulated one.
type bench interface {
	Info() unitInfo
	// Show puts a page on the UI layer.
	Show(c *render.Image32) error
	// Screen is the UI layer's back buffer and what brings it to the panel.
	Screen() (back []byte, present func() error, err error)
	// Capture takes the picture the panel shows, both layers mixed.
	Capture(dst *image.RGBA) error
	// Configure stages s; the next Acquire commits it.
	Configure(s setup) error
	// Acquire takes one record of every channel; the plane draws it.
	Acquire(ctx context.Context) (*sample.Frame, error)
	// Window is the window of the stored record that r asks for.
	Window(r hal.ScreenRequest) (hal.Window, error)
	// Read reads window w of the stored record into f; yield is called
	// between its blocks.
	Read(ctx context.Context, w hal.Window, f *sample.Frame, yield func()) error
	// Stop ends the acquisition.
	Stop() error
	// Events are the keys and touches as the app gets them.
	Events() <-chan hal.InputEvent
	// Touch is every report of the touch panel.
	Touch() (<-chan touchReport, error)
	// HoldTouch leaves the panel's events unread for d.
	HoldTouch(d time.Duration)
	// Registers makes the program's own register writes.
	Registers() *registers
}

// errNoLayer is a scope without our own picture.
var errNoLayer = errors.New("no UI layer (/dev/fb0)")

// scopeBench is the scope through the app's own board code.
type scopeBench struct {
	b     hal.Board
	log   func(string, ...any)
	regs  *registers
	touch *touchPad
	terr  error
	id    hal.Identity
	on    []int
}

// openScope takes the unit over from the vendor application and starts it
// up, as the app does.
// TRLC-LINKS: REQ-HD-020
func openScope(ctx context.Context) (*scopeBench, error) {
	// A log without a file: standard error only, which the guardian keeps.
	log := &platform.Log{}
	board := scopeboard.New(log)
	board.UseReducedReadout(true) // U10 checks it, whatever the board's fact says
	id, err := board.Platform().BringUp(ctx)
	if err != nil {
		return nil, err
	}
	mp, err := mmio.Map(mmio.PhysMAP)
	if err != nil {
		return nil, fmt.Errorf("the MAP registers: %w", err)
	}
	acq, err := mmio.Map(mmio.PhysACQ)
	if err != nil {
		return nil, fmt.Errorf("the ACQ registers: %w", err)
	}
	s := newScopeBench(board, id, newRegisters(mmio.NewPlane("acq", acq), mmio.NewPlane("map", mp)), log.Printf)
	s.touch, s.terr = openTouch(log.Printf)
	return s, nil
}

// newScopeBench is board b, brought up, as the checks' bench.
// TRLC-LINKS: REQ-HD-020
func newScopeBench(b hal.Board, id hal.Identity, regs *registers, log func(string, ...any)) *scopeBench {
	return &scopeBench{b: b, id: id, regs: regs, log: log, terr: errors.New("no touch panel")}
}

// TRLC-LINKS: REQ-HD-020
func (s *scopeBench) Info() unitInfo {
	return unitInfo{
		Model: s.id.Model, Hardware: s.id.HWRevision, ADC: s.id.ADCPart, Vendor: s.id.VendorFirmware,
		Channels: s.b.Profile().Channels,
	}
}

// TRLC-LINKS: REQ-HD-020
func (s *scopeBench) Show(c *render.Image32) error {
	fb := s.b.Display().Framebuffer()
	if fb == nil {
		return errNoLayer
	}
	back, stride, row := fb.Back(), fb.Stride(), 4*c.Metrics().W
	for y := range c.Metrics().H {
		copy(back[y*stride:], c.Pix[y*row:(y+1)*row])
	}
	return fb.Present()
}

// TRLC-LINKS: REQ-HD-020
func (s *scopeBench) Screen() ([]byte, func() error, error) {
	fb := s.b.Display().Framebuffer()
	if fb == nil {
		return nil, nil, errNoLayer
	}
	return fb.Back(), fb.Present, nil
}

// TRLC-LINKS: REQ-HD-020
func (s *scopeBench) Capture(dst *image.RGBA) error { return s.b.Display().Capture(dst) }

// TRLC-LINKS: REQ-HD-020
func (s *scopeBench) Events() <-chan hal.InputEvent { return s.b.Input().Events() }

// TRLC-LINKS: REQ-HD-020
func (s *scopeBench) Touch() (<-chan touchReport, error) {
	if s.terr != nil {
		return nil, s.terr
	}
	return s.touch.ch, nil
}

// HoldTouch implements bench.
// TRLC-LINKS: REQ-HD-020
func (s *scopeBench) HoldTouch(d time.Duration) {
	if s.touch != nil {
		s.touch.Hold(d)
	}
}

// TRLC-LINKS: REQ-HD-020
func (s *scopeBench) Registers() *registers { return s.regs }

// TRLC-LINKS: REQ-HD-020
func (s *scopeBench) Stop() error { return s.b.Acquirer().Stop() }

// Configure stages the channels, the horizontal plan, an edge trigger and
// the view.
// TRLC-LINKS: REQ-HD-020
func (s *scopeBench) Configure(q setup) error {
	if err := s.Stop(); err != nil {
		return err
	}
	on := map[int]bool{}
	for _, c := range q.Channels {
		on[c] = true
	}
	for c := range s.b.Profile().Channels {
		h := hal.Channel{On: on[c], VoltsDiv: q.VoltsDiv, Probe: 1, Coupling: hal.DC}
		if c == q.Channels[0] {
			h.OffsetV = q.OffsetV
		}
		if _, err := s.b.FrontEnd().Set(c, h); err != nil {
			return fmt.Errorf("channel %d: %w", c+1, err)
		}
	}
	p, err := s.b.Planner().Plan(hal.Request{Channels: q.Channels, TimePerDivS: q.TdivS, Depth: q.Depth})
	if err != nil {
		return fmt.Errorf("plan: %w", err)
	}
	if err := s.b.Acquirer().Configure(p); err != nil {
		return fmt.Errorf("configure: %w", err)
	}
	err = s.b.Trigger().Program(hal.TriggerSpec{Sweep: hal.Auto, Stages: []hal.TrigStage{{
		Node: hal.NodeEdge, Source: hal.Source{Kind: hal.Analog, Index: q.Channels[0]},
		Levels: hal.Levels{High: q.LevelV, Slope: hal.Rising},
	}}})
	if err != nil {
		return fmt.Errorf("trigger: %w", err)
	}
	r, ok := s.b.Display().Renderer()
	if !ok {
		return errors.New("no hardware renderer on this image")
	}
	v := hal.View{Channels: q.Channels}
	if q.ZoomS > 0 {
		v.Zoom = &hal.View{StartS: -q.ZoomS / 2, SpanS: q.ZoomS}
	}
	s.on = q.Channels
	return r.Configure(v)
}

// Acquire arms, waits for a record and reads the screen's window of every
// channel. A record the board gives up is tried again, twice.
// TRLC-LINKS: REQ-HD-020
func (s *scopeBench) Acquire(ctx context.Context) (*sample.Frame, error) {
	a := s.b.Acquirer()
	if a.State() == hal.Armed {
		_ = a.Stop()
	}
	last := errors.New("no complete record")
	for range 3 {
		if err := a.Arm(); err != nil {
			return nil, fmt.Errorf("arm: %w", err)
		}
		st, err := a.Wait(ctx, 3*time.Second)
		if err != nil {
			last = fmt.Errorf("wait: %w", err)
			_ = a.Stop()
			continue
		}
		if !st.Done {
			continue
		}
		var dst []*sample.Frame
		var ws []hal.Window
		for _, c := range s.on {
			dst = append(dst, &sample.Frame{})
			ws = append(ws, hal.Window{Role: hal.Main, Channels: []int{c}, Points: 4000})
		}
		if err := s.b.Readout().Read(ctx, hal.ReadRequest{Windows: ws}, dst, nil); err != nil {
			return nil, fmt.Errorf("read: %w", err)
		}
		f := dst[0]
		for _, d := range dst[1:] {
			f.Traces = append(f.Traces, d.Traces...)
		}
		return f, nil
	}
	return nil, last
}

// Window implements bench.
// TRLC-LINKS: REQ-HD-020
func (s *scopeBench) Window(q hal.ScreenRequest) (hal.Window, error) {
	sr, ok := s.b.Readout().(hal.ScreenReader)
	if !ok {
		return hal.Window{}, errors.New("the readout places no screen window")
	}
	return sr.ScreenWindow(q)
}

// Read implements bench.
// TRLC-LINKS: REQ-HD-020
func (s *scopeBench) Read(ctx context.Context, w hal.Window, f *sample.Frame, yield func()) error {
	return s.b.Readout().Read(ctx, hal.ReadRequest{Windows: []hal.Window{w}}, []*sample.Frame{f}, yield)
}
