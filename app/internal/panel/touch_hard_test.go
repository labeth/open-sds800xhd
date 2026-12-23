// ENGMODEL-OWNER-UNIT: FU-HD-PANEL

package panel

import (
	"image"
	"math/rand/v2"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/labeth/open-dso-core/uimodel/gesture"
)

// The streams here are made up, as no unit's have been recorded: what a
// driver, a controller or a cable could do wrong, and what must hold anyway.

// deskRig is a reader on a kernel, with a clock of its own, and what takes the
// contacts: the taker, and the touch layout's recogniser over a plot full of
// targets.
type deskRig struct {
	k    *kernel
	q    *Contacts
	r    *touchReader
	tk   *taker
	rec  *gesture.Fingers
	now  time.Time
	told time.Time
	busy bool // a gesture is under way
}

// TRLC-LINKS: REQ-HD-019
func newDeskRig(tb testing.TB) *deskRig {
	tb.Helper()
	d := &deskRig{k: newKernel(64), q: newContacts(), tk: &taker{t: tb}, rec: gesture.New()}
	d.r = newTouchReader(d.k, d.q, nil)
	d.now = d.r.base.Add(time.Second)
	d.r.now = func() time.Time { return d.now }
	return d
}

// targets are a plot with a grip and a key beside it.
// TRLC-LINKS: REQ-HD-019
func targets() []gesture.Target {
	return []gesture.Target{
		{ID: "key", R: image.Rect(900, 0, 1024, 600), Area: gesture.Button},
		{ID: "grip", R: image.Rect(300, 200, 360, 260), Area: gesture.Grip},
		{ID: "plot", R: image.Rect(0, 0, 900, 600), Area: gesture.Plot},
	}
}

// drain takes the contacts as the layout's controller does.
// TRLC-LINKS: REQ-HD-019
func (d *deskRig) drain() {
	var buf [16]gesture.Contact
	var evs []gesture.Event
	for {
		n, reset := d.q.Take(buf[:])
		if reset {
			d.tk.down = [maxContacts]bool{}
			d.tk.resets++
			evs = d.rec.Reset(d.told, evs[:0])
			d.see(evs)
		}
		for _, c := range buf[:n] {
			d.tk.contact(c)
			d.told = c.T
			if !c.At.In(image.Rect(0, 0, panelW, panelH)) {
				d.tk.t.Fatalf("a contact beside the panel: %+v", c)
			}
			evs = d.rec.Contact(c, targets(), evs[:0])
			d.see(evs)
		}
		if n == 0 {
			return
		}
	}
}

// see follows whether a gesture is under way: every start needs an end.
// TRLC-LINKS: REQ-HD-019
func (d *deskRig) see(evs []gesture.Event) {
	for _, e := range evs {
		switch e.Kind { //nolint:exhaustive // the others neither begin nor end one
		case gesture.DragStart, gesture.PinchStart:
			d.busy = true
		case gesture.DragEnd, gesture.PinchEnd, gesture.Cancel:
			d.busy = false
		}
	}
}

// rest is d in which nothing comes: the reader looks after the contacts every
// silentFor, as run has it do.
// TRLC-LINKS: REQ-HD-019
func (d *deskRig) rest(long time.Duration) {
	for end := d.now.Add(long); d.now.Before(end); {
		d.now = d.now.Add(silentFor)
		d.r.check()
	}
	d.drain()
}

// TRLC-LINKS: REQ-HD-019
func (d *deskRig) put(evs ...raw) {
	d.k.put(evs...)
	pass(d.tk.t, d.r, d.k)
	d.drain()
}

// A lift that never came, without any word of lost events: the driver is asked
// after a second's silence and the finger ends. One that does rest stays.
// TRLC-LINKS: REQ-HD-019
func TestALostLiftEnds(t *testing.T) {
	d := newDeskRig(t)
	d.put(append(d.k.land(0, 320, 230), d.k.land(1, 700, 300)...)...)
	d.k.lift(0) // the driver knows, and said nothing
	d.rest(2 * silentFor)
	if d.tk.down != [maxContacts]bool{1: true} {
		t.Fatalf("down: %v", d.tk.down)
	}
	d.put(d.k.touch(1, d.k.id[1], 710, 300)...) // the slot events are for is known again
	if d.tk.at[1] != image.Pt(710, 300) {
		t.Errorf("the finger that stayed: %v", d.tk.at[1])
	}
}

