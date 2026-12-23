// ENGMODEL-OWNER-UNIT: FU-HD-PANEL

package panel

import (
	"image"
	"time"

	"github.com/labeth/open-dso-core/uimodel/gesture"
)

// maxContacts is how many fingers are followed; the GT9xx reports up to 5 or
// 10 (the unit's number is unverified, spec 08 §7).
const maxContacts = 10

// maxSlots is how many slots are kept apart. Those from maxContacts up are
// not followed, but a finger there counts as one. A slot past maxSlots
// cannot be: its events are not looked at.
const maxSlots = 64

// maxListed is how many contacts of a protocol A report are looked at.
const maxListed = 32

// moveMinPx is how far a contact moves before a move is reported: the
// controller's jitter does not flood the UI model.
const moveMinPx = 2

// maxStepPx is how far a finger can be from its last place and still be the
// same one, where the driver gives no ids: further is another finger.
const maxStepPx = 256

// The input event codes used.
const (
	evSyn, evKey, evAbs                = 0, 1, 3
	synReport, synMT, synDropped       = 0, 2, 3
	absX, absY                         = 0x00, 0x01
	absMTSlot                          = 0x2f
	absMTX, absMTY                     = 0x35, 0x36
	absMTTrackID                       = 0x39
	btnTouch                           = 0x14A
	noContact                    int32 = -1 // a tracking id: no finger
)

// protocol is how the driver tells its contacts, seen from its reports.
type protocol uint8

const (
	single protocol = iota // BTN_TOUCH with one position
	listed                 // protocol A: contacts closed by SYN_MT_REPORT
	slots                  // protocol B: ABS_MT_SLOT, ABS_MT_TRACKING_ID
)

// place is a position whose axes may be unknown: the kernel sends an axis
// only when it changes, so after lost events the last value may be old.
type place struct {
	x, y     int32
	noX, noY bool
}

// TRLC-LINKS: REQ-HD-019
func (p *place) setX(v int32) { p.x, p.noX = v, false }

// TRLC-LINKS: REQ-HD-019
func (p *place) setY(v int32) { p.y, p.noY = v, false }

// TRLC-LINKS: REQ-HD-019
func (p *place) known() bool { return !p.noX && !p.noY }

// TRLC-LINKS: REQ-HD-019
func (p *place) pt() image.Point { return onPanel(image.Pt(int(p.x), int(p.y))) }

// panelW and panelH are the touch screen's size: it reports the panel's pixels
// (spec 08 §7).
const panelW, panelH = 1024, 600

// onPanel is the nearest place on the panel: a value the controller cannot have
// measured moves nothing further than a finger could.
// TRLC-LINKS: REQ-HD-019
func onPanel(p image.Point) image.Point {
	return image.Pt(min(max(p.X, 0), panelW-1), min(max(p.Y, 0), panelH-1))
}

// slotState is one slot of protocol B as the kernel has it.
type slotState struct {
	place
	id    int32     // the tracking id, negative without a finger
	again bool      // another finger, or none, was here since the last report
	found bool      // its landing was not seen
	given bool      // it was given up (giveUp): no contact until another finger comes
	lent  int8      // a slot not followed: the contact number it counts under, plus 1
	since time.Time // when it was lent
}

// touchChange is one contact's news. extra marks a finger in a slot that is
// not followed: it only counts.
type touchChange struct {
	gesture.Contact
	extra bool
}

// now10 is what a report says of one contact number.
type now10 struct {
	on   bool
	same bool // the finger that was told
	seen bool // if not the same: its landing is in this report
	at   image.Point
	id   int32
}

