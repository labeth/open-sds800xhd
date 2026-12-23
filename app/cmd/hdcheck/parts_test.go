// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/render"
	"github.com/labeth/open-sds800xhd/app/hdguard"
	"github.com/labeth/open-sds800xhd/app/internal/panel"
)

func ev(typ, code uint16, v int32) []byte {
	b := make([]byte, inputEventSize)
	binary.LittleEndian.PutUint64(b, 100)
	binary.LittleEndian.PutUint64(b[8:], 250_000)
	binary.LittleEndian.PutUint16(b[16:], typ)
	binary.LittleEndian.PutUint16(b[18:], code)
	binary.LittleEndian.PutUint32(b[20:], uint32(v))
	return b
}

func feedAll(d *touchDecoder, evs ...[]byte) (last touchReport) {
	for _, e := range evs {
		if r, ok := d.feed(e); ok {
			last = r
		}
	}
	return last
}

// TRLC-LINKS: REQ-HD-020
func TestTouchDecoder(t *testing.T) {
	d := newTouchDecoder()
	r := feedAll(d,
		ev(evAbs, absMTSlot, 0), ev(evAbs, absMTID, 7), ev(evAbs, absMTX, 100), ev(evAbs, absMTY, 200),
		ev(evAbs, absMTSlot, 1), ev(evAbs, absMTID, 8), ev(evAbs, absMTX, 300), ev(evAbs, absMTY, 400), ev(evSyn, synReport, 0))
	if len(r.Contacts) != 2 || r.Contacts[1] != (contact{1, 8, 300, 400}) || r.Protocol != protoB || r.T.UnixMilli() != 100250 {
		t.Errorf("slots: %+v", r)
	}
	r = feedAll(d, ev(evAbs, absMTSlot, 0), ev(evAbs, absMTID, -1), ev(evSyn, synReport, 0))
	if len(r.Contacts) != 1 || r.Contacts[0].ID != 8 || r.Dropped {
		t.Errorf("lifted: %+v", r)
	}
	r = feedAll(d, ev(evAbs, absMTSlot, 70), ev(evAbs, absMTID, 9), ev(evAbs, absMTX, 1), ev(evSyn, synReport, 0))
	if len(r.Contacts) != 1 || r.Contacts[0] != (contact{1, 8, 300, 400}) {
		t.Errorf("a slot that cannot be: %+v", r)
	}
	r = feedAll(newTouchDecoder(), ev(evAbs, absMTX, 10), ev(evAbs, absMTY, 20), ev(evSyn, synMT, 0),
		ev(evAbs, absMTX, 30), ev(evAbs, absMTY, 40), ev(evSyn, synMT, 0), ev(evSyn, synReport, 0))
	if len(r.Contacts) != 2 || r.Contacts[1].X != 30 || r.Protocol != protoA {
		t.Errorf("lists: %+v", r)
	}
	r = feedAll(newTouchDecoder(), ev(evSyn, synMT, 0), ev(evAbs, absMTX, 10), ev(evAbs, absMTY, 20), ev(evAbs, absMTID, 5), ev(evSyn, synMT, 0),
		ev(evSyn, synReport, 0))
	if len(r.Contacts) != 1 || r.Contacts[0].ID != 5 || r.Protocol != protoA {
		t.Errorf("a list with ids: %+v", r)
	}
	r = feedAll(newTouchDecoder(), ev(evKey, btnTouch, 1), ev(evAbs, absX, 5), ev(evAbs, absY, 6), ev(evSyn, synReport, 0))
	if len(r.Contacts) != 1 || r.Contacts[0].Y != 6 || r.Protocol != protoS {
		t.Errorf("single: %+v", r)
	}
}