// A contact that the driver itself has for ever ends after restsMax, a drag of
// it too, and gives nothing more until another finger comes. A finger that
// moves now and then stays.
// TRLC-LINKS: REQ-HD-019
func TestAStuckContactEnds(t *testing.T) {
	d := newDeskRig(t)
	d.put(d.k.land(3, 320, 230)...)
	for i := range int32(4) {
		d.put(d.k.touch(3, d.k.id[3], 320+20*i, 230)...)
	}
	if !d.busy {
		t.Fatal("no drag began")
	}
	d.rest(restsMax - 2*silentFor)
	if !d.tk.down[3] {
		t.Fatal("a finger that rests was given up too early")
	}
	d.put(d.k.touch(3, d.k.id[3], 400, 230)...)
	d.rest(restsMax - 2*silentFor)
	if !d.tk.down[3] {
		t.Fatal("a finger that moved was given up")
	}
	d.rest(3 * silentFor)
	if d.tk.down[3] || d.busy {
		t.Fatalf("a stuck contact is held: down %v, a gesture under way %v", d.tk.down[3], d.busy)
	}
	d.put(d.k.touch(3, d.k.id[3], 500, 230)...)
	d.rest(2 * silentFor)
	if d.tk.down[3] {
		t.Error("the stuck contact came back with a move")
	}
	d.put(d.k.land(3, 320, 230)...)
	if !d.tk.down[3] {
		t.Error("the next finger in its place is not seen")
	}
	d.put(d.k.lift(3)...)
}

// The same for a finger in a slot that only counts, which three would cancel
// every gesture with, and for drivers without slots.
// TRLC-LINKS: REQ-HD-019
func TestStuckContactsOfOtherKinds(t *testing.T) {
	for name, evs := range map[string][]raw{
		"a slot that only counts": {slot(12), track(5), mtx(10), mty(10), syn},
		"listed":                  {mtx(100), mty(100), mt, btn(1), syn},
		"single":                  {{evAbs, absX, 10}, {evAbs, absY, 10}, btn(1), syn},
	} {
		d := newDeskRig(t)
		d.k.noMT = true
		d.r = newTouchReader(d.k, d.q, nil)
		d.r.now = func() time.Time { return d.now }
		for _, e := range evs {
			d.r.take(wire(e, monotonic()))
		}
		d.drain()
		if d.tk.down == [maxContacts]bool{} {
			t.Fatalf("%s: nothing is down", name)
		}
		d.rest(restsMax + 2*silentFor)
		if d.tk.down != [maxContacts]bool{} {
			t.Errorf("%s: down for ever: %v", name, d.tk.down)
		}
	}
}

// Places that cannot be are the nearest on the panel; reports without their
// SYN_REPORT go into the next one, and a landing and lift between two of them
// is none.
// TRLC-LINKS: REQ-HD-019
func TestImpossiblePlacesAndMissingReports(t *testing.T) {
	runSteps(t, []step{
		{"far out", []raw{slot(0), track(1), mtx(1 << 30), mty(-1 << 31), btn(1), syn}, "+0@1023,0"},
		{"negative", []raw{mtx(-5), mty(1<<31 - 1), syn}, "~0@0,599"},
		{"two moves in one report", []raw{mtx(50), mty(60), mtx(70), mty(80), syn}, "~0@70,80"},
		{"a second finger's report without its end, then the first lifts", []raw{slot(1), track(2), mtx(500), mty(300), slot(0), track(-1), syn}, "-0@70,80 +1@500,300"},
		{"a tap between two reports", []raw{slot(2), track(3), track(-1), syn}, ""},
		{"a hundred reports of nothing", append(make([]raw, 100), syn), ""},
		{"lifts", []raw{slot(1), track(-1), btn(0), syn}, "-1@500,300"},
	})
	runSteps(t, []step{
		{"listed, far out", []raw{mtx(1 << 30), mty(9999), mt, btn(1), syn}, "+0@1023,599"},
		{"forty listed at once", append(many(40), syn), "~0@1023,599 +1@0,0"},
	}[:1])
}

// many is a protocol A list of n contacts.
// TRLC-LINKS: REQ-HD-019
func many(n int) (evs []raw) {
	for i := range int32(n) {
		evs = append(evs, mtx(i*20), mty(i*10), mt)
	}
	return evs
}

// flood is a device that never stops: it always has a full read of moves,
// landings and lifts.
type flood struct {
	mu    sync.Mutex
	n     int32
	reads int
	stop  bool
}

// TRLC-LINKS: REQ-HD-019
func (f *flood) Wait(time.Duration) bool { return true }

