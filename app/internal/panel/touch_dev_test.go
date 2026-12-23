// ENGMODEL-OWNER-UNIT: FU-HD-PANEL
package panel

import (
	"encoding/binary"
	"errors"
	"image"
	"math/rand/v2"
	"os"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/uimodel/gesture"
)

// wire is an event as the kernel writes it, stamped at.
// TRLC-LINKS: REQ-HD-019
func wire(e raw, at time.Duration) []byte {
	b := make([]byte, eventLen)
	le := binary.LittleEndian
	le.PutUint64(b, uint64(at/time.Second))
	le.PutUint64(b[8:], uint64(at%time.Second/time.Microsecond))
	le.PutUint16(b[16:], e.typ)
	le.PutUint16(b[18:], e.code)
	le.PutUint32(b[20:], uint32(e.val))
	return b
}

// kernel is an evdev node of protocol B as Linux has it: an axis is sent only
// when it changes, a full queue is thrown away behind a SYN_DROPPED, and the
// slots can be read. Its fingers are the truth the reader is held to.
type kernel struct {
	room   int // events the queue holds
	q      [][]byte
	last   int // the slot named last
	id     [16]int32
	x, y   [16]int32
	next   int32
	at     time.Duration
	noMT   bool   // it does not answer EVIOCGMTSLOTS
	onRead func() // runs once, between two requests of a re-read
	clock  int32
	drops  int
}

// TRLC-LINKS: REQ-HD-019
func newKernel(room int) *kernel {
	k := &kernel{room: room, at: monotonic()}
	for i := range k.id {
		k.id[i] = -1
	}
	return k
}

// TRLC-LINKS: REQ-HD-019
func (k *kernel) put(evs ...raw) {
	evs = append(evs, syn)
	k.at += time.Microsecond
	if len(k.q)+len(evs) > k.room {
		k.q = [][]byte{wire(dropped, k.at), wire(syn, k.at)}
		k.drops++
		return
	}
	for _, e := range evs {
		k.q = append(k.q, wire(e, k.at))
	}
}

// touch sets finger n's slot: id -1 lifts it.
// TRLC-LINKS: REQ-HD-019
func (k *kernel) touch(n int, id, x, y int32) []raw {
	var evs []raw
	if k.id[n] == id && k.x[n] == x && k.y[n] == y {
		return nil
	}
	if k.last != n {
		evs = append(evs, slot(int32(n)))
		k.last = n
	}
	if k.id[n] != id {
		evs = append(evs, track(id))
	}
	if k.x[n] != x {
		evs = append(evs, mtx(x))
	}
	if k.y[n] != y {
		evs = append(evs, mty(y))
	}
	k.id[n], k.x[n], k.y[n] = id, x, y
	return evs
}

// TRLC-LINKS: REQ-HD-019
func (k *kernel) land(n int, x, y int32) []raw {
	k.next++
	return k.touch(n, k.next, x, y)
}

// TRLC-LINKS: REQ-HD-019
func (k *kernel) lift(n int) []raw { return k.touch(n, -1, k.x[n], k.y[n]) }

// TRLC-LINKS: REQ-HD-019
func (k *kernel) Ready() bool { return len(k.q) > 0 }

// TRLC-LINKS: REQ-HD-019
func (k *kernel) Read(b []byte) (int, error) {
	n := 0
	for len(k.q) > 0 && n+eventLen <= len(b) {
		n += copy(b[n:], k.q[0])
		k.q = k.q[1:]
	}
	if n == 0 {
		return 0, syscall.ENODEV
	}
	return n, nil
}

