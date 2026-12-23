// ENGMODEL-OWNER-UNIT: FU-HD-PANEL

package panel

import (
	"sync"

	"github.com/labeth/open-dso-core/uimodel/gesture"
)

// queueLen is how much waits for whoever takes the contacts. Only landings
// and ends pile up: 128 are 64 taps that nobody looked at.
const queueLen = 128

// Contacts is the fingers' news between the reader, which must not wait (the
// kernel's queue is short), and whoever takes them. A landing or an end is
// never lost on its own: when the queue is full all of it goes, and the taker
// is told to start anew. A move that nobody took yet is replaced by the
// finger's next one, so a slow taker sees where the finger is, not where it
// was. It allocates nothing.
type Contacts struct {
	mu    sync.Mutex
	q     [queueLen]touchChange
	n     int
	reset bool
	wake  chan struct{}

	merged, resets uint64
}

// TRLC-LINKS: REQ-HD-019
func newContacts() *Contacts { return &Contacts{wake: make(chan struct{}, 1)} }

// Wake has a value when there is something to take.
// TRLC-LINKS: REQ-HD-019
func (q *Contacts) Wake() <-chan struct{} { return q.wake }

// Take moves what waits to dst, oldest first, and returns how many. reset
// says that contacts got lost before them: every finger known is to be
// forgotten first (gesture.Recogniser.Reset). What does not fit stays; Take
// again until it gives 0.
// TRLC-LINKS: REQ-HD-019
func (q *Contacts) Take(dst []gesture.Contact) (n int, reset bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	n = min(len(dst), q.n)
	for i := range n {
		dst[i] = q.q[i].Contact
	}
	reset = q.shift(n)
	return n, reset
}

// take is Take with the mark of fingers that only count.
// TRLC-LINKS: REQ-HD-019
func (q *Contacts) take(dst []touchChange) (n int, reset bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	n = copy(dst, q.q[:q.n])
	reset = q.shift(n)
	return n, reset
}

// shift removes the first n and takes the reset mark. q.mu is held.
// TRLC-LINKS: REQ-HD-019
func (q *Contacts) shift(n int) bool {
	q.n = copy(q.q[:], q.q[n:q.n])
	r := q.reset
	q.reset = false
	return r
}

// put adds a report's changes; false when the queue was full and all that
// waited is gone. The caller then forgets its contacts too.
// TRLC-LINKS: REQ-HD-019
func (q *Contacts) put(ch []touchChange) bool {
	if len(ch) == 0 {
		return true
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, c := range ch {
		if c.Down && !c.Began {
			q.unmove(c.ID)
		}
		if q.n == len(q.q) {
			q.dropAll()
			return false
		}
		q.q[q.n] = c
		q.n++
	}
	q.signal()
	return true
}

// unmove takes out a move of contact id that waits with only moves after it:
// the next one says more. A contact's first word, landing or found, stays.
// TRLC-LINKS: REQ-HD-019
func (q *Contacts) unmove(id int) {
	for i := q.n - 1; i >= 0; i-- {
		c := &q.q[i]
		if !c.Down || c.Began || c.extra {
			return
		}
		if c.ID == id {
			copy(q.q[i:], q.q[i+1:q.n])
			q.n--
			q.merged++
			return
		}
	}
}

// Reset drops what waits and tells the taker that every finger is gone: the
// touch screen was switched off or lost.
// TRLC-LINKS: REQ-HD-019
func (q *Contacts) Reset() {
	q.mu.Lock()
	q.dropAll()
	q.mu.Unlock()
}

// TRLC-LINKS: REQ-HD-019
func (q *Contacts) dropAll() {
	q.n, q.reset = 0, true
	q.resets++
	q.signal()
}

// TRLC-LINKS: REQ-HD-019
func (q *Contacts) signal() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// stats are how many moves were replaced and how often all was dropped.
// TRLC-LINKS: REQ-HD-019
func (q *Contacts) stats() (merged, resets uint64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.merged, q.resets
}
