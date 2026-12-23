package acq

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/labeth/open-sds800xhd/app/internal/mmio"
	"github.com/labeth/open-sds800xhd/app/internal/timebase"
)

// The reduced readout, apart from the readout of every build (readout.go):
// it runs only where the board's fact says that a unit was checked
// (scopeboard.reducedReadout). Its reads differ from ReadWindow's in what
// they write: a piece read switches the compressor off first and moves no
// more than the window.

// reducer is where the samples of a reduced read go.
type reducer struct {
	taker
	// chunk is where the samples of a block are copied to from the uncached
	// window, a piece that stays in the processor's cache at a time.
	chunk []byte
}

// chunkBytes is a chunk's size: half of the processor's 32 KB data cache.
const chunkBytes = 16 << 10

// NewDMA is the readout path over an open window buf on the rawdata region,
// the AXI DMA's registers and the completion interrupt's descriptor.
// TRLC-LINKS: REQ-HD-005
func NewDMA(acq *mmio.Plane, reg mmio.Bus, buf []byte, irq int) *DMA {
	return &DMA{acq: acq, reg: reg, buf: buf, irq: irq}
}

// Reduction asks for a window as the least and the greatest sample of each
// bucket, taken while the samples are moved: nothing longer than a DMA
// block's piece is held, however long the record is.
type Reduction struct {
	Points int // buckets at most
	// Pairs is a record of peak-detect pairs, two words each from every even
	// transfer index: a bucket holds whole pairs, the window starts on one
	// (up to a sample early: Window.At, TriggerAt say where) and an odd word at its end is left out. Which of
	// a bucket's extremes came first is then not known, and each two words
	// are (least, greatest). Without it they are in the order in which the
	// samples first reached them.
	Pairs bool
}

// ReadShort is ReadWindow for a unit that was checked: a piece read is never
// compressed, whatever was read before it, and moves the window only.
// TRLC-LINKS: REQ-HD-005
func (e *Engine) ReadShort(sel Selection, ch, k, n int, piece bool, dst []uint16, yield func()) (Window, error) {
	w, _, err := e.readReduced(sel, ch, k, n, piece, Reduction{}, dst, yield)
	return w, err
}

// ReadExtremes is ReadWindow with the window reduced to the extremes of
// buckets: every sample is moved, uncompressed (a window of 2·M samples and
// more in pieces: the PL's compressor may keep only every nth sample, spec 03
// §4.3), and each counts. Words are then two a bucket of the returned count of
// samples, and there is no Buf.
// TRLC-LINKS: REQ-HD-005
func (e *Engine) ReadExtremes(sel Selection, ch, k, n int, r Reduction, dst []uint16, yield func()) (w Window, bucket int, err error) {
	if r.Points < 1 {
		return Window{}, 0, fmt.Errorf("a reduction to %d buckets", r.Points)
	}
	return e.readReduced(sel, ch, k, n, n >= 2*timebase.PieceSize, r, dst, yield)
}