// TRLC-LINKS: REQ-HD-019
func (k *kernel) Ioctl(req uint32, b []int32) error {
	if f := k.onRead; f != nil && req != evioSClockID {
		k.onRead = nil
		f()
	}
	switch req {
	case evioSClockID:
		k.clock = b[0]
	case evioGAbsSlot:
		b[0], b[1], b[2] = int32(k.last), 0, int32(len(k.id)-1)
	case evioGMTSlots | uint32(4*(1+maxSlots))<<16:
		if k.noMT {
			return syscall.EINVAL
		}
		switch b[0] {
		case absMTTrackID:
			copy(b[1:], k.id[:])
		case absMTX:
			copy(b[1:], k.x[:])
		case absMTY:
			copy(b[1:], k.y[:])
		}
	default:
		return syscall.ENOTTY
	}
	return nil
}

// taker follows the contacts as the recogniser would and complains about
// what cannot be.
type taker struct {
	t      testing.TB
	down   [maxContacts]bool
	at     [maxContacts]image.Point
	last   time.Time
	resets int
}

// TRLC-LINKS: REQ-HD-019
func (k *taker) contact(c gesture.Contact) {
	k.t.Helper()
	if c.ID < 0 || c.ID >= maxContacts {
		k.t.Fatalf("contact number %d", c.ID)
	}
	if c.T.Before(k.last) {
		k.t.Fatalf("contact %+v is before the last one, %v", c, k.last)
	}
	k.last = c.T
	switch {
	case !c.Down && !k.down[c.ID]:
		k.t.Fatalf("an end of contact %d, which is not down", c.ID)
	case !c.Down && c.Began:
		k.t.Fatalf("an end that begins: %+v", c)
	case c.Began && k.down[c.ID]:
		k.t.Fatalf("contact %d lands and is down: its end is missing", c.ID)
	}
	k.down[c.ID], k.at[c.ID] = c.Down, c.At
}

// TRLC-LINKS: REQ-HD-019
func (k *taker) drain(q *Contacts) {
	k.t.Helper()
	var buf [7]gesture.Contact // smaller than a report can be
	for {
		n, reset := q.Take(buf[:])
		if reset {
			k.down = [maxContacts]bool{}
			k.resets++
		}
		for _, c := range buf[:n] {
			k.contact(c)
		}
		if n == 0 {
			return
		}
	}
}

// pass gives the reader what waits in the kernel.
// TRLC-LINKS: REQ-HD-019
func pass(tb testing.TB, r *touchReader, k *kernel) {
	tb.Helper()
	for k.Ready() {
		n, err := r.dev.Read(r.buf[:])
		if err != nil {
			tb.Fatal(err)
		}
		r.take(r.buf[:n])
	}
}

// however the fingers move and the reader and the taker are held up, both
// know in the end which fingers are down and where, and every contact's news
// make sense on the way.
// TRLC-LINKS: REQ-HD-019
func TestReaderFollowsTheKernel(t *testing.T) {
	dropsSeen, resetsSeen := 0, 0
	for seed := range uint64(300) {
		rnd := rand.New(rand.NewPCG(seed, 11))
		k := newKernel(24 + rnd.IntN(60))
		q := newContacts()
		r := newTouchReader(k, q, nil)
		tk := &taker{t: t}
		late := 6 // a taker that is late, or so late that the queue fills
		if seed%3 == 0 {
			late = 90
		}
		for range 400 {
			var evs []raw
			for range 1 + rnd.IntN(4) {
				n := rnd.IntN(maxContacts)
				x, y := int32(rnd.IntN(1024)), int32(rnd.IntN(600))
				switch {
				case k.id[n] < 0:
					evs = append(evs, k.land(n, x, y)...)
				case rnd.IntN(4) == 0:
					evs = append(evs, k.lift(n)...)
				case rnd.IntN(8) == 0: // another finger in the slot at once
					evs = append(evs, k.land(n, x, y)...)
				default:
					evs = append(evs, k.touch(n, k.id[n], x, y)...)
				}
			}
			k.put(evs...)
			if rnd.IntN(4) > 0 {
				pass(t, r, k)
			}
			if rnd.IntN(late) == 0 {
				tk.drain(q)
			}
		}
		pass(t, r, k)
		tk.drain(q)
		dropsSeen += k.drops
		resetsSeen += tk.resets
		for n := range maxContacts {
			// After a reset a finger that rests is not known, until it lifts.
			if tk.down[n] && k.id[n] < 0 || !tk.down[n] && k.id[n] >= 0 && tk.resets == 0 {
				t.Fatalf("seed %d: contact %d down %v, its finger %v", seed, n, tk.down[n], k.id[n] >= 0)
			}
			if tk.down[n] && apart(tk.at[n], image.Pt(int(k.x[n]), int(k.y[n]))) >= moveMinPx {
				t.Fatalf("seed %d: contact %d at %v, its finger at %d,%d", seed, n, tk.at[n], k.x[n], k.y[n])
			}
		}
		var evs []raw
		for n := range maxContacts {
			evs = append(evs, k.lift(n)...)
		}
		k.put(evs...)
		pass(t, r, k)
		tk.drain(q)
		if tk.down != [maxContacts]bool{} {
			t.Fatalf("seed %d: all fingers lifted, down: %v", seed, tk.down)
		}
	}
	if dropsSeen == 0 || resetsSeen == 0 {
		t.Error("a queue never overflowed: the test tests nothing")
	}
	t.Logf("%d overflows, %d resets", dropsSeen, resetsSeen)
}