// TRLC-LINKS: REQ-HD-019
func (f *flood) Ioctl(uint32, []int32) error { return syscall.ENOTTY }

// TRLC-LINKS: REQ-HD-019
func (f *flood) Read(b []byte) (n int, _ error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.stop {
		return 0, os.ErrClosed
	}
	f.reads++
	for f.n++; n+5*eventLen <= len(b); f.n++ {
		for _, e := range []raw{slot(f.n % 10), track(f.n%7 - 1), mtx(f.n * 7 % 1024), mty(f.n * 3 % 600), syn} {
			n += copy(b[n:], wire(e, 0))
		}
	}
	return n, nil
}

// A flood of events, taken slowly or fast, leaves the taker sound, the queue
// bounded and no contact down once it ends.
// TRLC-LINKS: REQ-HD-019
func TestFlood(t *testing.T) {
	f := &flood{}
	p := New(func(uint32) {}, nil)
	q := p.TakeContacts()
	p.startTouch(once(f), func(string, ...any) {})
	tk := &taker{t: t}
	takes := 0
	for end := time.Now().Add(300 * time.Millisecond); time.Now().Before(end); takes++ {
		var buf [16]gesture.Contact
		n, reset := q.Take(buf[:]) // never until it is empty: it may never be
		if reset {
			tk.down = [maxContacts]bool{}
		}
		for _, c := range buf[:n] {
			tk.contact(c)
		}
		if takes%64 == 0 {
			time.Sleep(time.Millisecond) // a picture is drawn
		}
	}
	f.mu.Lock()
	f.stop = true
	reads := f.reads
	f.mu.Unlock()
	if reads < 10 || takes < 10 {
		t.Fatalf("%d reads, %d takes: someone waited for the other", reads, takes)
	}
	waitFor(t, "every contact's end", func() bool { tk.drain(q); return tk.resets > 0 && tk.down == [maxContacts]bool{} })
}

// waitFor waits for ok.
// TRLC-LINKS: REQ-HD-019
func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s: not in 20 s", what)
		}
	}
}

// The touch screen vanishes under a finger, stays away, comes back under
// another node, and vanishes again: its contacts end, the keys' stream is not
// touched, and the next device's fingers are followed. A reader that keeps
// failing the same way is not logged each time.
// TRLC-LINKS: REQ-HD-019
func TestTheDeviceComesBack(t *testing.T) {
	var mu sync.Mutex
	var logged []string
	opens, shuts := 0, 0
	devs := make(chan chanDev, 4)
	open := func() (evdev, func(), error) {
		mu.Lock()
		defer mu.Unlock()
		opens++
		select {
		case d := <-devs:
			return d, func() { mu.Lock(); shuts++; mu.Unlock() }, nil
		default:
			return nil, nil, os.ErrNotExist
		}
	}
	p := New(func(uint32) {}, nil)
	q := p.TakeContacts()
	first, second := chanDev{make(chan []byte)}, chanDev{make(chan []byte)}
	devs <- first
	p.startTouch(open, func(f string, _ ...any) {
		mu.Lock()
		logged = append(logged, strings.TrimSpace(f))
		mu.Unlock()
	})
	tk := &taker{t: t}
	down := func(n int) func() bool { return func() bool { tk.drain(q); return tk.down[n] } }
	first.say(slot(2), track(1), mtx(10), mty(20), syn)
	waitFor(t, "the finger", down(2))
	close(first.c)
	waitFor(t, "its end", func() bool { return !down(2)() })
	if err := p.SetLamps(nil); err != nil { // the panel's lock is free
		t.Error(err)
	}
	p.forgetTouch() // switched off with no device there
	waitFor(t, "two tries", func() bool { mu.Lock(); defer mu.Unlock(); return opens >= 3 })
	devs <- second
	second.say(track(1), mtx(30), mty(40), syn)
	waitFor(t, "the new device's finger", down(0))
	close(second.c)
	waitFor(t, "its end", func() bool { return !down(0)() })
	mu.Lock()
	defer mu.Unlock()
	if len(logged) > 5 { // lost, no node, back, lost, no node
		t.Errorf("%d lines logged: %q", len(logged), logged)
	}
	if shuts != 2 {
		t.Errorf("%d of 2 devices closed", shuts)
	}
}

// emptyDev is ready and gives nothing, at once and for ever.
type emptyDev struct{ chanDev }

// TRLC-LINKS: REQ-HD-019
func (emptyDev) Read([]byte) (int, error) { return 0, nil }