// touchState follows the touch driver's reports (spec 08 §7) and gives each
// finger's landing, moves and end under one number that it keeps until it
// lifts: protocol B (ABS_MT_SLOT and ABS_MT_TRACKING_ID per slot; the slot is
// the number), protocol A (each contact closed by SYN_MT_REPORT; matched by
// tracking id or by place) and the single-touch BTN_TOUCH with ABS_X, ABS_Y.
//
// It takes any stream: a contact it gave a landing or a move of gets an end.
// It allocates nothing.
type touchState struct {
	proto protocol
	// what this report had
	sawMT, sawSlot bool // SYN_MT_REPORT; a slot or a tracking id
	btnOn, btnOff  bool // BTN_TOUCH changed so
	lost           bool // events are missing: nothing counts until SYN_REPORT
	unseen         bool // contacts listed next are found, not landing

	cur  int // the slot events are for, -1 for one that cannot be
	slot [maxSlots]slotState

	list  [maxListed]listEntry
	n     int
	entry listEntry // the contact being told
	some  bool      // entry has a position

	one place // single touch
	btn bool  // BTN_TOUCH

	told [maxContacts]struct {
		on bool
		at image.Point
		id int32
	}
	last time.Time
	out  [4 * maxContacts]touchChange
	nOut int

	// read asks the driver for the state of all slots (adopt) and reports
	// whether it could; nil without a device.
	read func(*touchState) bool
}

// listEntry is one contact of a protocol A report.
type listEntry struct {
	at  image.Point
	id  int32
	num int8 // the contact number it was matched to, -1 none
}

// newTouchState is a reader with no contact down.
// TRLC-LINKS: REQ-HD-019
func newTouchState() *touchState {
	s := &touchState{}
	for i := range s.slot {
		s.slot[i].id = noContact
	}
	s.entry.id = noContact
	return s
}

// feed takes one struct input_event that happened at t. At a report's end it
// returns what changed; the slice is good until the next call. The ends and
// moves come first, then the landings, so that a finger that lifts as another
// lands is never counted with it.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) feed(typ, code uint16, v int32, t time.Time) []touchChange {
	switch {
	case typ == evSyn && code == synReport:
		if s.lost {
			s.regain()
		}
		return s.report(t)
	case typ == evSyn && code == synDropped:
		s.lost = true
	case s.lost: // the rest of a report whose start is missing
	case typ == evSyn && code == synMT:
		s.sawMT = true
		s.closeEntry()
	case typ == evKey && code == btnTouch:
		s.button(v != 0)
	case typ == evAbs:
		s.abs(code, v)
	}
	return nil
}

// button takes BTN_TOUCH.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) button(on bool) {
	s.btn = on
	if on {
		s.btnOn = true
	} else {
		s.btnOff = true
	}
}

// abs takes one absolute axis.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) abs(code uint16, v int32) {
	var c *slotState
	if s.cur >= 0 {
		c = &s.slot[s.cur]
	}
	switch code {
	case absMTSlot:
		s.sawSlot, s.cur = true, -1
		if v >= 0 && v < maxSlots {
			s.cur = int(v)
		}
	case absMTTrackID:
		s.sawSlot, s.entry.id = true, max(v, noContact)
		if c != nil && max(v, noContact) != c.id {
			c.id, c.again, c.found, c.given = max(v, noContact), true, false, false
		}
	case absMTX:
		s.entry.at.X, s.some = int(v), true
		s.one.setX(v)
		if c != nil {
			c.setX(v)
		}
	case absMTY:
		s.entry.at.Y, s.some = int(v), true
		s.one.setY(v)
		if c != nil {
			c.setY(v)
		}
	case absX:
		s.one.setX(v)
	case absY:
		s.one.setY(v)
	}
}

// closeEntry ends a contact of protocol A.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) closeEntry() {
	if s.some && s.n < len(s.list) {
		s.list[s.n] = s.entry
		s.list[s.n].at = onPanel(s.entry.at)
		s.n++
	}
	s.some, s.entry.id = false, noContact
}

// regain gets the state back at the report that ends a gap (SYN_DROPPED):
// from the driver where it keeps slots, else every contact ends here and what
// is down after it is found, not landing.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) regain() {
	s.lost = false
	if s.read != nil && s.read(s) {
		return
	}
	s.forget()
}

// forget is no contact down and no place known.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) forget() {
	for i := range s.slot {
		c := &s.slot[i]
		c.id, c.again, c.found, c.given, c.noX, c.noY = noContact, true, false, false, true, true
	}
	s.one.noX, s.one.noY, s.btn = true, true, false
	s.unseen = true
	s.clearReport()
}

// drop forgets the contacts without telling: whoever took them is told in
// another way that they are gone.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) drop() {
	s.forget()
	for i := range s.told {
		s.told[i].on = false
	}
	for i := range s.slot {
		s.slot[i].lent = 0
	}
}