// TRLC-LINKS: REQ-HD-019
func sayAll(ch []gesture.Contact) []string {
	var out []string
	for _, c := range ch {
		out = append(out, say(touchEvent(c, c.Down)))
	}
	return out
}

// TRLC-LINKS: REQ-HD-019
func takeAll(q *Contacts) ([]string, bool) {
	var buf [queueLen]gesture.Contact
	n, reset := q.Take(buf[:])
	return sayAll(buf[:n]), reset
}

// After an overflow the slots are read again: a finger that lifted ends, one
// that stayed goes on under its number, a new one is found but not landing.
// TRLC-LINKS: REQ-HD-019
func TestReaderReadsTheSlotsAgain(t *testing.T) {
	k := newKernel(32)
	q := newContacts()
	r := newTouchReader(k, q, nil)
	if k.clock != clockMonotonic {
		t.Errorf("the event clock is %d", k.clock)
	}
	k.put(append(k.land(0, 100, 100), k.land(1, 600, 300)...)...)
	pass(t, r, k)
	if got, _ := takeAll(q); !slices.Equal(got, []string{"+0@100,100", "+1@600,300"}) {
		t.Fatal(got)
	}
	k.put(k.lift(0)...)
	k.put(k.land(2, 50, 500)...)
	for i := range int32(20) {
		k.put(k.touch(1, k.id[1], 610+i, 300)...)
	}
	if k.drops == 0 {
		t.Fatal("no overflow")
	}
	pass(t, r, k)
	if got, reset := takeAll(q); reset || !slices.Equal(got, []string{"-0@100,100", "~1@629,300", "~2@50,500"}) {
		t.Errorf("after the overflow: %v, reset %v", got, reset)
	}
	k.put(k.touch(2, k.id[2], 90, 500)...) // the slot events are for is known again
	k.put(k.lift(1)...)
	k.put(k.lift(2)...)
	pass(t, r, k)
	if got, _ := takeAll(q); !slices.Equal(got, []string{"~2@90,500", "-1@629,300", "-2@90,500"}) {
		t.Errorf("and then: %v", got)
	}
}

// overflow is a kernel with one finger down whose queue has overflown.
// TRLC-LINKS: REQ-HD-019
func overflow(t *testing.T) (*kernel, *Contacts, *touchReader) {
	t.Helper()
	k := newKernel(32)
	q := newContacts()
	r := newTouchReader(k, q, nil)
	k.put(k.land(0, 100, 100)...)
	pass(t, r, k)
	takeAll(q)
	for i := range int32(20) {
		k.put(k.touch(0, k.id[0], 200+i, 100)...)
	}
	return k, q, r
}

