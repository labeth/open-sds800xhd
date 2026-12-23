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
	"strconv"
	"strings"
	"time"

	"github.com/labeth/open-sds800xhd/sim/harness"
)

const touchGUIFile = "touchgui-host.txt"

// The touchgui area: fingers, keys and knobs on the scope's screen as one
// would use them. The plane's registers are written as the layout needs, 804
// columns never.
// TRLC-LINKS: REQ-HD-014, REQ-HD-017, REQ-HD-018, REQ-HD-019
func init() {
	register(area{
		name: "touchgui", title: "the screen under fingers: the settings, and the plane under the picture",
		runs: func(e *env) []harness.Spec {
			return []harness.Spec{{
				Name: e.prefix + "touchgui", Secs: 240, SimdArgs: signals, Ports: true,
				App: e.app, Hook: e.hook, GuestBoot: e.guestBoot, Host: touchGUIHost,
			}}
		},
		check: func(_ *env, runs []*harness.Run) []harness.Result {
			return checkTouchGUI(runs[0])
		},
	})
}

// touchGUIStep is one thing done to the scope, and what comes of it: what is written to MAP 0x0FF, where the plane shows through, and a
// setting read over SCPI.
type touchGUIStep struct {
	name  string
	do    func(u *uiRig)
	blank []int
	plane bool // the plane shows through the plot afterwards
	left  int  // the plot's right edge
	ask   string
	want  float64
}

// tapping is a tap, and dragging a finger's way in ten steps.
func tapping(x, y int) func(u *uiRig) {
	return func(u *uiRig) { u.tapAt(image.Pt(x, y)) }
}

func dragging(x0, y0, x1, y1 int) func(u *uiRig) {
	return func(u *uiRig) { u.touchpath(10, [4]int{x0, y0, x1, y1}) }
}

// pressing is keys, a second apart.
func pressing(keys ...string) func(u *uiRig) {
	return func(u *uiRig) {
		for _, k := range keys {
			u.ctl(k)
			time.Sleep(time.Second)
		}
	}
}

func colours(mode int) func(u *uiRig) {
	return func(u *uiRig) {
		res := u.setRow("sys.mode", mode)
		u.h.check("colours", res.OK, "sys.mode %d: %+v", mode, res)
	}
}

const (
	keyTouch  = "key 5 3"
	scaleAsk  = ":CHAN1:SCAL?"
	offsetAsk = ":CHAN1:OFFS?"
)

// The session: fingers, keys and knobs as one would use them. The places are
// touchui.LayoutOf's, for CH1 alone at 1 V/div.
var touchGUISteps = []touchGUIStep{
	{"drawer", tapping(60, 565), nil, true, 823, "", 0},
	{"scale", tapping(1000, 127), nil, true, 823, scaleAsk, 2}, // the first row's more
	{"scale-back", tapping(844, 127), nil, true, 823, scaleAsk, 1},
	{"cut", tapping(770, 75), []int{1}, false, 823, "", 0}, // the last two divisions
	{"drawer-closed", tapping(60, 565), []int{0}, true, 1019, "", 0},
	{"position", dragging(9, 290, 9, 350), nil, true, 1019, offsetAsk, -1},
	{"undo", tapping(994, 25), nil, true, 1019, offsetAsk, 0},
	{"knob", pressing("key 0 0 1"), nil, true, 1019, "", 0},
	{"knob-undone", tapping(994, 25), nil, true, 1019, scaleAsk, 1},
	{"light", colours(1), []int{1}, false, 1019, "", 0},
	{"light-drawer", tapping(60, 565), nil, false, 823, "", 0},
	{"light-drawer-closed", tapping(60, 565), nil, false, 1019, "", 0},
	{"dark", colours(0), []int{0}, true, 1019, "", 0},
	{"focus", func(u *uiRig) { // tapped twice
		time.Sleep(time.Second)
		u.tapAt(image.Pt(400, 420))
		time.Sleep(120 * time.Millisecond)
		u.tapAt(image.Pt(400, 420))
	}, []int{1}, false, 1024, "", 0},
	{"focus-left", tapping(871, 25), []int{0}, true, 1019, "", 0},
	// Two fingers part along the time axis: the time/div gets finer. Software
	// draws the record of the old one, stretched, until new ones come steadily.
	{"pinch", func(u *uiRig) { u.touchpath(10, [4]int{480, 300, 350, 300}, [4]int{540, 300, 670, 300}) }, []int{1, 0}, true, 1019, "TDIV?", 50e-9},
	{"pinch-undone", tapping(994, 25), []int{1, 0}, true, 1019, "TDIV?", 200e-9},
	{"locked", func(u *uiRig) { // Tools stay closed
		pressing(keyTouch)(u)
		tapping(976, 565)(u)
	}, nil, true, 1019, "", 0},
	{"free", pressing(keyTouch), nil, true, 1019, "", 0},
	// Three fingers at once on three cells do nothing (REQ-DSO-405).
	{"three", func(u *uiRig) {
		u.touchpath(3, [4]int{60, 565, 60, 565}, [4]int{348, 565, 348, 565}, [4]int{976, 565, 976, 565})
	}, nil, true, 1019, "", 0},
}