// giveUp ends contact i, which has rested too long. Its finger is not looked at
// until another lands in its place.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) giveUp(i int, t time.Time) []touchChange {
	if t.Before(s.last) {
		t = s.last
	}
	s.last, s.nOut = t, 0
	s.add(gesture.Contact{ID: i, At: s.told[i].at}, false)
	s.told[i].on = false
	switch s.proto {
	case slots:
		s.slot[i].given = true
	case listed, single: // the list has no slots: a finger near there is found, not landing
		s.unseen = true
		s.btn = s.btn && s.proto == listed
	}
	return s.out[:s.nOut]
}

// giveUpExtra is giveUp for a finger that only counts.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) giveUpExtra(c *slotState, t time.Time) []touchChange {
	if t.Before(s.last) {
		t = s.last
	}
	s.last, s.nOut = t, 0
	s.add(gesture.Contact{ID: int(c.lent) - 1, At: c.pt()}, true)
	c.lent, c.given = 0, true
	return s.out[:s.nOut]
}

// adopt takes the driver's state of slot i. A finger that was not told is
// found: its landing is lost.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) adopt(i int, id, x, y int32) {
	c := &s.slot[i]
	id = max(id, noContact)
	if id != c.id || c.again {
		// what was told last is what counts, not what this gap's start said
		c.again = i >= maxContacts || !s.told[i].on || s.told[i].id != id
		c.found = c.again
	}
	c.given = c.given && id == c.id
	c.id, c.place = id, place{x: x, y: y}
}

// adopted ends an adoption: cur is the slot the next events are for.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) adopted(cur int) {
	s.clearReport()
	s.cur, s.proto = -1, slots
	if cur >= 0 && cur < maxSlots {
		s.cur = cur
	}
}

// clearReport forgets what the report under way had.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) clearReport() {
	s.sawMT, s.sawSlot, s.btnOn, s.btnOff = false, false, false, false
	s.n, s.some, s.entry.id = 0, false, noContact
}

// report ends a report: the contacts now against those told.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) report(t time.Time) []touchChange {
	if t.Before(s.last) {
		t = s.last
	}
	s.last, s.nOut = t, 0
	was := s.proto
	switch {
	case s.sawMT:
		s.proto = listed
	case s.sawSlot:
		s.proto = slots
	}
	var now [maxContacts]now10
	switch s.proto {
	case slots:
		s.fromSlots(&now)
	case listed:
		s.fromList(&now)
	case single:
		now[0] = now10{on: s.btn, same: !s.btnOff, seen: s.one.known(), at: s.one.pt(), id: noContact}
	}
	if s.proto != slots {
		for i := range s.slot {
			s.slot[i].id = noContact // the ids were the list's
		}
	}
	if s.proto != was {
		for i := range now {
			now[i].same = false
		}
	}
	s.tell(&now)
	for i := range s.slot {
		s.slot[i].again = false
	}
	if s.sawMT || s.btnOn {
		s.unseen = false
	}
	s.clearReport()
	return s.out[:s.nOut]
}

// fromSlots reads the contacts of the slots that are followed.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) fromSlots(now *[maxContacts]now10) {
	for i := range now {
		c := &s.slot[i]
		now[i] = now10{on: c.id >= 0 && !c.given, same: !c.again && c.id == s.told[i].id, seen: !c.found && c.known(), at: c.pt(), id: c.id}
	}
}

// fromList numbers the contacts of a protocol A report: a finger keeps the
// number it has, a new one gets the lowest free.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) fromList(now *[maxContacts]now10) {
	if s.sawMT {
		s.closeEntry() // a last contact without its SYN_MT_REPORT
	} else if s.btn { // nothing is said of the contacts: they are as they were
		for i := range now {
			now[i] = now10{on: s.told[i].on, same: true, at: s.told[i].at, id: s.told[i].id}
		}
		return
	}
	l := s.list[:s.n]
	for i := range l {
		l[i].num = -1
	}
	if !s.btnOff || !s.btn { // else all lifted between the reports
		if s.listIDs(l) {
			s.matchIDs(l)
		} else {
			s.matchPlaces(l)
		}
	}
	for i := range l {
		if n := l[i].num; n >= 0 {
			now[n] = now10{on: true, same: true, at: l[i].at, id: l[i].id}
		}
	}
	for i := range l {
		if l[i].num >= 0 {
			continue
		}
		for n := range now {
			if !now[n].on {
				now[n] = now10{on: true, seen: !s.unseen || s.btnOn, at: l[i].at, id: l[i].id}
				break
			}
		}
	}
}

