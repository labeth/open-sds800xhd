// ENGMODEL-OWNER-UNIT: FU-HD-PANEL

package panel

import (
	"encoding/binary"
	"errors"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/uimodel/gesture"
)

// eventLen is a struct input_event on arm64: timeval, type, code, value.
const eventLen = 24

// The evdev requests used (linux/input.h). All of them only read, but for
// the clock, which is this reader's alone.
const (
	evioRead       = 2<<30 | 'E'<<8
	evioGMTSlots   = evioRead | 0x0a                        // EVIOCGMTSLOTS(len): a code, then its value in each slot
	evioGAbsSlot   = evioRead | (0x40 + absMTSlot) | 24<<16 // EVIOCGABS(ABS_MT_SLOT): struct input_absinfo
	evioSClockID   = 1<<30 | 4<<16 | 'E'<<8 | 0xa0          // EVIOCSCLOCKID
	clockMonotonic = 1
)

// evdev is the touch screen's event node.
type evdev interface {
	// Read waits for events and reads whole ones.
	Read(b []byte) (int, error)
	// Wait waits up to d for events, and reports whether a Read would give
	// some, or its error, at once.
	Wait(d time.Duration) bool
	// Ioctl makes request req with b as its argument.
	Ioctl(req uint32, b []int32) error
}

// node is the evdev of a file descriptor.
type node int

// Read is read(2), begun again after a signal.
// TRLC-LINKS: REQ-HD-019
func (n node) Read(b []byte) (int, error) {
	for {
		c, err := syscall.Read(int(n), b)
		switch {
		case errors.Is(err, syscall.EINTR):
			continue
		case errors.Is(err, syscall.EAGAIN): // nothing there after all
			return 0, nil
		}
		return c, err
	}
}

// Wait is poll(2). A device that is gone counts as ready: Read says why.
// TRLC-LINKS: REQ-HD-019
func (n node) Wait(d time.Duration) bool {
	fds := struct {
		fd      int32
		ev, rev int16
	}{fd: int32(n), ev: 1} //nolint:gosec // G115: a file descriptor is an int32; 1 is POLLIN
	till := syscall.NsecToTimespec(int64(max(d, 0)))
	//nolint:gosec // G103: ppoll takes a struct pollfd and a timespec
	c, _, e := syscall.Syscall6(syscall.SYS_PPOLL, uintptr(unsafe.Pointer(&fds)), 1, uintptr(unsafe.Pointer(&till)), 0, 0, 0)
	return e == 0 && c == 1 && fds.rev != 0
}

// Ioctl is ioctl(2).
// TRLC-LINKS: REQ-HD-019
func (n node) Ioctl(req uint32, b []int32) error {
	//nolint:gosec // G103: the requests used take an array of int32
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(n), uintptr(req), uintptr(unsafe.Pointer(&b[0]))); e != 0 {
		return e
	}
	return nil
}

// monotonic is CLOCK_MONOTONIC, the clock Go's times carry and the kernel
// stamps the events with once asked.
// TRLC-LINKS: REQ-HD-019
func monotonic() time.Duration {
	var ts syscall.Timespec
	//nolint:gosec // G103: clock_gettime takes a timespec
	if _, _, e := syscall.Syscall(syscall.SYS_CLOCK_GETTIME, clockMonotonic, uintptr(unsafe.Pointer(&ts)), 0); e != 0 {
		return 0
	}
	return time.Duration(ts.Nano())
}

// touchReader reads the touch screen's events, follows the contacts and puts
// their news in the queue.
type touchReader struct {
	dev evdev
	q   *Contacts
	// landed is called for each landing (the click); nil: nothing.
	landed func()

	// the clocks: base is the moment that the event clock read mono
	base time.Time
	mono time.Duration
	now  func() time.Time

	mu    sync.Mutex // s, against Forget
	s     *touchState
	reads bool // the driver's state was just read: what this buffer still has is older

	heard time.Time              // the last event
	spoke [maxContacts]time.Time // when each contact that is down was last told

	buf  [64 * eventLen]byte
	junk [64 * eventLen]byte
	abs  [1 + maxSlots]int32
	ids  [maxSlots]int32
	xs   [maxSlots]int32
}

// newTouchReader opens the reader on dev: the events' clock is set to the
// monotonic one, and fingers that are down already are found.
// TRLC-LINKS: REQ-HD-019
func newTouchReader(dev evdev, q *Contacts, landed func()) *touchReader {
	r := &touchReader{dev: dev, q: q, landed: landed, s: newTouchState(), now: time.Now}
	r.base, r.mono = time.Now(), monotonic()
	r.abs[0] = clockMonotonic
	_ = dev.Ioctl(evioSClockID, r.abs[:1]) // without it the stamps are not believed (when)
	r.s.read = r.readSlots
	if !r.readSlots(r.s) && r.reads { // events were read away for nothing
		r.s.lost = true
	}
	r.reads = false
	return r
}

