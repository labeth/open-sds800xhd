// ENGMODEL-OWNER-UNIT: FU-HD-SCOPEBOARD
package scopeboard

import (
	"fmt"
	"image"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/render"
	"github.com/labeth/open-dso-core/uimodel/touchui"
	"github.com/labeth/open-sds800xhd/app/internal/acq"
	hwboard "github.com/labeth/open-sds800xhd/app/internal/board"
	"github.com/labeth/open-sds800xhd/app/internal/mmio"
	"github.com/labeth/open-sds800xhd/app/internal/mmio/mmiotest"
	"github.com/labeth/open-sds800xhd/app/internal/platform"
)

// planeBoard is a board on register blocks that only remember.
// TRLC-LINKS: REQ-HD-018
func planeBoard(open bool) *Board {
	b := New(&platform.Log{})
	b.id = platform.Identity{Channels: 4, BandwidthMHz: 200}
	b.regs = &hwboard.Board{ACQ: mmio.NewPlane("acq", mmiotest.New()), MAP: mmio.NewPlane("map", mmiotest.New())}
	b.eng = acq.New(b.regs, noSPI{}, b.id, nil, func(string, ...any) {})
	if open {
		b.open = &openBackend{}
	}
	return b
}

// planeRig is a board whose plane writes and pictures come in one list, in
// the order they happen.
type planeRig struct {
	t     *testing.T
	b     *Board
	s     *TouchScreen
	log   []string
	seen  string // what the next picture is called
	blank bool
	cols  uint16
	pic   planeShape // what the picture on the panel needs
	next  planeShape
}

type planeFB struct {
	r    *planeRig
	back []byte
}

// TRLC-LINKS: REQ-HD-018
func (f *planeFB) Back() []byte { return f.back }

// TRLC-LINKS: REQ-HD-018
func (f *planeFB) Stride() int { return 4096 }

// TRLC-LINKS: REQ-HD-018
func (f *planeFB) Present() error {
	f.r.pic = f.r.next
	f.r.log = append(f.r.log, f.r.seen)
	f.r.check()
	return nil
}

// check is the rule of REQ-HD-018: a plane that is seen is the picture's.
// TRLC-LINKS: REQ-HD-018
func (r *planeRig) check() {
	r.t.Helper()
	if r.blank {
		return
	}
	if r.pic.hidden || r.pic.narrow != (r.cols == 804) {
		r.t.Fatalf("a plane of %d columns under a picture for %+v: %v", r.cols, r.pic, r.log)
	}
}

// TRLC-LINKS: REQ-HD-018
func newPlaneRig(t *testing.T, facts touchui.Board) *planeRig {
	t.Helper()
	b := planeBoard(false)
	r := &planeRig{t: t, b: b, cols: 1000}
	b.facts = facts
	b.eng.Map.PixelMapping()
	b.eng.Map.ShowWaveforms(true)
	b.regs.MAP.SetTrace(func(_ string, idx int, v uint16) {
		switch idx {
		case 0x0FF:
			r.blank = v != 0
			r.log = append(r.log, map[bool]string{true: "blank", false: "show"}[r.blank])
		case 0x0C4:
			r.cols = v
			r.log = append(r.log, strconv.Itoa(int(v)))
			if v == 804 && !facts.NarrowPlane {
				t.Fatal("804 columns on a board that is not known to draw them")
			}
		default:
			r.log = append(r.log, fmt.Sprintf("MAP %#03x = %d", idx, v))
		}
		r.check()
	})
	r.s = &TouchScreen{b: b, fb: &planeFB{r: r, back: make([]byte, 4096*600)}, img: render.NewImage32(&render.Metrics1024x600, hal.ARGB8888), wait: func(time.Duration) {
		if !r.blank {
			t.Fatal("waits before the plane is blank")
		}
		r.log = append(r.log, "wait")
	}}
	return r
}