// readReduced is ReadWindow with a reduction (Points 0: none).
// TRLC-LINKS: REQ-HD-005
func (e *Engine) readReduced(sel Selection, ch, k, n int, piece bool, r Reduction, dst []uint16, yield func()) (Window, int, error) {
	if e.dma == nil {
		return Window{}, 0, errors.New("readout DMA unavailable")
	}
	a := e.acq
	h := e.h
	pos := h.Position(e.posInput(&e.cur, ch))
	w := h.Window(pos, sel.T, k, n, piece)
	// 3. Compression (screen-record reads), then the compressor reset. A
	// piece read is uncompressed: the rate a compressed read left goes back
	// to 0, none.
	if !piece {
		a.Field(0x0D3, 8, 8, 1)
		a.Set(0x0D5, uint16(w.Comp)) //nolint:gosec // G115: a 16-bit register takes the value's low 16 bits
	} else if a.Shadow(0x0D5) != 0 {
		a.Set(0x0D5, 0)
	}
	a.Set(0x0D4, 0, 1, 0)
	// 5.–8. Read mode, buffer, channel, window, read start.
	a.Field(0x0D3, 1, 0, 1)
	a.Set(0x0C9, 0, 1)
	a.Set(0x0CA, 1)
	a.Set(0x0C1, uint16(ch))                  //nolint:gosec // G115: a 16-bit register takes the value's low 16 bits
	a.Set32(0x0C3, 0x0C4, uint32(w.O), 0x7F)  //nolint:gosec // G115: the register pair takes the value's low 32 bits
	a.Set32(0x0C5, 0x0C6, uint32(w.L), 0x3FF) //nolint:gosec // G115: the register pair takes the value's low 32 bits
	a.Set(0x0C2, 0, 1)
	// 9. Transfer: the screen starts at buffer index λ/I + t.
	at := w.ScreenAt(h.I, sel.T)
	want := at + (w.Screen+w.Factor-1)/w.Factor
	total := w.N
	if piece {
		// The PL streams the pieces one after the other; what lies past the
		// window is not fetched.
		total = min(total, (want+7)&^7)
	}
	out := Window{Readout: w, At: min(at, total)}
	// The trigger is screen sample S/2 − 2 − R·τ (spec 03 §4.3, time axis).
	out.TriggerAt = (float64(h.S)/2 - 2 - h.R*e.cur.DelayS*1e6 - float64(k)) / float64(w.Factor)
	t, bucket := &e.reduced.taker, 0
	if r.Points > 0 {
		var start int
		start, bucket, dst = t.reduce(out.At, min(want, total), r, dst)
		out.TriggerAt += float64(out.At - start)
		out.At = start
	} else {
		dst = sized(dst, total)
		*t = taker{left: total, dst: dst}
	}
	if err := e.move(&w, total, yield); err != nil {
		return Window{}, 0, err
	}
	if r.Points > 0 {
		t.flush()
		out.Words = dst
		return out, bucket, nil
	}
	out.Words, out.Buf = dst[out.At:min(want, total)], dst
	return out, bucket, nil
}

// sized returns s with length n, in its own storage where that is long
// enough.
// TRLC-LINKS: REQ-HD-005
func sized(s []uint16, n int) []uint16 {
	if cap(s) < n {
		return make([]uint16, n)
	}
	return s[:n]
}

// move transfers the first total samples of window w to the reducer. Piece 0 of a
// piece read is Head + M samples, every further piece M samples after a
// compressor reset pulse (spec 03 §4.3).
// TRLC-LINKS: REQ-HD-005
func (e *Engine) move(w *timebase.Readout, total int, yield func()) error {
	first := total
	if w.Piece {
		first = min(total, w.Head+timebase.PieceSize)
	}
	if err := e.take(first, yield); err != nil {
		return err
	}
	for done := first; done < total; {
		e.acq.Set(0x0D4, 0, 1, 0)
		k := min(total-done, timebase.PieceSize)
		if err := e.take(k, yield); err != nil {
			return err
		}
		done += k
	}
	return nil
}

// take moves n 16-bit little-endian samples to the reducer in blocks of at most
// maxBlock bytes.
// TRLC-LINKS: REQ-HD-005
func (e *Engine) take(n int, yield func()) error {
	d, t := e.dma, &e.reduced
	if t.chunk == nil {
		t.chunk = make([]byte, chunkBytes)
	}
	for done := 0; done < n; {
		k := min(n-done, maxBlock/2)
		if err := d.block(nil, 2*k); err != nil {
			return err
		}
		for b := d.buf[:2*k]; len(b) > 0 && t.left > 0; {
			c := copy(t.chunk, b)
			t.add(t.chunk[:c])
			b = b[c:]
		}
		done += k
		if yield != nil && done < n {
			yield()
		}
	}
	return nil
}

