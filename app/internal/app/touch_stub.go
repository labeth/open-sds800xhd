// ENGMODEL-OWNER-UNIT: FU-HD-APP

package app

import (
	"image"
	"strconv"

	"github.com/labeth/open-dso-core/design"
	"github.com/labeth/open-dso-core/render"
	"github.com/labeth/open-dso-core/sample"
	"github.com/labeth/open-dso-core/uimodel/gesture"
	coreui "github.com/labeth/open-dso-core/uimodel/panel"
	"github.com/labeth/open-dso-core/uimodel/touchui"
)

// What stands in for the two parts of the core that are not there yet. They
// are not the design: they show that the layout, the plane, the contacts and
// the pace of the pictures fit together, and make the plane change by hand.
//
//   - stubPainter (slice 7, render.RenderHD and TargetsHD) fills the layout's
//     places in the skin's colours and draws the software traces with the
//     core's HDTracer. No text, no icon, no reading, no grip, no cut mark.
//   - stubActor (slice 10) knows taps only: a channel's cell opens and closes
//     its drawer, the tools' cell and Focus's Leave turn Focus on and off, the
//     cut mark pans, a tab does nothing. No setting is changed.

// stubPainter draws the layout's places.
type stubPainter struct {
	tracer render.HDTracer
	plot   render.HDPlot
	traces [4]render.HDTrace
}

// ink is a token's colour in a skin.
// TRLC-LINKS: REQ-HD-018
func ink(skin int, token string) render.Color {
	c, _ := design.TouchColour(skin, token)
	return render.RGB(c.R, c.G, c.B)
}

// stubInks are the channels' tokens.
var stubInks = [4]string{"c1", "c2", "c3", "c4"}

// RenderHD draws the places of v's layout, and the traces where software has
// to. What the canvas leaves to the plane stays transparent.
// TRLC-LINKS: REQ-HD-018
func (p *stubPainter) RenderHD(sf render.Canvas, f *sample.Frame, v *touchui.View, _ bool) {
	at := touchui.LayoutOf(v.State)
	hair := ink(v.Skin, "lcd-line")
	sf.Fill(ink(v.Skin, "dock"))
	fill(sf, at.Head, ink(v.Skin, "head"))
	fill(sf, at.Drawer, ink(v.Skin, "drawer"))
	fill(sf, at.List, ink(v.Skin, "drawer"))
	fill(sf, at.Overview, ink(v.Skin, "plot"))
	if at.Traces == touchui.ByFPGA {
		fill(sf, at.Plot, render.Transparent)
	} else {
		fill(sf, at.Plot, ink(v.Skin, "plot"))
		p.draw(sf, f, v, &at)
	}
	for i, r := range at.HeadCells {
		frame(sf, r, hair)
		if i == int(v.State.Workspace) {
			fill(sf, image.Rect(r.Min.X+4, r.Max.Y-6, r.Max.X-4, r.Max.Y-2), ink(v.Skin, "accent"))
		}
	}
	for i, r := range at.Cells {
		frame(sf, r, hair)
		if i < len(stubInks) && v.State.On[i] {
			fill(sf, image.Rect(r.Min.X+4, r.Min.Y+4, r.Min.X+20, r.Max.Y-4), ink(v.Skin, stubInks[i]))
		}
	}
	if !at.Drawer.Empty() {
		for y := at.Drawer.Min.Y + touchui.DrawerTitleH; y < at.Drawer.Max.Y; y += touchui.DrawerRowH {
			fill(sf, image.Rect(at.Drawer.Min.X, y, at.Drawer.Max.X, y+1), hair)
		}
	}
}

// draw draws the traces of f over the plot, ten divisions wide, less what
// is hidden at its left.
// TRLC-LINKS: REQ-HD-018
func (p *stubPainter) draw(sf render.Canvas, f *sample.Frame, v *touchui.View, at *touchui.Frame) {
	if f == nil {
		return
	}
	n, traces := 0, p.traces[:0]
	for i := range f.Traces {
		t := &f.Traces[i]
		if t.Ch < 0 || t.Ch >= len(stubInks) || !v.State.On[t.Ch] {
			continue
		}
		n = max(n, t.Valid)
		traces = append(traces, render.HDTrace{Rec: t, Color: ink(v.Skin, stubInks[t.Ch]), Inv: v.Channels[t.Ch].Invert})
		if len(traces) == cap(traces) {
			break
		}
	}
	if n == 0 {
		return
	}
	p.plot = render.HDPlot{R: at.Plot, Traces: traces, Seq: f.Seq, Flags: f.Flags, Ground: ink(v.Skin, "plot")}
	p.plot.SetWindow(n, v.Window)
	p.tracer.Draw(sf, &p.plot)
}

// The ids of the stub's targets.
const (
	stubTools, stubLeave, stubCut, stubPlot, stubNone = "tools", "leave", "cut", "plot", "none"
)

var stubCells = [touchui.CellCount]string{"ch1", "ch2", "ch3", "ch4", touchui.CellExtra: stubNone, touchui.CellTools: stubTools}

// TargetsHD lists the places of v's layout, the plot last.
// TRLC-LINKS: REQ-HD-019
func (p *stubPainter) TargetsHD(_ *render.Metrics, v *touchui.View, out []gesture.Target) []gesture.Target {
	at := touchui.LayoutOf(v.State)
	add := func(r image.Rectangle, id string, area gesture.Area) {
		if !r.Empty() {
			out = append(out, gesture.Target{R: r, ID: id, Area: area})
		}
	}
	for i, r := range at.HeadCells {
		id := stubNone
		if i == touchui.HeadLeave {
			id = stubLeave
		}
		add(r, id, gesture.Button)
	}
	for i, r := range at.Cells {
		add(r, stubCells[i], gesture.Button)
	}
	add(at.Drawer, stubNone, gesture.Button)
	add(at.Cut, stubCut, gesture.Button)
	add(at.Plot, stubPlot, gesture.Plot)
	return out
}

// fill fills r with c.
// TRLC-LINKS: REQ-HD-018
func fill(sf render.Canvas, r image.Rectangle, c render.Color) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			sf.SetPixel(x, y, c)
		}
	}
}

// frame draws r's edge.
// TRLC-LINKS: REQ-HD-018
func frame(sf render.Canvas, r image.Rectangle, c render.Color) {
	if r.Empty() {
		return
	}
	fill(sf, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), c)
	fill(sf, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), c)
	fill(sf, image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), c)
	fill(sf, image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y), c)
}

// stubActor opens and closes what changes the plane.
type stubActor struct {
	st   *coreui.HDState
	view *touchui.View
}

// State is the layout's own state.
// TRLC-LINKS: REQ-HD-018
func (a *stubActor) State() *coreui.HDState { return a.st }

// Gesture takes a tap.
// TRLC-LINKS: REQ-HD-018
func (a *stubActor) Gesture(ev gesture.Event) {
	if ev.Kind != gesture.Tap {
		return
	}
	switch ev.Target {
	case stubTools, stubLeave:
		a.st.Focus = !a.st.Focus
	case stubCut:
		a.st.Panned = !a.st.Panned
	default:
		for i := range stubInks {
			if ev.Target != "ch"+strconv.Itoa(i+1) || !a.view.State.On[i] {
				continue
			}
			if a.st.Drawer == ev.Target {
				a.st.Drawer, a.st.Panned = "", false
			} else {
				a.st.Drawer, a.st.Page = ev.Target, 1
			}
		}
	}
}
