// ENGMODEL-OWNER-UNIT: FU-HD-SIM

package main

import (
	"context"
	"fmt"
	"image"
	"net/http"
	"os"
	"path/filepath"
	"slices"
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

// touchGUIStep is one change of the layout: where a finger taps, or the
// colours' mode that is set, and what is written to MAP 0x0FF then.
type touchGUIStep struct {
	name  string
	tap   image.Point
	mode  int // sys.mode, with no tap
	blank []int
	plane bool // the plane shows through the plot afterwards
	left  int  // the plot's right edge
}

// The places are touchui.LayoutOf's.
var touchGUISteps = []touchGUIStep{
	{"drawer", image.Pt(116, 565), 0, nil, true, 823},
	{"drawer-closed", image.Pt(116, 565), 0, nil, true, 1019},
	{"light", image.Point{}, 1, []int{1}, false, 1019},
	{"light-drawer", image.Pt(116, 565), 0, nil, false, 823},
	{"light-drawer-closed", image.Pt(116, 565), 0, nil, false, 1019},
	{"dark", image.Point{}, 0, []int{0}, true, 1019},
	{"focus", image.Pt(976, 565), 0, []int{1}, false, 1024},
	{"focus-left", image.Pt(874, 25), 0, []int{0}, true, 1019},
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
		if s.tap == (image.Point{}) {
			res := u.setRow("sys.mode", s.mode)
			u.h.check(s.name+"-set", res.OK, "sys.mode %d: %+v", s.mode, res)
		} else {
			u.tapAt(s.tap)
		}
		time.Sleep(3 * time.Second)
		u.look(s.name, on, s.plane, s.left)
	}
	// Three fingers at once on three cells do nothing (REQ-DSO-405).
	u.ctl("mark " + touchMark("three"))
	u.touchpath(3, [4]int{116, 565, 116, 565}, [4]int{348, 565, 348, 565}, [4]int{976, 565, 976, 565})
	time.Sleep(3 * time.Second)
	u.look("three", on, true, 1019)
	u.ctl("mark touchgui: end")
}

// look dumps fb0 and, with the layout on, checks where the plane shows
// through: the plot up to column left, and nothing else.
// TRLC-LINKS: REQ-HD-014, REQ-HD-018
func (u *uiRig) look(name string, on, plane bool, left int) {
	img, rep := u.shot("touchgui-" + name + ".png")
	if !u.h.check(name+"-shot", img != nil, "fb0 dumped: %s", rep) || !on {
		return
	}
	plot := image.Rect(19, 50, left, 530)
	wrong := 0
	for y := range 600 {
		for x := range 1024 {
			if through := img.NRGBAAt(x, y).A == 0; through != (plane && image.Pt(x, y).In(plot)) {
				wrong++
			}
		}
	}
	u.h.check(name+"-plane", wrong == 0, "the plane shows through %v: %v; %d pixels wrong", plot, plane, wrong)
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
