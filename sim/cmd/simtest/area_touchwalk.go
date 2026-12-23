// ENGMODEL-OWNER-UNIT: FU-HD-SIM

package main

import (
	"context"
	"fmt"
	"image"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/labeth/open-dso-core/uimodel"
	"github.com/labeth/open-dso-core/uimodel/touchui"
	"github.com/labeth/open-sds800xhd/sim/harness"
)

const touchWalkFile = "touchwalk-host.txt"

// The touchwalk area, in runs that the simulator's five minutes hold: with the touch layout on, fingers open every workspace,
// every drawer and every trigger type; each is kept as a picture to look at,
// and what a finger set is read back.
// TRLC-LINKS: REQ-HD-014, REQ-HD-017, REQ-HD-018
func init() {
	register(area{
		name: "touchwalk", title: "the touch layout: every workspace, drawer and trigger type by finger",
		runs: func(e *env) []harness.Spec {
			run := func(name string, walk func(w *touchWalk)) harness.Spec {
				ctx, done := context.WithCancel(context.Background()) // a walk that is done ends its run
				return harness.Spec{
					Name: e.prefix + name, Secs: 300, SimdArgs: uiSignals, Ports: true, Ctx: ctx,
					App: e.app, Hook: e.hook, GuestBoot: filepath.Join(e.root, "sim", "guest-boot-touch.sh"),
					Host: func(ctx context.Context, dir string) {
						defer done()
						touchWalkHost(ctx, dir, walk)
					},
				}
			}
			return []harness.Spec{
				run("touchwalk-head", (*touchWalk).drawers),
				run("touchwalk-tools", (*touchWalk).tools),
				run("touchwalk-bus", (*touchWalk).busAndFFT),
				run("touchwalk-mask", (*touchWalk).measureAndMask),
				run("touchwalk-types1", func(w *touchWalk) { w.types(1) }),
				run("touchwalk-types2", func(w *touchWalk) { w.types(2) }),
			}
		},
		check: func(_ *env, runs []*harness.Run) (res []harness.Result) {
			for i, r := range runs {
				for _, h := range hostResultsOf(r, "touchwalk", touchWalkFile) {
					h.Case = [...]string{"head/", "tools/", "bus/", "mask/", "types1/", "types2/"}[i] + h.Case
					res = append(res, h)
				}
			}
			return res
		},
	})
}

// touchWalk is the finger of a walk: state is what the frame is laid out for.
type touchWalk struct {
	*uiRig
	state touchui.State
	n     int
}

func touchWalkHost(ctx context.Context, dir string, walk func(w *touchWalk)) {
	f, err := os.Create(filepath.Join(dir, touchWalkFile)) //nolint:gosec // G304: the run's own directory
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	w := &touchWalk{uiRig: &uiRig{ctx: ctx, dir: dir, h: hostLog{f}, cl: &http.Client{Timeout: 10 * time.Second}}}
	if !w.h.check("serving", w.until(func() bool { return w.panel().Workspace != "" }), "the app's UI model answered") {
		return
	}
	w.state.On[0] = true
	time.Sleep(5 * time.Second)
	for ch := 1; ch < 4; ch++ { // a dark channel's cell switches it on
		w.tap("cell", touchui.LayoutOf(w.state).Cells[ch])
		w.state.On[ch] = true
	}
	walk(w)
	w.h.check("end", w.panel().Workspace != "", "the app answers after %d taps", w.n)
}