// show draws the pictures of state st until none is asked for, and returns
// what happened.
// TRLC-LINKS: REQ-HD-018
func (r *planeRig) show(name string, st touchui.State) []string {
	r.t.Helper()
	st.Board = r.b.TouchFacts()
	f := touchui.LayoutOf(st)
	r.log, r.seen = nil, name
	r.next, _ = shapeOf(&f)
	for i := 0; ; i++ {
		r.s.Begin(&f)
		img := r.s.Canvas()
		if under := img.Under(); (under == f.Plot) != (f.Traces == touchui.ByFPGA) || f.Traces != touchui.ByFPGA && !under.Empty() {
			r.t.Fatalf("%s: the plane shows through %v, the plot is %v drawn by %d", name, under, f.Plot, f.Traces)
		}
		again, err := r.s.Show(&f)
		if err != nil {
			r.t.Fatalf("%s: %v", name, err)
		}
		if !again {
			break
		}
		if i == 3 {
			r.t.Fatalf("%s: never at rest: %v", name, r.log)
		}
	}
	if r.blank != (f.Traces != touchui.ByFPGA) {
		r.t.Fatalf("%s: traces by %d and the plane is blank: %v", name, f.Traces, r.blank)
	}
	return r.log
}

var channels = [4]bool{true, true}

// The order of the plane's writes and the pictures for the changes of the
// design's section 19, on a scope as it ships and on one that can squeeze.
// TRLC-LINKS: REQ-HD-017, REQ-HD-018
func TestPlaneAndPictureOrder(t *testing.T) {
	scope := touchui.State{On: channels}
	drawer, day, focus := scope, scope, scope
	drawer.Drawer, day.OwnColours, focus.Focus = true, true, true
	dayDrawer := drawer
	dayDrawer.OwnColours = true
	panned := drawer
	panned.Panned = true
	for _, c := range []struct {
		name  string
		facts touchui.Board
		steps []touchui.State
		want  [][]string
	}{
		{
			"as it ships",
			provenFacts(),
			[]touchui.State{scope, drawer, scope, day, dayDrawer, scope, focus, scope, drawer, panned, drawer},
			[][]string{
				{"p0"},
				{"p1"}, // still: the plane stays, the drawer covers it
				{"p2"},
				{"blank", "wait", "p3"},
				{"p4"},
				{"p5", "show"},
				{"blank", "wait", "p6"},
				{"p7", "show"},
				{"p8"},
				{"blank", "wait", "p9"},
				{"p10", "show"},
			},
		},
		{
			"NarrowPlane",
			touchui.Board{NarrowPlane: true},
			[]touchui.State{scope, drawer, scope, drawer, dayDrawer, day, scope},
			[][]string{
				{"p0"},
				{"blank", "wait", "p1", "804", "p1", "show"},
				{"blank", "wait", "p2", "1000", "p2", "show"},
				{"blank", "wait", "p3", "804", "p3", "show"},
				{"blank", "wait", "p4"},
				{"p5"}, // hidden: its width waits until it is seen
				{"p6", "1000", "p6", "show"},
			},
		},
		{
			"FastTraces",
			touchui.Board{FastTraces: true},
			[]touchui.State{scope, drawer, scope},
			[][]string{{"p0"}, {"blank", "wait", "p1"}, {"p2", "show"}},
		},
	} {
		r := newPlaneRig(t, c.facts)
		for i, st := range c.steps {
			if got := r.show(fmt.Sprintf("p%d", i), st); !slices.Equal(got, c.want[i]) {
				t.Errorf("%s, step %d: %v, want %v", c.name, i, got, c.want[i])
			}
		}
	}
}

// eachState calls f with every state of the layout that differs in what the
// plane can depend on.
// TRLC-LINKS: REQ-HD-018
func eachState(f func(touchui.State)) {
	for n := range 5 << 8 {
		bit := func(i int) bool { return n>>i&1 != 0 }
		f(touchui.State{
			Workspace: touchui.Workspace(n >> 8), Drawer: bit(0), Focus: bit(1), Zoom: bit(2), Print: bit(3),
			Panned: bit(4), Extra: bit(5), OwnColours: bit(6), Fit: touchui.DrawerFit(n >> 7 & 1), On: channels,
		})
	}
}