// listIDs reports whether the driver tells the contacts of l, and those told
// before, apart by id.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) listIDs(l []listEntry) bool {
	for i := range l {
		if l[i].id < 0 {
			return false
		}
		for j := range i {
			if l[j].id == l[i].id {
				return false
			}
		}
	}
	for i := range s.told {
		if s.told[i].on && s.told[i].id < 0 {
			return false
		}
	}
	return true
}

// TRLC-LINKS: REQ-HD-019
func (s *touchState) matchIDs(l []listEntry) {
	for i := range l {
		for n := range s.told {
			if s.told[n].on && s.told[n].id == l[i].id {
				l[i].num = int8(n)
			}
		}
	}
}

// matchPlaces gives each finger the entry nearest to its last place, the
// nearest pair of all first.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) matchPlaces(l []listEntry) {
	var taken [maxContacts]bool
	for {
		best, bi, bn := maxStepPx+1, -1, -1
		for i := range l {
			if l[i].num >= 0 {
				continue
			}
			for n := range s.told {
				if !s.told[n].on || taken[n] {
					continue
				}
				if d := apart(l[i].at, s.told[n].at); d < best {
					best, bi, bn = d, i, n
				}
			}
		}
		if bi < 0 {
			return
		}
		l[bi].num, taken[bn] = int8(bn), true //nolint:gosec // G115: bn is below maxContacts
	}
}

// tell compares now with what was told and lists the changes.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) tell(now *[maxContacts]now10) {
	for i := range now {
		c, p := &now[i], &s.told[i]
		switch {
		case !p.on:
		case !c.on || !c.same: // where it was last told
			s.add(gesture.Contact{ID: i, At: p.at}, false)
			p.on = false
		case apart(c.at, p.at) >= moveMinPx: // less is a jitter: the last place told stays
			s.add(gesture.Contact{ID: i, At: c.at, Down: true}, false)
			p.at = c.at
		}
	}
	for i := maxContacts; i < maxSlots; i++ { // the numbers lent are given back before they are needed
		c := &s.slot[i]
		if n := int(c.lent) - 1; n >= 0 && (c.id < 0 || c.again || now[n].on) {
			s.add(gesture.Contact{ID: n, At: c.pt()}, true)
			c.lent = 0
		}
	}
	for i := range now {
		c, p := &now[i], &s.told[i]
		if c.on && !p.on {
			s.add(gesture.Contact{ID: i, At: c.at, Down: true, Began: c.seen}, false)
			p.on, p.at, p.id = true, c.at, c.id
		}
	}
	s.lend()
}

// lend counts the fingers in slots that are not followed (the rule of three,
// REQ-DSO-405): each stands under a free number as a contact whose landing is
// lost, which gives nothing until it lifts.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) lend() {
	var used [maxContacts]bool
	for i := range s.told {
		used[i] = s.told[i].on
	}
	for i := maxContacts; i < maxSlots; i++ {
		if n := s.slot[i].lent; n > 0 {
			used[n-1] = true //nolint:gosec // G602: lent is a contact number plus 1
		}
	}
	n := maxContacts - 1
	for i := maxContacts; i < maxSlots; i++ {
		c := &s.slot[i]
		if c.id < 0 || c.given || c.lent > 0 {
			continue
		}
		for n >= 0 && used[n] {
			n--
		}
		if n < 0 {
			return
		}
		used[n], c.lent, c.since = true, int8(n+1), s.last
		s.add(gesture.Contact{ID: n, At: c.pt(), Down: true}, true)
	}
}

// add lists a change. A report has at most an end and a landing or a move of
// each number, and the same for the numbers lent.
// TRLC-LINKS: REQ-HD-019
func (s *touchState) add(c gesture.Contact, extra bool) {
	c.T = s.last
	s.out[s.nOut] = touchChange{c, extra}
	s.nOut++
}

// apart is the larger of the two distances of a and b.
// TRLC-LINKS: REQ-HD-019
func apart(a, b image.Point) int {
	d := a.Sub(b)
	return max(d.X, -d.X, d.Y, -d.Y)
}