const (
	// silentFor is how long a finger may be down with nothing heard before the
	// driver is asked whether it still is: a finger that rests sends nothing,
	// and one whose lift got lost does not either.
	silentFor = time.Second
	// restsMax is how long a finger may rest before it counts as lifted,
	// whatever the driver says: a drop of water or a fault of the controller
	// must not hold a contact for ever.
	restsMax = 30 * time.Second
	// emptyReads is how many reads in a row may give nothing.
	emptyReads = 100
)

// run reads until the device fails, and returns why.
// TRLC-LINKS: REQ-HD-019
func (r *touchReader) run() error {
	for empty := 0; ; {
		if !r.dev.Wait(silentFor) {
			r.check()
			continue
		}
		n, err := r.dev.Read(r.buf[:])
		if err == nil && n < eventLen {
			if empty++; n > 0 || empty > emptyReads {
				err = errShortRead
			} else {
				time.Sleep(10 * time.Millisecond) // no spinning on it
			}
		}
		if err != nil {
			r.Forget() // nobody will say that the fingers lifted
			return err
		}
		if n >= eventLen {
			empty = 0
			r.take(r.buf[:n])
			r.check()
		}
	}
}

var errShortRead = errors.New("less than one event read")

// check ends the contacts that nothing will end: those that the driver does not
// have any more after a silence, and those that did not move for restsMax. It
// is called whenever something came and at least every silentFor.
// TRLC-LINKS: REQ-HD-019
func (r *touchReader) check() {
	r.mu.Lock()
	defer r.mu.Unlock()
	now, down := r.now(), false
	for i := range r.s.told {
		down = down || r.s.told[i].on
	}
	for i := maxContacts; i < maxSlots; i++ {
		down = down || r.s.slot[i].lent > 0
	}
	if !down {
		return
	}
	if now.Sub(r.heard) >= silentFor && r.s.proto == slots && !r.dev.Wait(0) {
		r.heard = now
		if r.readSlots(r.s) {
			r.tell(r.s.report(now))
		} else if r.reads { // events were read away for nothing
			r.s.lost = true
		}
		r.reads = false
	}
	for i := range r.s.told {
		if r.s.told[i].on && now.Sub(r.spoke[i]) >= restsMax {
			r.tell(r.s.giveUp(i, now))
		}
	}
	for i := maxContacts; i < maxSlots; i++ {
		if c := &r.s.slot[i]; c.lent > 0 && now.Sub(c.since) >= restsMax {
			r.tell(r.s.giveUpExtra(c, now))
		}
	}
}

// take follows the events in b.
// TRLC-LINKS: REQ-HD-019
func (r *touchReader) take(b []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	le := binary.LittleEndian
	r.reads = false
	r.heard = r.now()
	for ; len(b) >= eventLen && !r.reads; b = b[eventLen:] {
		sec, usec := int64(le.Uint64(b)), int64(le.Uint64(b[8:])) //nolint:gosec // G115: a timeval's fields are signed
		//nolint:gosec // G115: an evdev value is a signed 32-bit field
		ch := r.s.feed(le.Uint16(b[16:]), le.Uint16(b[18:]), int32(le.Uint32(b[20:])), r.when(sec, usec))
		r.tell(ch)
	}
	if !r.reads && len(b) > 0 { // a torn event: what follows cannot be trusted
		r.s.lost = true
	}
}

// tell passes changes on.
// TRLC-LINKS: REQ-HD-019
func (r *touchReader) tell(ch []touchChange) {
	now := r.now()
	for i := range ch {
		if !ch[i].extra {
			r.spoke[ch[i].ID] = now
		}
	}
	if !r.q.put(ch) {
		r.s.drop()
		return
	}
	if r.landed == nil {
		return
	}
	for i := range ch {
		if ch[i].Began {
			r.landed()
		}
	}
}

// when is the time of an event's stamp, as a Go time with a monotonic
// reading. A stamp that is not from between the opening and now is of another
// clock: the event counts as happening now.
// TRLC-LINKS: REQ-HD-019
func (r *touchReader) when(sec, usec int64) time.Time {
	now := r.now()
	if sec < 0 || sec > int64(1<<62/time.Second) || usec < 0 || usec >= 1e6 {
		return now
	}
	at := r.base.Add(time.Duration(sec)*time.Second + time.Duration(usec)*time.Microsecond - r.mono)
	if at.Before(r.base) || at.After(now) {
		return now
	}
	return at
}

// Forget ends every contact at once, from any goroutine: the touch screen is
// switched off or gone, so no end will come.
// TRLC-LINKS: REQ-HD-019
func (r *touchReader) Forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.s.drop()
	r.q.Reset()
}