// From any state to any other, with each of the four pairs of facts, and with
// a PL reload in between: a plane that is seen is always the picture's, it is
// seen exactly where the FPGA draws, and 804 is never written without the
// fact. A picture that changes nothing writes nothing.
// TRLC-LINKS: REQ-HD-017, REQ-HD-018
func TestPlaneInEveryState(t *testing.T) {
	var all []touchui.State
	eachState(func(s touchui.State) { all = append(all, s) })
	for n := range 4 {
		facts := touchui.Board{NarrowPlane: n&1 != 0, FastTraces: n&2 != 0}
		r := newPlaneRig(t, facts)
		rnd := rand.New(rand.NewPCG(uint64(n), 18))
		narrow := false
		for i := range 1200 {
			st := all[rnd.IntN(len(all))]
			if rnd.IntN(40) == 0 { // the start-up runs again and hides the layer
				r.b.eng.Map.ShowWaveforms(false)
				r.b.eng.Map.PixelMapping()
				r.b.eng.Map.ShowWaveforms(true)
			}
			if rnd.IntN(40) == 0 {
				r.next = planeShape{hidden: true}
				r.seen = "black"
				r.s.Blank()
				if !r.blank {
					t.Fatal("a black screen with a plane")
				}
			}
			r.show(strconv.Itoa(i), st)
			if got := r.show("again", st); !slices.Equal(got, []string{"again"}) {
				t.Fatalf("%+v shown twice: %v", st, got)
			}
			narrow = narrow || r.cols == 804
		}
		if narrow != facts.NarrowPlane {
			t.Errorf("%+v: 804 columns seen: %v", facts, narrow)
		}
	}
}

// The facts are false until the owner's unit check says otherwise.
// TRLC-LINKS: REQ-HD-017
func TestFactsAreNotProven(t *testing.T) {
	if f := New(nil).TouchFacts(); f != (touchui.Board{}) {
		t.Errorf("%+v: name the result file of hdcheck in the commit, and change this test", f)
	}
}

// A frame that the plane cannot show is refused, and blank, whoever made it.
// TRLC-LINKS: REQ-HD-017, REQ-HD-018
func TestPlaneRefuses(t *testing.T) {
	good := touchui.LayoutOf(touchui.State{On: channels})
	change := func(f func(*touchui.Frame)) touchui.Frame { g := good; f(&g); return g }
	r := newPlaneRig(t, touchui.Board{})
	for name, f := range map[string]touchui.Frame{
		"narrow without the fact": change(func(f *touchui.Frame) { f.Plot.Max.X, f.DivPx = 823, 80.4 }),
		"another width":           change(func(f *touchui.Frame) { f.DivPx = 90 }),
		"panned":                  change(func(f *touchui.Frame) { f.From = 1.96 }),
		"another place":           change(func(f *touchui.Frame) { f.Plot = f.Plot.Add(image.Pt(1, 0)) }),
		"lower":                   change(func(f *touchui.Frame) { f.Plot.Max.Y -= 100 }),
	} {
		r.next = planeShape{hidden: true}
		r.s.Begin(&f)
		if _, err := r.s.Show(&f); err == nil || !r.blank {
			t.Errorf("%s: %v, blank %v", name, err, r.blank)
		}
		if _, err := r.s.Show(&f); err != nil {
			t.Errorf("%s: told twice", name)
		}
	}
	r.b.regs.MAP.SetTrace(nil)
	if err := r.b.setNarrow(true); err == nil || r.b.regs.MAP.Shadow(0x0C4) != 1000 {
		t.Errorf("setNarrow: %v, columns %d", err, r.b.regs.MAP.Shadow(0x0C4))
	}
}