// What comes while the slots are read is not lost: they are read once more.
// TRLC-LINKS: REQ-HD-019
func TestReaderEventsDuringTheRead(t *testing.T) {
	k, q, r := overflow(t)
	k.onRead = func() { k.put(append(k.lift(0), k.land(3, 9, 9)...)...) }
	pass(t, r, k)
	if got, _ := takeAll(q); !slices.Equal(got, []string{"-0@100,100", "~3@9,9"}) {
		t.Error(got)
	}
	k.put(k.touch(3, k.id[3], 50, 9)...)
	pass(t, r, k)
	if got, _ := takeAll(q); !slices.Equal(got, []string{"~3@50,9"}) {
		t.Errorf("the slot named during the read is lost: %v", got)
	}
}

// Where the slots cannot be read, or never come to rest, every contact ends.
// TRLC-LINKS: REQ-HD-019
func TestReaderCannotReadTheSlots(t *testing.T) {
	k, q, r := overflow(t)
	k.noMT = true
	pass(t, r, k)
	if got, _ := takeAll(q); !slices.Equal(got, []string{"-0@100,100"}) {
		t.Errorf("no answer: %v", got)
	}
	k.put(k.touch(0, k.id[0], 400, 400)...)
	k.put(k.lift(0)...)
	k.put(k.land(0, 401, 401)...)
	pass(t, r, k)
	if got, _ := takeAll(q); !slices.Equal(got, []string{"+0@401,401"}) {
		t.Errorf("the finger that was down, and the next: %v", got)
	}

	k, q, r = overflow(t)
	var again func()
	again = func() {
		k.put(k.touch(0, k.id[0], k.x[0]^1, 100)...)
		k.onRead = again
	}
	k.onRead = again
	n, _ := r.dev.Read(r.buf[:])
	r.take(r.buf[:n])
	if got, _ := takeAll(q); !slices.Equal(got, []string{"-0@100,100"}) {
		t.Errorf("never at rest: %v", got)
	}
}

// Fingers that are down when the reader opens are found, not landing.
// TRLC-LINKS: REQ-HD-019
func TestReaderOpensUnderAFinger(t *testing.T) {
	k := newKernel(64)
	k.put(k.land(1, 300, 300)...)
	q := newContacts()
	r := newTouchReader(k, q, nil)
	k.put(k.touch(1, k.id[1], 320, 300)...)
	k.put(k.land(0, 5, 5)...)
	k.put(k.lift(1)...)
	pass(t, r, k)
	if got, _ := takeAll(q); !slices.Equal(got, []string{"~1@320,300", "+0@5,5", "-1@320,300"}) {
		t.Error(got)
	}
}

// A failing device and a switched off one leave no finger down.
// TRLC-LINKS: REQ-HD-019
func TestReaderLosesTheDevice(t *testing.T) {
	k := newKernel(64)
	q := newContacts()
	r := newTouchReader(k, q, nil)
	k.put(k.land(0, 100, 100)...)
	if err := r.run(); !errors.Is(err, syscall.ENODEV) {
		t.Fatal(err)
	}
	if got, reset := takeAll(q); !reset || len(got) != 0 {
		t.Errorf("%v, reset %v", got, reset)
	}
	// The finger that was resting gives nothing more, the next one does.
	k.put(k.touch(0, k.id[0], 500, 100)...)
	k.put(k.lift(0)...)
	k.put(k.land(0, 7, 8)...)
	pass(t, r, k)
	if got, _ := takeAll(q); !slices.Equal(got, []string{"+0@7,8"}) {
		t.Errorf("after it: %v", got)
	}
}

// A torn read is lost events.
// TRLC-LINKS: REQ-HD-019
func TestReaderTornRead(t *testing.T) {
	k := newKernel(64)
	q := newContacts()
	r := newTouchReader(k, q, nil)
	k.put(k.land(0, 100, 100)...)
	pass(t, r, k)
	takeAll(q)
	k.lift(0) // the kernel knows, the event is torn
	k.last = 0
	r.take(wire(track(-1), k.at)[:10])
	r.take(wire(syn, k.at))
	if got, _ := takeAll(q); !slices.Equal(got, []string{"-0@100,100"}) {
		t.Error(got)
	}
}

