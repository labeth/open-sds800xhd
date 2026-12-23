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

// The touchgui area: the touch layout behind its switch. The same fingers
// touch the same places of the app twice, as it ships and with the switch on.
// As it ships the plane's registers are left alone; with the switch on they
// are written as the layout needs, 804 columns never.
// TRLC-LINKS: REQ-HD-014, REQ-HD-017, REQ-HD-018, REQ-HD-019
func init() {
	register(area{
		name: "touchgui", title: "the touch layout: switched off nothing changes, switched on the plane follows it",
		runs: func(e *env) []harness.Spec {
			run := func(name, boot string, on bool) harness.Spec {
				return harness.Spec{
					Name: e.prefix + name, Secs: 240, SimdArgs: signals, Ports: true,
					App: e.app, Hook: e.hook, GuestBoot: filepath.Join(e.root, "sim", boot),
					Host: func(ctx context.Context, dir string) { touchGUIHost(ctx, dir, on) },
				}
			}
			return []harness.Spec{run("touchgui-off", "guest-boot.sh", false), run("touchgui-on", "guest-boot-touch.sh", true)}
		},
		check: func(_ *env, runs []*harness.Run) []harness.Result {
			return append(checkTouchGUI(runs[0], false), checkTouchGUI(runs[1], true)...)
		},
	})
}

// touchGUIStep is one thing done to the scope, and what comes of it with the
// layout on: what is written to MAP 0x0FF, where the plane shows through, and a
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
func touchGUIHost(ctx context.Context, dir string, on bool) {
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
	u.look("start", on, true, 1019)
	for _, s := range touchGUISteps {
		u.ctl("mark " + touchMark(s.name))
		s.do(u)
		time.Sleep(3 * time.Second)
		u.look(s.name, on, s.plane, s.left)
		if on && s.ask != "" {
			got, ok := u.scpiUntil(s.ask, func(r string) bool {
				v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimRight(r, "V")), 64)
				return err == nil && math.Abs(v-s.want) < .03
			})
			u.h.check(s.name+"-set", ok, "%s %s, want %g", s.ask, got, s.want)
		}
	}
	u.ctl("mark touchgui: end")
}

// look dumps fb0 and keeps the page's picture of the screen, traces and all.
// With the layout on it checks where the plane shows through: most of the plot
// up to column left, less what stands on it, and nothing else.
// TRLC-LINKS: REQ-HD-014, REQ-HD-018
func (u *uiRig) look(name string, on, plane bool, left int) {
	img, rep := u.shot("touchgui-" + name + ".png")
	if on {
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
	}
	if !u.h.check(name+"-shot", img != nil, "fb0 dumped: %s", rep) || !on {
		return
	}
	plot := image.Rect(19, 50, left, 530)
	inside, outside := 0, 0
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
	share := float64(inside) / float64(plot.Dx()*plot.Dy())
	u.h.check(name+"-plane", outside == 0 && (plane && share > .9 || !plane && inside == 0),
		"the plane is to show in %v: %v; it does in %.3f of it, and in %d pixels beside it", plot, plane, share, outside)
}

// checkTouchGUI checks the writes to the plane's registers of one run.
// TRLC-LINKS: REQ-HD-014, REQ-HD-017, REQ-HD-018
func checkTouchGUI(r *harness.Run, on bool) []harness.Result {
	name := map[bool]string{false: "off/", true: "on/"}[on]
	var res []harness.Result
	for _, h := range hostResultsOf(r, "touchgui", touchGUIFile) {
		h.Case = name + h.Case
		res = append(res, h)
	}
	if r.Log == nil {
		return append(res, harness.Fail("touchgui", name+"log", "no device model log"))
	}
	add := func(c string, ok bool, format string, a ...any) {
		res = append(res, harness.Result{Area: "touchgui", Case: name + c, Pass: ok, Detail: fmt.Sprintf(format, a...)})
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
		want := s.blank
		if !on {
			want = nil
		}
		ws := mapWrites(r.Log.Window(touchMark(s.name), "touchgui: "))
		blank, cols := valuesOf(ws, 0x0FF), valuesOf(ws, 0x0C4)
		add("writes-"+s.name, slices.Equal(blank, want) && len(cols) == 0, "MAP 0x0FF %v, want %v; 0x0C4 %v", blank, want, cols)
	}
	logs, _ := filepath.Glob(r.File("usr/open/log/app*.log"))
	said := strings.Contains(r.Console, "touch layout on")
	for _, l := range logs {
		b, _ := os.ReadFile(l) //nolint:gosec // G304: the run's own log
		said = said || strings.Contains(string(b), "touch layout on")
	}
	add("switch", said == on, "the app says that the touch layout is on: %v", said)
	return res
}