// taker is where a window's samples go as they arrive: dst as they are, or
// the extremes of each bucket. A block or a chunk ends anywhere in a bucket.
type taker struct {
	skip   int      // samples before the window still to come
	left   int      // samples of the window still to come
	dst    []uint16 // what is still to be filled
	bucket int      // samples a bucket; 0: dst takes the samples
	pairs  bool     // each two words are (least, greatest), whichever came first

	n       int // samples of the bucket under way
	lo, hi  uint16
	hiFirst bool // the greatest was reached before the least
}

// reduce sets t to the reduction r of transfer samples at to end into dst's
// storage, and returns where the window starts, its bucket and dst sized
// for it.
// TRLC-LINKS: REQ-HD-005
func (t *taker) reduce(at, end int, r Reduction, dst []uint16) (start, bucket int, out []uint16) {
	n, unit := end-at, 1
	if r.Pairs {
		at, unit = at&^1, 2
		n = min(n&^1, (end-at)&^1)
	}
	groups := n / unit
	bucket = max(1, (groups+r.Points-1)/r.Points)
	dst = sized(dst, 2*((groups+bucket-1)/bucket))
	bucket *= unit
	*t = taker{skip: at, left: n, dst: dst, bucket: bucket, pairs: r.Pairs}
	return at, bucket, dst
}

// add takes the next samples, an even count of bytes.
// TRLC-LINKS: REQ-HD-005
func (t *taker) add(b []byte) {
	if s := min(t.skip, len(b)/2); s > 0 {
		t.skip -= s
		b = b[2*s:]
	}
	b = b[:2*min(t.left, len(b)/2)]
	t.left -= len(b) / 2
	if t.bucket == 0 {
		d := t.dst[:len(b)/2]
		for i := range d {
			d[i] = binary.LittleEndian.Uint16(b[2*i:])
		}
		t.dst = t.dst[len(d):]
		return
	}
	for len(b) > 0 {
		k := min(t.bucket-t.n, len(b)/2)
		t.part(b[:2*k])
		b = b[2*k:]
		if t.n += k; t.n == t.bucket {
			t.flush()
		}
	}
}

// part takes the next samples of the bucket under way.
// TRLC-LINKS: REQ-HD-005
func (t *taker) part(b []byte) {
	lo, hi := leastGreatest(b)
	low, high := t.n == 0 || lo < t.lo, t.n == 0 || hi > t.hi
	switch {
	case low && high:
		t.hiFirst = firstOf(b, hi) < firstOf(b, lo)
	case low:
		t.hiFirst = true
	case high:
		t.hiFirst = false
	}
	if low {
		t.lo = lo
	}
	if high {
		t.hi = hi
	}
}

// flush ends the bucket under way, if it holds a sample.
// TRLC-LINKS: REQ-HD-005
func (t *taker) flush() {
	if t.n == 0 || len(t.dst) < 2 {
		return
	}
	a, b := t.lo, t.hi
	if t.hiFirst && !t.pairs {
		a, b = b, a
	}
	t.dst[0], t.dst[1] = a, b
	t.dst, t.n = t.dst[2:], 0
}

// leastGreatest are the extremes of the samples in b, at least one.
// TRLC-LINKS: REQ-HD-005
func leastGreatest(b []byte) (lo, hi uint16) {
	lo = binary.LittleEndian.Uint16(b)
	hi = lo
	for ; len(b) >= 8; b = b[8:] {
		v := binary.LittleEndian.Uint64(b)
		p, q, r, s := uint16(v), uint16(v>>16), uint16(v>>32), uint16(v>>48) //nolint:gosec // G115: each takes its own 16 bits
		lo, hi = min(lo, p, q, r, s), max(hi, p, q, r, s)
	}
	for ; len(b) >= 2; b = b[2:] {
		v := binary.LittleEndian.Uint16(b)
		lo, hi = min(lo, v), max(hi, v)
	}
	return lo, hi
}

// firstOf is the index of the first sample of b that is v; b holds one.
// TRLC-LINKS: REQ-HD-005
func firstOf(b []byte, v uint16) int {
	i := 0
	for 2*i+1 < len(b) && binary.LittleEndian.Uint16(b[2*i:]) != v {
		i++
	}
	return i
}