// The contacts' time is the events', on the monotonic clock; a stamp of
// another clock is not believed.
// TRLC-LINKS: REQ-HD-019
func TestEventTime(t *testing.T) {
	r := newTouchReader(newKernel(64), newContacts(), nil)
	base, mono := r.base, r.mono
	r.now = func() time.Time { return base.Add(10 * time.Second) }
	at := func(d time.Duration) time.Duration {
		return r.when(int64(d/time.Second), int64(d%time.Second/time.Microsecond)).Sub(base)
	}
	mono = mono.Truncate(time.Microsecond)
	for _, c := range []struct {
		name string
		d    time.Duration
		want time.Duration
	}{
		{"in its time", mono + 3*time.Second, 3 * time.Second},
		{"now", mono + 9999*time.Millisecond, 9999 * time.Millisecond},
		{"in the future", mono + 11*time.Second, 10 * time.Second},
		{"before the opening", mono - time.Second, 10 * time.Second},
		{"the wall clock's", time.Duration(base.Unix()) * time.Second, 10 * time.Second},
	} {
		if got := at(c.d); max(got-c.want, c.want-got) > time.Microsecond {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	for _, bad := range [][2]int64{{-1, 0}, {1 << 62, 0}, {5, -1}, {5, 1e6}} {
		if got := r.when(bad[0], bad[1]).Sub(base); got != 10*time.Second {
			t.Errorf("stamp %v: %v", bad, got)
		}
	}
}

// Two reports whose stamps go backwards give contacts that do not.
// TRLC-LINKS: REQ-HD-019
func TestTimeNeverGoesBack(t *testing.T) {
	s := newTouchState()
	t0 := time.Now()
	s.feed(evAbs, absMTTrackID, 1, t0)
	a := s.feed(evSyn, synReport, 0, t0)[0].T
	s.feed(evAbs, absMTTrackID, -1, t0)
	if b := s.feed(evSyn, synReport, 0, t0.Add(-time.Second))[0].T; b.Before(a) {
		t.Errorf("%v before %v", b, a)
	}
}

// TRLC-LINKS: REQ-HD-019
func contact(id, x int, down, began bool) touchChange {
	return touchChange{Contact: gesture.Contact{ID: id, At: image.Pt(x, 0), Down: down, Began: began}}
}

// A move that waits is replaced by the finger's next one, never past a
// landing or an end; landings and ends stay.
// TRLC-LINKS: REQ-HD-019
func TestQueueMergesMoves(t *testing.T) {
	q := newContacts()
	for _, c := range []touchChange{
		contact(0, 1, true, true), contact(0, 2, true, false), contact(1, 1, true, true),
		contact(0, 3, true, false), contact(1, 2, true, false), contact(0, 4, true, false),
		contact(1, 2, false, false), contact(0, 5, true, false),
	} {
		q.put([]touchChange{c})
	}
	got, reset := takeAll(q)
	want := []string{"+0@1,0", "~0@2,0", "+1@1,0", "~1@2,0", "~0@4,0", "-1@2,0", "~0@5,0"}
	if reset || !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// A full queue goes as a whole and says so; the reader begins anew with it.
// TRLC-LINKS: REQ-HD-019
func TestQueueFull(t *testing.T) {
	k := newKernel(64)
	q := newContacts()
	r := newTouchReader(k, q, nil)
	tk := &taker{t: t}
	k.put(k.land(5, 50, 50)...) // rests all the time
	pass(t, r, k)
	tk.drain(q)
	for i := range int32(queueLen) {
		k.put(k.land(0, i, 10)...)
		k.put(k.lift(0)...)
		pass(t, r, k)
	}
	tk.drain(q)
	if tk.resets != 1 {
		t.Fatalf("%d resets", tk.resets)
	}
	k.put(k.lift(5)...)
	k.put(k.land(0, 1, 1)...)
	pass(t, r, k)
	tk.drain(q)
	if want := [maxContacts]bool{0: true}; tk.down != want {
		t.Errorf("down %v", tk.down)
	}
}

// Extra slots count: a landing in one gives a contact that did not land, on a
// free number, given up when its own finger comes.
// TRLC-LINKS: REQ-HD-019
func TestExtraSlotsCount(t *testing.T) {
	s := newTouchState()
	do := func(evs ...raw) (out []string) {
		for _, e := range evs {
			for _, c := range s.feed(e.typ, e.code, e.val, time.Time{}) {
				w := say(touchEvent(c.Contact, c.Down))
				if c.extra {
					w += " extra"
				}
				out = append(out, w)
			}
		}
		return out
	}
	for _, st := range []struct {
		name string
		evs  []raw
		want []string
	}{
		{"one of each", []raw{slot(0), track(1), slot(12), track(2), mtx(70), mty(80), syn}, []string{"+0@0,0", "~9@70,80 extra"}},
		{"an extra one's moves say nothing", []raw{mtx(90), syn}, nil},
		{"the number's own finger", []raw{slot(9), track(3), mtx(5), syn}, []string{"-9@90,80 extra", "+9@5,0", "~8@90,80 extra"}},
		{"another finger in the extra slot", []raw{slot(12), track(4), syn}, []string{"-8@90,80 extra", "~8@90,80 extra"}},
		{"it lifts", []raw{track(-1), syn}, []string{"-8@90,80 extra"}},
	} {
		if got := do(st.evs...); !slices.Equal(got, st.want) {
			t.Errorf("%s: %q, want %q", st.name, got, st.want)
		}
	}
	// All ten numbers taken: nothing to lend until one is free.
	s = newTouchState()
	var evs []raw
	for i := range int32(11) {
		evs = append(evs, slot(i), track(i+1))
	}
	if got := do(append(evs, syn)...); len(got) != 10 {
		t.Errorf("eleven fingers: %q", got)
	}
	if got := do(slot(4), track(-1), syn); !slices.Equal(got, []string{"-4@0,0", "~4@0,0 extra"}) {
		t.Errorf("a free number: %q", got)
	}
}

// Every way of telling contacts gives way to every other without leaving one
// down.
// TRLC-LINKS: REQ-HD-019
func TestProtocolChanges(t *testing.T) {
	down := map[string][]raw{
		"single": {{evAbs, absX, 10}, {evAbs, absY, 10}, btn(1), syn},
		"listed": {mtx(10), mty(10), mt, mtx(500), mty(10), mt, syn},
		"slots":  {slot(0), track(5), mtx(10), mty(10), slot(1), track(6), mtx(500), mty(10), syn},
	}
	for a, first := range down {
		for b, second := range down {
			s := newTouchState()
			tk := &taker{t: t}
			for _, evs := range [][]raw{first, second, {btn(0), slot(0), track(-1), slot(1), track(-1), syn}, {btn(0), mt, syn}} {
				for _, e := range evs {
					for _, c := range s.feed(e.typ, e.code, e.val, time.Time{}) {
						tk.contact(c.Contact)
					}
				}
			}
			if tk.down != [maxContacts]bool{} {
				t.Errorf("%s then %s: down %v", a, b, tk.down)
			}
		}
	}
}

// Protocol A without ids: nearest first, and a leap is another finger.
// TRLC-LINKS: REQ-HD-019
func TestListedByPlace(t *testing.T) {
	runSteps(t, []step{
		{"two land", []raw{mtx(100), mty(100), mt, mtx(200), mty(100), mt, btn(1), syn}, "+0@100,100 +1@200,100"},
		{"both move, listed the other way round", []raw{mtx(220), mty(100), mt, mtx(140), mty(100), mt, syn}, "~0@140,100 ~1@220,100"},
		{"a leap", []raw{mtx(900), mty(100), mt, mtx(220), mty(100), mt, syn}, "-0@140,100 +0@900,100"},
		{"nothing said of them", []raw{{evKey, 0x100, 1}, syn}, ""},
		{"lost events", []raw{dropped, syn}, "-0@900,100 -1@220,100"},
		{"what is still there is found", []raw{mtx(220), mty(100), mt, syn}, "~0@220,100"},
		{"what lands later lands", []raw{mtx(220), mty(100), mt, mtx(800), mty(100), mt, syn}, "+1@800,100"},
		{"BTN_TOUCH alone ends them", []raw{btn(0), syn}, "-0@220,100 -1@800,100"},
	})
}

// A single touch after lost events is known again with its next landing.
// TRLC-LINKS: REQ-HD-019
func TestSingleTouchAfterLoss(t *testing.T) {
	x, y := func(v int32) raw { return raw{evAbs, absX, v} }, func(v int32) raw { return raw{evAbs, absY, v} }
	runSteps(t, []step{
		{"lands", []raw{x(10), y(20), btn(1), syn}, "+0@10,20"},
		{"lost", []raw{dropped, x(90), syn}, "-0@10,20"},
		{"moves", []raw{x(95), syn}, ""},
		{"lifts", []raw{btn(0), syn}, ""},
		{"lands, one axis not told: its place is not sure", []raw{btn(1), x(50), syn}, "~0@50,20"},
		{"lift and landing in one report", []raw{btn(0), btn(1), x(60), y(21), syn}, "-0@50,20 +0@60,21"},
	})
}

// Today's stream gets every landing and end however late it is taken, and an
// end for each contact that a reset took away.
// TRLC-LINKS: REQ-HD-019
func TestPumpWaitsAndEndsAll(t *testing.T) {
	q := newContacts()
	var got []string
	p := &pump{q: q, send: func(ev hal.InputEvent) { got = append(got, say(ev)) }}
	x := contact(9, 3, true, false)
	x.extra = true
	q.put([]touchChange{contact(0, 1, true, true), contact(1, 2, true, true), x, contact(0, 1, false, false)})
	p.pass()
	q.put([]touchChange{contact(1, 40, true, false)})
	q.Reset()
	q.put([]touchChange{contact(2, 5, true, true)})
	for p.pass() {
	}
	want := []string{"+0@1,0", "+1@2,0", "-0@1,0", "-1@2,0", "+2@5,0"}
	if !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

// chanDev is a device whose reads wait, for the panel's own goroutines.
type chanDev struct{ c chan []byte }

// TRLC-LINKS: REQ-HD-019
func (d chanDev) Read(b []byte) (int, error) {
	e, ok := <-d.c
	if !ok {
		return 0, os.ErrClosed
	}
	return copy(b, e), nil
}

// TRLC-LINKS: REQ-HD-019
func (d chanDev) Ready() bool { return len(d.c) > 0 }

// TRLC-LINKS: REQ-HD-019
func (d chanDev) Ioctl(uint32, []int32) error { return syscall.ENOTTY }

// TRLC-LINKS: REQ-HD-019
func (d chanDev) say(evs ...raw) {
	var b []byte
	for _, e := range evs {
		b = append(b, wire(e, 0)...)
	}
	d.c <- b
}

// The panel gives the fingers as input events, and as contacts to whoever
// asked for them; never both. Switching touch off ends them.
// TRLC-LINKS: REQ-HD-019
func TestPanelTouchStreams(t *testing.T) {
	quiet := func(string, ...any) {}
	d := chanDev{make(chan []byte)}
	p := New(func(uint32) {}, nil)
	p.startTouch(d, quiet)
	d.say(track(1), mtx(10), mty(20), syn)
	if ev := <-p.Events(); say(ev) != "+0@10,20" {
		t.Error(say(ev))
	}
	p.forgetTouch()
	if ev := <-p.Events(); say(ev) != "-0@10,20" {
		t.Errorf("switched off: %v", say(ev))
	}
	close(d.c)

	d = chanDev{make(chan []byte)}
	p = New(func(uint32) {}, nil)
	q := p.TakeContacts()
	var log sync.WaitGroup
	log.Add(1)
	p.startTouch(d, func(string, ...any) { log.Done() })
	d.say(track(1), mtx(10), mty(20), syn)
	<-q.Wake()
	if got, reset := takeAll(q); reset || !slices.Equal(got, []string{"+0@10,20"}) {
		t.Errorf("%v %v", got, reset)
	}
	close(d.c)
	log.Wait() // the failure is logged once, after the contacts were ended
	if _, reset := takeAll(q); !reset {
		t.Error("a lost device leaves its contacts down")
	}
	if n := len(p.Events()); n != 0 {
		t.Errorf("%d input events beside the contacts", n)
	}
	if _, touches, _ := p.Stats(); touches != 1 {
		t.Errorf("%d touches", touches)
	}
}

// A pipe has no evdev requests: the node's calls fail without harm, and what
// is read is followed.
// TRLC-LINKS: REQ-HD-019
func TestNode(t *testing.T) {
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pr.Close() }()
	n := node(pr.Fd())
	if n.Ready() {
		t.Error("an empty pipe is ready")
	}
	q := newContacts()
	r := newTouchReader(n, q, nil)
	at := monotonic()
	var b []byte
	for _, e := range []raw{track(4), mtx(30), mty(40), syn} {
		b = append(b, wire(e, at)...)
	}
	if _, err := pw.Write(b); err != nil {
		t.Fatal(err)
	}
	if !n.Ready() {
		t.Error("a pipe with events is not ready")
	}
	_ = pw.Close()
	if err := r.run(); !errors.Is(err, errShortRead) {
		t.Errorf("at the end: %v", err)
	}
	if _, reset := takeAll(q); !reset {
		t.Error("no reset at the end")
	}
}

// The way from the kernel's bytes to the taker allocates nothing, the
// overflow and its re-read included.
// TRLC-LINKS: REQ-HD-019
func TestTouchAllocatesNothing(t *testing.T) {
	const n = 10
	var reports [4][]byte
	at := monotonic()
	for i := range int32(n) {
		for j, e := range [][]raw{
			{slot(i), track(i + 1), mtx(i * 90), mty(50)},
			{slot(i), mtx(i*90 + 9), mty(80)},
			{slot(i), track(i + 50)},
			{slot(i), track(-1)},
		} {
			for _, e := range e {
				reports[j] = append(reports[j], wire(e, at)...)
			}
		}
	}
	for j := range reports {
		reports[j] = append(reports[j], wire(syn, at)...)
	}
	k := newKernel(64)
	q := newContacts()
	r := newTouchReader(k, q, func() {})
	lost := append(wire(dropped, at), wire(syn, at)...)
	var dst [16]gesture.Contact
	seen := 0
	if a := testing.AllocsPerRun(200, func() {
		for _, b := range reports {
			r.take(b)
			for {
				c, _ := q.Take(dst[:])
				if c == 0 {
					break
				}
				seen += c
			}
		}
		r.take(lost)
	}); a != 0 {
		t.Errorf("%v allocations", a)
	}
	if want := 201 * n * 5; seen != want { // land, move, end and land, end
		t.Errorf("%d contacts, want %d", seen, want)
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

// TRLC-LINKS: REQ-HD-019, REQ-HD-020
func TestSlotsOf(t *testing.T) {
	k := newKernel(64)
	k.put(k.land(0, 10, 20)...)
	k.put(k.land(2, 30, 40)...)
	k.put(k.lift(0)...)
	s, cur, ok := slotsOf(k)
	if !ok || len(s) != maxSlots || s[0].ID >= 0 || s[2].ID < 0 || s[2].X != 30 || s[2].Y != 40 || s[3].ID >= 0 {
		t.Fatalf("%v, %+v", ok, s[:4])
	}
	if cur != 0 || k.Ready() {
		t.Errorf("the next events are for slot %d, events wait: %v", cur, k.Ready())
	}
	if _, _, ok := slotsOf(chanDev{}); ok {
		t.Error("a device without slots answers")
	}
}