func touchMark(name string) string { return "touchgui: " + name + "." }

// touchGUIHost makes the steps and looks at fb0 after each.
// TRLC-LINKS: REQ-HD-014, REQ-HD-018, REQ-HD-019
func touchGUIHost(ctx context.Context, dir string) {
	f, err := os.Create(filepath.Join(dir, touchGUIFile)) //nolint:gosec // G304: the run's own directory
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	u := &uiRig{ctx: ctx, dir: dir, h: hostLog{f}, cl: &http.Client{Timeout: 10 * time.Second}}
	if !u.h.check("serving", u.until(func() bool { return u.panel().Workspace != "" }), "the app's UI model answered") {
		return
	}
	time.Sleep(5 * time.Second) // the first records and pictures
	u.look("start", true, 1019)
	for _, s := range touchGUISteps {
		u.ctl("mark " + touchMark(s.name))
		s.do(u)
		time.Sleep(3 * time.Second)
		u.look(s.name, s.plane, s.left)
		if s.ask != "" {
			got, ok := u.scpiUntil(s.ask, func(r string) bool {
				v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimRight(strings.TrimSpace(r), "VS")), 64)
				return err == nil && math.Abs(v-s.want) <= .03*math.Abs(s.want)
			})
			u.h.check(s.name+"-set", ok, "%s %s, want %g", s.ask, got, s.want)
		}
	}
	u.ctl("mark touchgui: end")
}

// look dumps fb0 and keeps the page's picture of the screen, traces and all.
// The plane is to show through most of the plot up to column left, less what
// stands on it, and nothing else.
// TRLC-LINKS: REQ-HD-014, REQ-HD-018
func (u *uiRig) look(name string, plane bool, left int) {
	plot := image.Rect(19, 50, left, 530)
	var img *image.NRGBA
	var rep string
	var share float64
	var outside int
	settled := func() bool {
		if img, rep = u.shot("touchgui-" + name + ".png"); img == nil {
			return false
		}
		share, outside = throughPlane(img, plot)
		return outside == 0 && (plane && share > .9 || !plane && share == 0)
	}
	ok := settled()
	for n := 0; !ok && n < 5; n++ { // a dump can fall into the copying of a picture
		time.Sleep(time.Second)
		ok = settled()
	}
	pic, err := u.screenPNG(filepath.Join(u.dir, "shots", "screen-"+name+".png"))
	holes := 0
	if err == nil {
		for i := 3; i < len(pic.Pix); i += 4 {
			if pic.Pix[i] != 0xFF {
				holes++
			}
		}
	}
	u.h.check(name+"-screen", err == nil && holes == 0, "the page's picture, traces and all: %v, %d pixels left out", err, holes)
	if !u.h.check(name+"-shot", img != nil, "fb0 dumped: %s", rep) {
		return
	}
	u.h.check(name+"-plane", ok, "the plane is to show in %v: %v; it does in %.3f of it, and in %d pixels beside it", plot, plane, share, outside)
}

// throughPlane is the share of plot in which img lets the plane through, and
// how many pixels do so beside it.
// TRLC-LINKS: REQ-HD-014, REQ-HD-018
func throughPlane(img *image.NRGBA, plot image.Rectangle) (share float64, outside int) {
	inside := 0
	for y := range 600 {
		for x := range 1024 {
			switch {
			case img.NRGBAAt(x, y).A != 0:
			case image.Pt(x, y).In(plot):
				inside++
			default:
				outside++
			}
		}
	}
	return float64(inside) / float64(plot.Dx()*plot.Dy()), outside
}

// checkTouchGUI checks the writes to the plane's registers of one run.
// TRLC-LINKS: REQ-HD-014, REQ-HD-017, REQ-HD-018
func checkTouchGUI(r *harness.Run) []harness.Result {
	res := hostResultsOf(r, "touchgui", touchGUIFile)
	if r.Log == nil {
		return append(res, harness.Fail("touchgui", "log", "no device model log"))
	}
	add := func(c string, ok bool, format string, a ...any) {
		res = append(res, harness.Result{Area: "touchgui", Case: c, Pass: ok, Detail: fmt.Sprintf(format, a...)})
	}
	valuesOf := func(ws []harness.RegWrite, idx int) (out []int) {
		for _, w := range ws {
			if w.Reg.Index == idx {
				out = append(out, int(w.Val))
			}
		}
		return out
	}
	all := mapWrites(r.Log.Events)
	add("no-narrow-plane", !slices.Contains(valuesOf(all, 0x0C4), 804), "MAP 0x0C4: %v", valuesOf(all, 0x0C4))
	for _, s := range touchGUISteps {
		ws := mapWrites(r.Log.Window(touchMark(s.name), "touchgui: "))
		blank, cols := valuesOf(ws, 0x0FF), valuesOf(ws, 0x0C4)
		add("writes-"+s.name, slices.Equal(blank, s.blank) && len(cols) == 0, "MAP 0x0FF %v, want %v; 0x0C4 %v", blank, s.blank, cols)
	}
	return res
}