// tap taps the middle of r.
func (w *touchWalk) tap(what string, r image.Rectangle) {
	w.n++
	if r.Empty() {
		w.h.check("target", false, "%s has no place", what)
		return
	}
	w.tapAt(image.Pt((r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2))
	time.Sleep(900 * time.Millisecond)
}

// keep keeps the picture of the screen, traces and all.
// TRLC-LINKS: REQ-HD-018
func (w *touchWalk) keep(name string) {
	time.Sleep(1500 * time.Millisecond) // notices of the taps may stand; the picture is whole
	pic, err := w.screenPNG(filepath.Join(w.dir, "shots", "walk-"+name+".png"))
	holes := 0
	if err == nil {
		for i := 3; i < len(pic.Pix); i += 4 {
			if pic.Pix[i] != 0xFF {
				holes++
			}
		}
	}
	w.h.check("picture-"+name, err == nil && holes == 0, "%v, %d pixels left out", err, holes)
}

// head and shut tap a cell of the head, and the open
// drawer's cross or arrow.
func (w *touchWalk) head(i int) { w.tap("head", touchui.LayoutOf(w.state).HeadCells[i]) }

func (w *touchWalk) shut() {
	r := touchui.LayoutOf(touchui.State{Drawer: true, On: w.state.On}).Drawer
	w.tap("close", image.Rect(r.Min.X, r.Min.Y, r.Min.X+40, r.Min.Y+44))
}

// view is the picture's open drawer as the web page's list of drawers tells it.
func (w *touchWalk) view(id string, page int) *touchui.View {
	v := &touchui.View{State: touchui.State{Drawer: true, On: w.state.On}}
	v.Drawer = touchui.Drawer{ID: id, Page: page}
	var all uimodel.Drawers
	if err := w.get("/api/drawers", &all); err != nil {
		w.h.check("drawers", false, "%v", err)
		return v
	}
	at := slices.IndexFunc(all.Drawers, func(d uimodel.Drawer) bool { return d.ID == id })
	if at < 0 || page > len(all.Drawers[at].Pages) {
		w.h.check("drawer-"+id, false, "no page %d of it", page)
		return v
	}
	d := &all.Drawers[at]
	kinds := map[string]touchui.ControlKind{
		uimodel.DrawerStepper: touchui.Stepper, uimodel.DrawerChoice: touchui.Choice, uimodel.DrawerSwitch: touchui.Switch, uimodel.DrawerAction: touchui.Action,
		uimodel.DrawerRemove: touchui.Remove, uimodel.DrawerList: touchui.Link, uimodel.DrawerBytes: touchui.Link, uimodel.DrawerLink: touchui.Link,
		uimodel.DrawerGauge: touchui.Gauge, uimodel.DrawerText: touchui.Text,
	}
	tiles := func(row string) bool {
		return id == "tools" || strings.HasPrefix(id, "readings.") && row != "hd.channel"
	}
	rows, high := []touchui.Control{}, 0.
	for _, c := range d.Pages[page-1].Controls {
		for len(rows) < c.Slot-1 { // what the page has not
			ct := touchui.Control{Kind: touchui.Text}
			if id == "tools" {
				ct.Kind = touchui.Heading
			} else {
				high++
			}
			rows = append(rows, ct)
		}
		ct := touchui.Control{Row: c.Row, Kind: kinds[c.Kind], Label: c.Label, Options: c.Options, Half: tiles(c.Row)}
		if ct.Kind == touchui.Remove || ct.Kind == touchui.Action && len(c.Options) == 1 {
			ct.Options = nil
		}
		if ct.Half {
			high += .5
		} else {
			high += float64(ct.Height())
		}
		rows = append(rows, ct)
	}
	if len(d.Pages) > 1 {
		for high = math.Ceil(high); high < touchui.DrawerRows-1; high++ {
			rows = append(rows, touchui.Control{Kind: touchui.Text})
		}
		rows = append(rows, touchui.Control{Kind: touchui.More})
	}
	v.Drawer.Rows = rows
	return v
}

// at taps target name of a drawer that has row: "row:%d", "less:%d", "value:%d",
// "more:%d", or "pick:%d." with the option's number.
func (w *touchWalk) at(v *touchui.View, row, name string, option int) {
	i := slices.IndexFunc(v.Drawer.Rows, func(c touchui.Control) bool { return c.Row == row && (row != "" || c.Kind == touchui.More) })
	if i < 0 {
		w.h.check("row", false, "%s is not in %s %d", row, v.Drawer.ID, v.Drawer.Page)
		return
	}
	id := map[string]string{"less": touchui.TargetsLess[i], "value": touchui.TargetsValue[i], "more": touchui.TargetsMore[i], "row": touchui.TargetsRow[i], "page": touchui.TargetsPage[i]}[name]
	if name == "pick" {
		id = touchui.TargetsPick[i][option-1]
	}
	f := touchui.LayoutOf(v.State)
	for _, g := range touchui.TargetsOf(&f, v, nil, nil) {
		if g.ID == id {
			w.tap(row, g.R)
			return
		}
	}
	w.h.check("target", false, "%s %s has no place in %s %d", name, row, v.Drawer.ID, v.Drawer.Page)
}

// pages keeps all pages of the drawer that is open.
func (w *touchWalk) pages(id string, n int) {
	for page := 1; page <= n; page++ {
		w.keep(fmt.Sprintf("%s-%d", id, page))
		if n > 1 {
			w.at(w.view(id, page), "", "page", 0)
		}
	}
}

// value is a sheet row's value.
func (w *touchWalk) value(row string) float64 {
	r, _ := w.sheetRow(row)
	v, _ := r.Value.(float64)
	return v
}

// drawers opens the drawers of the head and of a channel, and types a number.
// TRLC-LINKS: REQ-HD-014, REQ-HD-018
func (w *touchWalk) drawers() {
	w.keep("scope")
	w.head(touchui.HeadTrigger)
	w.pages("trigger", 2)
	w.head(touchui.HeadTime)
	w.keep("time-1")
	w.head(touchui.HeadMemory)
	w.pages("acquire", 3)
	w.shut()
	cell := touchui.LayoutOf(w.state).Cells[0]
	readings := image.Rect(cell.Min.X+touchui.DockSplit, cell.Min.Y, cell.Max.X, cell.Max.Y)
	settings := image.Rect(cell.Min.X, cell.Min.Y, cell.Min.X+touchui.DockSplit, cell.Max.Y)
	w.tap("channel", settings) // chosen first; the next tap opens
	w.tap("readings", readings)
	w.pages("readings.1", 2)
	w.shut()
	w.tap("channel", settings)
	w.pages("ch1", 2)

	// A number is typed: the scale, two volts a division.
	w.at(w.view("ch1", 1), "ch1.vdiv", "value", 0)
	w.keep("keypad")
	pad := &touchui.View{State: touchui.State{Drawer: true, On: w.state.On}, Drawer: touchui.Drawer{Rows: []touchui.Control{
		{Kind: touchui.Text},
		{Row: "789", Kind: touchui.Action, Options: []string{"7", "8", "9"}},
		{Row: "456", Kind: touchui.Action, Options: []string{"4", "5", "6"}},
		{Row: "123", Kind: touchui.Action, Options: []string{"1", "2", "3"}},
		{Kind: touchui.Text},
		{Row: "unit", Kind: touchui.Action, Options: []string{"mV", "V"}},
	}}}
	w.at(pad, "123", "pick", 2)
	w.keep("keypad-typed")
	w.at(pad, "unit", "pick", 2)
	got, ok := w.scpiUntil(scaleAsk, func(r string) bool { return strings.HasPrefix(strings.TrimSpace(r), "2.00") })
	w.h.check("keypad-set", ok, "%s %s after 2, V", scaleAsk, got)
	w.shut()

	// Undo's list, by holding its key; the scale is its first step.
	undo := touchui.LayoutOf(w.state).HeadCells[touchui.HeadUndo]
	x, y := (undo.Min.X+undo.Max.X)/2, (undo.Min.Y+undo.Max.Y)/2
	w.touchpath(50, [4]int{x, y, x, y})
	w.keep("undo-1")
	w.shut()
	w.head(touchui.HeadUndo)
	got, ok = w.scpiUntil(scaleAsk, func(r string) bool { return strings.HasPrefix(strings.TrimSpace(r), "1.00") })
	w.h.check("keypad-undone", ok, "%s %s after Undo", scaleAsk, got)
	w.single()
}

// single takes one record: the plot was software's while Single waited, and
// must not be empty over the record that came then.
// TRLC-LINKS: REQ-HD-018
func (w *touchWalk) single() {
	w.ctl("key 7 3")
	stopped := w.until(func() bool { r, _ := w.status()["run"].(map[string]any); return r["running"] == false })
	time.Sleep(3 * time.Second)
	shots := filepath.Join(w.dir, "shots", "walk-single.png")
	w.ctl("shotcomp walk-single.png")
	var pic image.Image
	var err error
	for range 25 {
		if pic, err = readPNG(shots); err == nil {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err != nil {
		w.h.check("single", false, "no picture: %v", err)
		return
	}
	n, plot := 0, touchui.LayoutOf(w.state).Plot.Inset(20) // without the tags at its edges
	for y := plot.Min.Y; y < plot.Max.Y; y++ {
		for x := plot.Min.X; x < plot.Max.X; x++ {
			if r, g, b, _ := pic.At(x, y).RGBA(); r > 0x9000 && g > 0x8000 && b < 0x6000 {
				n++
			}
		}
	}
	w.h.check("single", stopped && n > plot.Dx(), "stopped %t; channel 1 has %d pixels over its record", stopped, n)
}

// tools opens the drawer of each tool.
// TRLC-LINKS: REQ-HD-014, REQ-HD-018
func (w *touchWalk) tools() {
	tools := touchui.LayoutOf(w.state).Cells[touchui.CellTools]
	for _, d := range []struct {
		id    string
		pages int
	}{{"cursors", 1}, {"display", 1}, {"math", 1}, {"reference", 1}, {"xy", 1}, {"setups", 4}, {"system", 1}} {
		w.tap("tools", tools)
		if d.id == "cursors" {
			w.keep("tools-1")
		}
		w.at(w.view("tools", 1), "hd.open."+d.id, "row", 0)
		w.pages(d.id, d.pages)
		w.tap("tools", tools)
		w.shut()
	}
}

// busAndFFT shows Bus and FFT at work, with their drawers.
// TRLC-LINKS: REQ-HD-014, REQ-HD-018
func (w *touchWalk) busAndFFT() {
	w.enter(touchui.Bus)
	w.keep("bus-none")
	w.head(int(touchui.Bus))
	w.keep("bus-1-none")
	for _, s := range []struct{ row, option string }{{"bus.protocol", "UART"}, {"bus.uart_line", "CH1"}} {
		r, _ := w.sheetRow(s.row)
		for _, o := range r.Options {
			if strings.EqualFold(o.Text, s.option) {
				w.setRow(s.row, o.Value)
			}
		}
	}
	w.pages("bus", 4)
	w.shut()
	w.keep("bus")
	w.enter(touchui.FFT)
	w.keep("fft")
	w.head(int(touchui.FFT))
	w.pages("fft", 3)
	w.shut()
}

// enter goes to a workspace.
func (w *touchWalk) enter(ws touchui.Workspace) {
	w.head(int(ws))
	w.state.Workspace = ws
}

// measureAndMask shows Measure, Mask, Zoom and Focus at work.
// TRLC-LINKS: REQ-HD-014, REQ-HD-018
func (w *touchWalk) measureAndMask() {
	tools := touchui.LayoutOf(w.state).Cells[touchui.CellTools]
	w.enter(touchui.Measure)
	w.keep("measure")
	w.head(int(touchui.Measure))
	w.keep("measure-drawer")
	w.shut()
	w.enter(touchui.Mask)
	w.keep("mask-none")
	w.head(int(touchui.Mask))
	w.pages("mask", 2)
	w.at(w.view("mask", 1), "cmp.build_mask", "row", 0)
	w.keep("mask-building")
	time.Sleep(20 * time.Second)
	w.shut()
	w.keep("mask")
	w.ctl("signals C1=sine,3e3,1,0") // it fails
	w.keep("mask-fail")
	w.ctl("signals C1=sine,1e3,1,0")
	w.enter(touchui.Scope)
	w.tap("tools", tools)
	w.at(w.view("tools", 1), "time.zoom", "row", 0)
	w.keep("zoom-tools")
	w.tap("tools", tools)
	w.keep("zoom")
	w.setRow("time.zoom", 1)
	w.tap("tools", tools)
	w.at(w.view("tools", 1), "hd.focus", "row", 0)
	w.keep("focus")
}

// types sets every trigger type of a page of the list by finger and reads it back, then keeps its
// pages: a type that the board refuses would show here.
// TRLC-LINKS: REQ-HD-014, REQ-HD-017
func (w *touchWalk) types(page int) {
	const onePage = 12
	r, _ := w.sheetRow("trig.type")
	w.h.check("types", len(r.Options) >= 15, "%d types", len(r.Options))
	if page > 1 { // from the last of the page before, as after its walk
		w.setRow("trig.type", r.Options[(page-1)*onePage-1].Value)
	}
	w.head(touchui.HeadTrigger)
	for i, o := range r.Options {
		w.at(w.view("trigger", 1), "trig.type", "row", 0)
		if i/onePage+1 != page {
			continue
		}
		names := func(p int) *touchui.View {
			list := touchui.Control{Row: "types", Kind: touchui.Choice}
			for _, x := range r.Options[(p-1)*onePage : min(p*onePage, len(r.Options))] {
				list.Options = append(list.Options, x.Text)
			}
			v := &touchui.View{State: touchui.State{Drawer: true, On: w.state.On}}
			v.Drawer.Rows = []touchui.Control{list}
			for h := list.Height(); h < touchui.DrawerRows-1; h++ {
				v.Drawer.Rows = append(v.Drawer.Rows, touchui.Control{Kind: touchui.Text})
			}
			v.Drawer.Rows = append(v.Drawer.Rows, touchui.Control{Kind: touchui.More})
			return v
		}
		if i%onePage == 0 && page > 1 { // it opens where the chosen one is
			w.at(names(page-1), "", "page", 0)
		}
		if i%onePage == 0 {
			w.keep(fmt.Sprintf("types-%d", page))
		}
		w.at(names(page), "types", "pick", i%onePage+1)
		name := strings.NewReplacer("/", "", " ", "", "²", "2").Replace(strings.ToLower(o.Text))
		ok := w.until(func() bool { return w.value("trig.type") == float64(o.Value) })
		w.h.check("type-"+name, ok, "the scope has type %g, tapped %d", w.value("trig.type"), o.Value)
		w.keep("type-" + name)
	}
}