// After lost events nothing counts until the report's end, and the driver
// says what is down.
// TRLC-LINKS: REQ-HD-020, REQ-HD-019
func TestTouchDecoderLosesEvents(t *testing.T) {
	down := [][]byte{
		ev(evAbs, absMTSlot, 0), ev(evAbs, absMTID, 7), ev(evAbs, absMTX, 100), ev(evAbs, absMTY, 200),
		ev(evAbs, absMTSlot, 1), ev(evAbs, absMTID, 8), ev(evAbs, absMTX, 300), ev(evAbs, absMTY, 400), ev(evSyn, synReport, 0),
	}
	d := newTouchDecoder()
	feedAll(d, down...)
	d.again = func() ([]panel.Slot, int, bool) {
		return []panel.Slot{{ID: -1}, {ID: 8, X: 310, Y: 410}, {ID: 9, X: 5, Y: 6}}, 2, true
	}
	r := feedAll(d, ev(evSyn, synDrop, 0), ev(evAbs, absMTX, 999), ev(evSyn, synReport, 0))
	if !r.Dropped || r.Unread || !slices.Equal(r.Contacts, []contact{{1, 8, 310, 410}, {2, 9, 5, 6}}) {
		t.Errorf("read again: %+v", r)
	}
	r = feedAll(d, ev(evAbs, absMTID, -1), ev(evSyn, synReport, 0))
	if r.Dropped || !slices.Equal(r.Contacts, []contact{{1, 8, 310, 410}}) {
		t.Errorf("the next events are not for the driver's slot: %+v", r)
	}
	d = newTouchDecoder()
	feedAll(d, down...)
	if r = feedAll(d, ev(evSyn, synDrop, 0), ev(evSyn, synReport, 0)); !r.Dropped || !r.Unread || len(r.Contacts) != 0 {
		t.Errorf("not read again: %+v", r)
	}
}