// Outside hdcheck one place can write the narrow width, behind the fact.
// TRLC-LINKS: REQ-HD-017
func TestOnePlaceWritesTheNarrowWidth(t *testing.T) {
	uses := map[string][]string{}
	words := map[string]*regexp.Regexp{
		"804":           regexp.MustCompile(`\b(804|0x324)\b`),
		"narrowColumns": regexp.MustCompile(`\bnarrowColumns\b`),
		"Narrow(":       regexp.MustCompile(`\.Narrow\(`),
		"MAP 0x0C4":     regexp.MustCompile(`(?i)(mp|MAP)\.Set\(0x0?C4`),
	}
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() && d.Name() == "hdcheck" {
			if err == nil {
				err = fs.SkipDir
			}
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for l := range strings.Lines(string(src)) {
			code, _, _ := strings.Cut(l, "//")
			for name, re := range words {
				if re.MatchString(code) {
					uses[name] = append(uses[name], filepath.Base(p)+": "+strings.TrimSpace(code))
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]string{
		"804":           {"plane.go: narrowColumns = 804", "touchplane.go: case w == 804:"},
		"narrowColumns": {"plane.go: narrowColumns = 804", "plane.go: return narrowColumns"},
		"Narrow(":       {"touchplane.go: b.eng.Map.Narrow(on)"},
		"MAP 0x0C4": {
			"mapengine.go: mp.Set(0x0C4, m.plane.columns())", "plane.go: m.mp.Set(0x0C4, l.columns())",
			"plane.go: m.mp.Set(0x0C4, 0x1E0)", "plane.go: m.mp.Set(0x0C4, l.columns())",
		},
	} {
		if !slices.Equal(uses[name], want) {
			t.Errorf("%s:\n%s\nwant\n%s", name, strings.Join(uses[name], "\n"), strings.Join(want, "\n"))
		}
	}
}

// A steady picture allocates nothing on its way to the panel, a change of the
// plane neither.
// TRLC-LINKS: REQ-HD-018
func TestTouchScreenAllocatesNothing(t *testing.T) {
	b := planeBoard(false)
	s := &TouchScreen{b: b, fb: quietFB(make([]byte, 4096*600)), img: render.NewImage32(&render.Metrics1024x600, hal.ARGB8888), wait: func(time.Duration) {}}
	scope, day := touchui.LayoutOf(touchui.State{On: channels}), touchui.LayoutOf(touchui.State{On: channels, OwnColours: true})
	if n := testing.AllocsPerRun(20, func() {
		for _, f := range []*touchui.Frame{&scope, &scope, &day} {
			s.Begin(f)
			if _, err := s.Show(f); err != nil {
				t.Error(err)
			}
		}
	}); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

type quietFB []byte

// TRLC-LINKS: REQ-HD-018
func (f quietFB) Back() []byte { return f }

// TRLC-LINKS: REQ-HD-018
func (quietFB) Stride() int { return 4096 }

// TRLC-LINKS: REQ-HD-018
func (quietFB) Present() error { return nil }

// The open image has no plane: its pictures touch no map register.
// TRLC-LINKS: REQ-HD-018
func TestTouchScreenWithoutPlane(t *testing.T) {
	b := planeBoard(true)
	if b.HasPlane() {
		t.Fatal("the open image has a plane")
	}
	b.regs.MAP.SetTrace(func(_ string, idx int, v uint16) { t.Errorf("MAP %#x = %d", idx, v) })
	s := &TouchScreen{b: b, fb: quietFB(make([]byte, 4096*600)), img: render.NewImage32(&render.Metrics1024x600, hal.ARGB8888), wait: time.Sleep}
	f := touchui.LayoutOf(touchui.State{On: channels, OwnColours: true})
	s.Begin(&f)
	if _, err := s.Show(&f); err != nil {
		t.Error(err)
	}
	s.Blank()
}