// TRLC-LINKS: REQ-HD-019
func (emptyDev) Wait(time.Duration) bool { return true }

// A device that is always ready and gives nothing is a failed one, and does not
// spin the processor until then.
// TRLC-LINKS: REQ-HD-019
func TestEmptyReadsFail(t *testing.T) {
	start := time.Now()
	r := newTouchReader(emptyDev{}, newContacts(), nil)
	if err := r.run(); err == nil {
		t.Fatal("no error")
	}
	if d := time.Since(start); d < emptyReads*5*time.Millisecond {
		t.Errorf("%d reads in %v", emptyReads, d)
	}
}

// Any mixture of it all: random fingers, lost lifts, cut and mixed reports,
// silences. At the end, all lifted and a while later, nothing is down and no
// gesture is under way.
// TRLC-LINKS: REQ-HD-019
func TestRoughStreams(t *testing.T) {
	for seed := range uint64(200) {
		rnd := rand.New(rand.NewPCG(seed, 5))
		d := newDeskRig(t)
		for range 200 {
			n := rnd.IntN(maxContacts + 3)
			x, y := int32(rnd.IntN(1400)-200), int32(rnd.IntN(900)-150)
			var evs []raw
			switch {
			case d.k.id[n] < 0:
				evs = d.k.land(n, x, y)
			case rnd.IntN(3) == 0:
				evs = d.k.lift(n)
			default:
				evs = d.k.touch(n, d.k.id[n], x, y)
			}
			switch rnd.IntN(12) {
			case 0: // lost without a word
			case 1: // cut short
				d.put(evs[:rnd.IntN(len(evs)+1)]...)
			case 2: // without its end
				for _, e := range evs {
					d.r.take(wire(e, d.k.at))
				}
			case 3:
				d.rest(time.Duration(1+rnd.IntN(3)) * silentFor)
			default:
				d.put(evs...)
			}
			d.now = d.now.Add(time.Duration(rnd.IntN(40)) * time.Millisecond)
		}
		for n := range d.k.id {
			d.k.lift(n)
		}
		d.rest(2 * silentFor)
		if d.tk.down != [maxContacts]bool{} || d.busy {
			t.Fatalf("seed %d: down %v, a gesture under way %v", seed, d.tk.down, d.busy)
		}
	}
}

// FuzzTouch feeds any bytes as events, torn, out of order and of every
// protocol: nothing panics, the contacts' news make sense, and no finger stays
// down once the device is quiet and asked.
// TRLC-LINKS: REQ-HD-019
func FuzzTouch(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11})
	f.Add([]byte{4, 7, 5, 100, 6, 100, 0, 0, 3, 1, 4, 8, 0, 0, 4, 255, 0, 0})
	f.Add([]byte{5, 1, 6, 1, 1, 0, 0, 0, 2, 0, 5, 1, 0, 0, 7, 1, 0, 0, 12, 9})
	f.Fuzz(func(t *testing.T, b []byte) {
		k := newKernel(64)
		k.noMT = len(b)%2 == 0
		q := newContacts()
		r := newTouchReader(k, q, nil)
		tk := &taker{t: t}
		at := monotonic()
		for i := 0; i+1 < len(b); i += 2 {
			v := int32(int8(b[i+1]))
			e := []raw{
				syn, mt, dropped, slot(v), track(v), mtx(v * 9), mty(v * 5), btn(v & 1),
				{evAbs, absX, v * 9},
				{evAbs, absY, v * 5},
				{evSyn, 1, v},
				{evKey, uint16(b[i+1]), v},
			}
			op := int(b[i]) % (len(e) + 3)
			switch {
			case op < len(e):
				r.take(wire(e[op], at+time.Duration(v)*time.Second))
			case op == len(e): // torn
				r.take(wire(raw{evAbs, absMTX, v}, at)[:1+int(b[i+1])%(eventLen-1)])
			case op == len(e)+1:
				tk.drain(q)
			default:
				r.Forget()
			}
		}
		tk.drain(q)
		for n := range r.s.told {
			if r.s.told[n].on && !tk.down[n] {
				t.Fatalf("the reader has contact %d down, the taker not", n)
			}
		}
		// the kernel has no finger down: once asked, neither has the taker
		r.take(append(wire(dropped, at), wire(syn, at)...))
		tk.drain(q)
		if tk.down != [maxContacts]bool{} {
			t.Fatalf("left down: %v", tk.down)
		}
	})
}