// A held pad passes its reports on later, and none before.
// TRLC-LINKS: REQ-HD-020
func TestTouchPadHolds(t *testing.T) {
	rd, wr, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	p := &touchPad{ch: make(chan touchReport, 8)}
	const hold = 300 * time.Millisecond
	start := time.Now()
	p.Hold(hold)
	done := make(chan struct{})
	go func() { defer close(done); p.read(int(rd.Fd()), func(string, ...any) {}) }()
	for _, b := range [][]byte{ev(evAbs, absMTSlot, 0), ev(evAbs, absMTID, 7), ev(evSyn, synReport, 0)} {
		if _, err := wr.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	r := <-p.ch
	if took := time.Since(start); took < hold || len(r.Contacts) != 1 {
		t.Errorf("after %v: %+v", took, r)
	}
	if err := wr.Close(); err != nil {
		t.Fatal(err)
	}
	<-done
	if _, open := <-p.ch; open {
		t.Error("the channel stays open")
	}
	_ = rd.Close()
}

// TRLC-LINKS: REQ-HD-020
func TestRenamed(t *testing.T) {
	a, b, c := contact{0, 1, 100, 100}, contact{1, 2, 300, 100}, contact{2, 3, 500, 100}
	at := func(c contact, slot, id int) contact { c.Slot, c.ID = slot, id; return c }
	for name, x := range map[string]struct {
		before, after []contact
		want          int
	}{
		"nothing":            {[]contact{a, b, c}, []contact{a, b, c}, 0},
		"the first lifts":    {[]contact{a, b, c}, []contact{b, c}, 0},
		"all move down":      {[]contact{a, b, c}, []contact{at(b, 0, 1), at(c, 1, 2)}, 2},
		"a new number":       {[]contact{a, b}, []contact{a, at(b, 1, 9)}, 1},
		"another slot":       {[]contact{a, b}, []contact{a, at(b, 0, 2)}, 1},
		"one lands far away": {[]contact{a}, []contact{a, b}, 0},
		"one lands close by": {[]contact{a}, []contact{a, {1, 2, 120, 100}}, 0},
		"a quick finger":     {[]contact{a}, []contact{{0, 1, 250, 100}}, 0},
	} {
		if n := renamed(x.before, x.after); n != x.want {
			t.Errorf("%s: %d, want %d", name, n, x.want)
		}
	}
}

// TRLC-LINKS: REQ-HD-020
func TestInputNode(t *testing.T) {
	const list = "N: Name=\"gpio-keys\"\nH: Handlers=event0\n\nN: Name=\"goodix-ts\"\nH: Handlers=mouse0 event3 \n"
	if n, err := inputNode(list, touchName); err != nil || n != "/dev/input/event3" {
		t.Errorf("%q, %v", n, err)
	}
	if _, err := inputNode(list, "other"); err == nil {
		t.Error("found a device that is not there")
	}
}

// TRLC-LINKS: REQ-HD-020
func TestPresses(t *testing.T) {
	p := newPresses(2)
	touch := func(x int, down bool) hal.InputEvent {
		return hal.InputEvent{Kind: hal.TouchEvent, TouchX: x, TouchY: 560, Down: down}
	}
	if a := p.take(key(2)); a != noAnswer {
		t.Errorf("a key without a button answers %d", a)
	}
	if a := p.take(key(1)); a != 1 {
		t.Errorf("key: %d", a)
	}
	p.take(touch(30, true))
	if a := p.take(touch(900, false)); a != noAnswer {
		t.Errorf("sliding off answers %d", a)
	}
	p.take(touch(900, true))
	if a := p.take(touch(900, false)); a != 1 {
		t.Errorf("button: %d", a)
	}
}

// Every letter of the pages is in every face, and no page's text runs off
// the screen or into its buttons.
// TRLC-LINKS: REQ-HD-020
func TestPagesFit(t *testing.T) {
	if len(faces) != 8 {
		t.Fatalf("%d faces", len(faces))
	}
	for name, f := range faces {
		for _, r := range "Az09 ·×µ−–" {
			if _, ok := f.g[r]; !ok {
				t.Errorf("%s has no %q", name, r)
			}
		}
	}
	for _, s := range textSizes {
		h := faces[s.face].g['H'].h
		if h < s.cap-1 || h > s.cap+1 {
			t.Errorf("%s: a capital is %d px, the design says %d", s.face, h, s.cap)
		}
		if w := width(s.face, s.line); w > 900 {
			t.Errorf("%q is %d px", s.line, w)
		}
	}
	f := &watchedScope{fakeScope: newFake(), t: t, dir: os.Getenv("HDCHECK_PAGES")}
	r := newRunner(t.Context(), f, newReport("test"), fast, false, func() {}, nil)
	r.pace.answer, r.answer = time.Second, time.Second
	r.hasSig, r.set, r.sig = true, setup{Channels: []int{0}, VoltsDiv: 1, OffsetV: -1.5, TdivS: signalTdiv}, square{high: 60, low: 420}
	t.Run("touch", func(t *testing.T) { // the pages between the exercises
		opened, done := watchPages(r), make(chan struct{})
		go func() { defer close(done); r.checkTouch(&result{ID: "U4"}) }()
		f.useTouch(t, touchCase{most: 10, jitter: 1}, opened)
		<-done
		r.opened = func() {}
	})
	t.Run("last button", func(t *testing.T) { f.owner(t, lastButton); r.checkText(&result{ID: "U5"}) })
	t.Run("first button", func(t *testing.T) { f.owner(t, firstButton); r.run(nil) })
	if f.shows < 20 {
		t.Errorf("only %d pages", f.shows)
	}
	f.watch(r, summary(r.rep, "/mnt/usb/open-captures/hdcheck-20260101-000000.zip"))
}

// watchedScope checks every page put up: the rightmost columns stay free
// of text, which is how a line that is too long shows.
type watchedScope struct {
	*fakeScope
	t   *testing.T
	dir string
	n   int
}

func (w *watchedScope) watch(r *runner, p page) {
	r.show(p)
}

func (w *watchedScope) Show(c *render.Image32) error {
	for y := range 540 {
		if col := c.At(1021, y); col == colText && !image.Pt(1021, y).In(undoRect) { // the mark in Undo's corner
			w.t.Errorf("page %d: text at the right edge, row %d", w.n, y)
			break
		}
	}
	if w.dir != "" { // the pages as pictures, to look at
		if f, err := os.Create(filepath.Join(w.dir, "page-"+time.Now().Format("150405.000")+".png")); err == nil {
			img := image.NewRGBA(screenRect)
			for i := 0; i < len(c.Pix); i += 4 {
				img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.Pix[i+2], c.Pix[i+1], c.Pix[i], c.Pix[i+3]
			}
			_ = png.Encode(f, img)
			_ = f.Close()
		}
	}
	w.n++
	return w.fakeScope.Show(c)
}

// TRLC-LINKS: REQ-HD-020
func TestOnlySet(t *testing.T) {
	if s, err := onlySet("u1, Z"); err != nil || !s["U1"] || !s["Z"] || len(s) != 2 {
		t.Errorf("%v, %v", s, err)
	}
	if _, err := onlySet("U99"); err == nil {
		t.Error("an unknown check is accepted")
	}
}

// TRLC-LINKS: REQ-HD-020
func TestOpenFirmwareIsFound(t *testing.T) {
	dir := t.TempDir()
	add := func(pid, cmd string) {
		if err := os.MkdirAll(filepath.Join(dir, pid), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, pid, "cmdline"), []byte(cmd), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	add("12", "/usr/bin/siglent/main.app\x00")
	add("13", hdguard.OpenDir+"/hdcheck\x00-auto\x00")
	if p := openFirmware(dir); p != "" {
		t.Errorf("found %q", p)
	}
	add("14", hdguard.OpenDir+"/bin/app\x00")
	if p := openFirmware(dir); p == "" {
		t.Error("the open firmware is not found")
	}
}

// The result goes to the stick, and without one to p12 through the guard.
// TRLC-LINKS: REQ-HD-020
func TestStore(t *testing.T) {
	root, usb, old := t.TempDir(), t.TempDir(), stick
	restore, err := hdguard.FS.SetRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { restore(); stick = old })
	stick = func() (string, error) { return filepath.Join(usb, "open-captures"), nil }
	rep := newReport("test")
	to, err := saveReport(rep, "a.zip")
	if err != nil || !strings.HasPrefix(to, usb) {
		t.Fatalf("%q, %v", to, err)
	}
	if _, err := os.Stat(to + ".new"); err == nil {
		t.Error("the temporary file stays")
	}
	stick = func() (string, error) { return "", nil }
	if to, err = saveReport(rep, "a.zip"); err != nil || to != filepath.Join(hdguard.FS.Root(), "open", "log", "a.zip") {
		t.Fatalf("%q, %v", to, err)
	}
	if _, err := os.Stat(to); err != nil {
		t.Error(err)
	}
}

// The worker's part of TestGuardian: this test binary run again.
// TRLC-LINKS: REQ-HD-020
func TestHelperWorker(t *testing.T) {
	how := os.Getenv("HDCHECK_HELPER")
	if how == "" {
		t.Skip("only as TestGuardian's child")
	}
	send := messages(pipeTo(3))
	send(msgBeat)
	switch how {
	case "untouched":
		os.Exit(1)
	case "good":
		send(msgTaken)
		send(msgRestored)
		os.Exit(0)
	case "dies":
		send(msgTaken)
		_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
	case "forgets":
		send(msgTaken)
		os.Exit(3)
	case "hangs":
		send(msgTaken)
		time.Sleep(time.Minute)
	case "endless":
		send(msgTaken)
		for {
			send(msgBeat)
			time.Sleep(20 * time.Millisecond)
		}
	}
}

// TRLC-LINKS: REQ-HD-020
func TestGuardian(t *testing.T) {
	for _, c := range []struct {
		how, why string
		code     int
	}{
		{"good", "", 0},
		{"untouched", "", 1},
		{"dies", "the program died", 1},
		{"forgets", "without putting", 3},
		{"hangs", "hung", 1},
		{"endless", "too long", 1},
	} {
		t.Run(c.how, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestHelperWorker$")
			cmd.Env = append(os.Environ(), "HDCHECK_HELPER="+c.how)
			got := ""
			l := limits{silent: 5 * time.Second, total: 8 * time.Second, grace: time.Second}
			if c.how == "hangs" {
				l.silent = 2 * time.Second
			}
			code, err := supervise(cmd, l, func(why string) { got += why })
			if err != nil || code != c.code {
				t.Errorf("code %d, want %d; %v", code, c.code, err)
			}
			if c.why == "" && got != "" || !strings.Contains(got, c.why) {
				t.Errorf("recovery %q, want %q", got, c.why)
			}
		})
	}
}