// readTries is how often the slots are read again because events came in
// between.
const readTries = 8

// drainReads bounds what is read away: more than any queue of the kernel holds.
const drainReads = 64

// readSlots gets the state of every slot from the driver after events were
// lost (SYN_DROPPED). What waits in the kernel's queue is older than the
// state, so it is read away first; the state is taken only when nothing came
// while it was read. False: the driver has no slots or does not answer.
// TRLC-LINKS: REQ-HD-019
func (r *touchReader) readSlots(s *touchState) bool {
	for range readTries {
		for i := 0; r.dev.Wait(0); i++ {
			if n, err := r.dev.Read(r.junk[:]); err != nil || n < eventLen || i == drainReads {
				return false
			}
			r.reads = true
		}
		if r.dev.Ioctl(evioGAbsSlot, r.abs[:6]) != nil {
			return false
		}
		cur, n := int(r.abs[0]), int(r.abs[2])+1 // input_absinfo: value, minimum, maximum
		if n < 2 {
			return false
		}
		n = min(n, maxSlots)
		if !r.axis(absMTTrackID, r.ids[:n]) || !r.axis(absMTX, r.xs[:n]) || !r.axis(absMTY, nil) {
			return false
		}
		if r.dev.Wait(0) {
			continue
		}
		for i := range n {
			s.adopt(i, r.ids[i], r.xs[i], r.abs[1+i])
		}
		for i := n; i < maxSlots; i++ { // slots the driver does not have
			s.adopt(i, noContact, 0, 0)
		}
		s.adopted(cur)
		r.reads = true
		return true
	}
	return false
}

// axis reads the value of code in every slot to r.abs, and to dst.
// TRLC-LINKS: REQ-HD-019
func (r *touchReader) axis(code int32, dst []int32) bool {
	clear(r.abs[:])
	r.abs[0] = code
	n := uint32(len(r.abs)) * 4
	if r.dev.Ioctl(evioGMTSlots|n<<16, r.abs[:]) != nil {
		return false
	}
	copy(dst, r.abs[1:])
	return true
}

// Slot is what the driver has in one slot: the finger's tracking id,
// negative without one, and its place.
type Slot struct{ ID, X, Y int }

// ReadSlots reads the state of the slots of the touch screen open as fd, as
// the reader does after lost events, and which slot the next events are for.
// What waited to be read from fd is gone. The unit check uses it.
// TRLC-LINKS: REQ-HD-019, REQ-HD-020
func ReadSlots(fd int) (slot []Slot, cur int, ok bool) { return slotsOf(node(fd)) }

// slotsOf is ReadSlots on any device.
// TRLC-LINKS: REQ-HD-019, REQ-HD-020
func slotsOf(dev evdev) (slot []Slot, cur int, ok bool) {
	r, s := &touchReader{dev: dev}, newTouchState()
	if !r.readSlots(s) {
		return nil, 0, false
	}
	for i := range s.slot {
		c := &s.slot[i]
		slot = append(slot, Slot{ID: int(c.id), X: int(c.x), Y: int(c.y)})
	}
	return slot, s.cur, true
}

// pump gives the contacts to the input stream (hdcheck reads it), which has one
// event for each: Down is a landing, with hal.TouchMove a move. It waits until
// each is taken, so that no finger's end is lost, and ends the contacts of a
// reset itself.
type pump struct {
	q    *Contacts
	send func(hal.InputEvent)
	down [maxContacts]bool
	at   [maxContacts]gesture.Contact
	buf  [queueLen]touchChange
}

// run passes contacts on for ever.
// TRLC-LINKS: REQ-HD-019
func (p *pump) run() {
	for range p.q.Wake() {
		for p.pass() {
		}
	}
}

// pass passes on what waits; false when nothing did.
// TRLC-LINKS: REQ-HD-019
func (p *pump) pass() bool {
	n, reset := p.q.take(p.buf[:])
	if reset {
		for i := range p.down {
			if p.down[i] {
				p.down[i] = false
				p.send(touchEvent(p.at[i], false))
			}
		}
	}
	for i := range n {
		c := p.buf[i]
		if c.extra || c.ID < 0 || c.ID >= maxContacts {
			continue // it only counts, which this stream cannot say
		}
		p.down[c.ID], p.at[c.ID] = c.Down, c.Contact
		p.send(touchEvent(c.Contact, c.Down))
	}
	return n > 0 || reset
}

// touchEvent is contact c in the input stream.
// TRLC-LINKS: REQ-HD-019
func touchEvent(c gesture.Contact, down bool) hal.InputEvent {
	ev := hal.InputEvent{Source: hal.FromTouch, Kind: hal.TouchEvent, Contact: c.ID, TouchX: c.At.X, TouchY: c.At.Y, Down: down}
	if down && !c.Began {
		ev.Gesture = hal.TouchMove
	}
	return ev
}
