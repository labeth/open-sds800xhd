package acq

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/labeth/open-sds800xhd/app/internal/timebase"
)

// Selection is a stored frame (or one segment of a sequence) selected for
// readout: the frame-selection steps of spec 03 §4.3 have run.
type Selection struct {
	Segment int
	Phi, T  int    // trigger fine value φ and t = ⌊φ/I⌋
	StampUs uint64 // the 48-bit frame timestamp, µs (spec 03 §6.3)
	resume  bool   // a history pause to undo at the end
}

// ErrNoRecord is a readout without a stored record (spec 03 §4.2).
var ErrNoRecord = errors.New("no record in the record memory")

// BeginRead runs the frame selection of spec 03 §4.3 steps 0–2 and 4 for
// segment seg (0 outside sequence mode; spec 03 §6.2 for k > 0). The
// acquisition must be halted. Every BeginRead is closed by EndRead.
func (e *Engine) BeginRead(seg int) (Selection, error) {
	a := e.acq
	sel := Selection{Segment: seg}
	// 0. History pause, if not paused already.
	if a.Shadow(0x0F8)&0x100 == 0 {
		a.Field(0x0F8, 8, 8, 1)
		sel.resume = true
	}
	// 1., 2. Freeze the frame, select the segment.
	a.Set(0x01E, 1)
	cnt := a.Shadow(0x018) & 0x7FF
	a.Set(0x018, 0x1000|cnt)
	a.Set(0x04D, uint16(seg))               //nolint:gosec // G115: a 16-bit register takes the value's low 16 bits
	a.Field(0x05B, 8, 8, uint16(seg>>16)&1) //nolint:gosec // G115: a 16-bit register takes the value's low 16 bits
	// 4. Trigger interpolation value and timestamp.
	sel.Phi, sel.StampUs = e.selectSegment(cnt)
	sel.T = sel.Phi / e.h.I
	return sel, nil
}

// selectSegment is the read-start pulse of the selected segment and the
// reads it latches: the fine value φ and the timestamp.
func (e *Engine) selectSegment(cnt uint16) (phi int, stamp uint64) {
	a := e.acq
	a.Set(0x018, 0x3000|cnt, 0x1000|cnt)
	a.Poll(0x0A4, 1, true, 100000, time.Microsecond)
	aa, a6 := a.HW(0x0AA), a.HW(0x0A6)
	hi, mid, lo := a.HW(0x0E8), a.HW(0x01D), a.HW(0x01C)
	return fineValue(e.h, a6, aa), uint64(hi)<<32 | uint64(mid)<<16 | uint64(lo)
}

// EndRead is step 10 of spec 03 §4.3.
func (e *Engine) EndRead(sel Selection) {
	a := e.acq
	a.Set(0x0CA, 0)
	a.Set(0x018, a.Shadow(0x018)&0x7FF)
	a.Set(0x01E, 0)
	e.mp.Set(0x148, 1)
	if sel.resume {
		a.Field(0x0F8, 8, 8, 0)
	}
}

// Window is what one channel pass delivered.
type Window struct {
	timebase.Readout
	Words     []uint16 // the window's samples, first screen sample first; or its extremes (Bucket)
	TriggerAt float64  // index in the window's delivered samples of the trigger, sub-sample
	// Buf is the whole transfer and At the index of the window's first
	// sample in it: words that come in groups aligned to the transfer
	// (peak-detect pairs) are regrouped from there. A reduced window has no
	// Buf.
	Buf []uint16
	At  int
	// Bucket is the samples of one bucket of a reduced window, whose Words
	// are two a bucket; 0: Words are the samples.
	Bucket int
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

// ReadWindow reads n screen samples from screen sample k of channel ch of
// the selected frame into dst's storage (grown when short): spec 03 §4.3
// steps 3 and 5–9. A screen-record read (piece false) is compressed by the
// PL once n ≥ 2·M; a piece read is uncompressed and reads only the pieces
// that hold the window. yield runs between DMA blocks.
func (e *Engine) ReadWindow(sel Selection, ch, k, n int, piece bool, dst []uint16, yield func()) (Window, error) {
	return e.readWindow(sel, ch, k, n, piece, Reduction{}, dst, yield)
}

// ReadExtremes is ReadWindow with the window reduced to the extremes of
// buckets: every sample is moved, uncompressed (a window of 2·M samples and
// more in pieces: the PL's compressor may keep only every nth sample, spec 03
// §4.3), and each counts.
// TRLC-LINKS: REQ-HD-005
func (e *Engine) ReadExtremes(sel Selection, ch, k, n int, r Reduction, dst []uint16, yield func()) (Window, error) {
	if r.Points < 1 {
		return Window{}, fmt.Errorf("a reduction to %d buckets", r.Points)
	}
	return e.readWindow(sel, ch, k, n, n >= 2*timebase.PieceSize, r, dst, yield)
}

// TRLC-LINKS: REQ-HD-005
func (e *Engine) readWindow(sel Selection, ch, k, n int, piece bool, r Reduction, dst []uint16, yield func()) (Window, error) {
	if e.dma == nil {
		return Window{}, errors.New("readout DMA unavailable")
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
	t := &e.take
	if r.Points > 0 {
		start, bucket, d := t.reduce(out.At, min(want, total), r, dst)
		out.TriggerAt += float64(out.At - start)
		out.At, out.Bucket, dst = start, bucket, d
	} else {
		dst = sized(dst, total)
		*t = taker{left: total, dst: dst}
	}
	if err := e.move(&w, total, t, yield); err != nil {
		return Window{}, err
	}
	if r.Points > 0 {
		t.flush()
		out.Words = dst
		return out, nil
	}
	out.Words, out.Buf = dst[out.At:min(want, total)], dst
	return out, nil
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

// move transfers the first total samples of window w to t. Piece 0 of a
// piece read is Head + M samples, every further piece M samples after a
// compressor reset pulse (spec 03 §4.3).
// TRLC-LINKS: REQ-HD-005
func (e *Engine) move(w *timebase.Readout, total int, t *taker, yield func()) error {
	first := total
	if w.Piece {
		first = min(total, w.Head+timebase.PieceSize)
	}
	if err := e.dma.words(first, t, yield); err != nil {
		return err
	}
	for done := first; done < total; {
		e.acq.Set(0x0D4, 0, 1, 0)
		k := min(total-done, timebase.PieceSize)
		if err := e.dma.words(k, t, yield); err != nil {
			return err
		}
		done += k
	}
	return nil
}

// words moves n 16-bit little-endian samples to t in blocks of at most
// maxBlock bytes.
// TRLC-LINKS: REQ-HD-005
func (d *DMA) words(n int, t *taker, yield func()) error {
	for done := 0; done < n; {
		k := min(n-done, maxBlock/2)
		if err := d.block(nil, 2*k); err != nil {
			return err
		}
		for b := d.buf[:2*k]; len(b) > 0 && t.left > 0; {
			c := copy(d.chunk, b)
			t.add(d.chunk[:c])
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

// StoredRecord reports whether the record memory holds a record to read
// (spec 03 §4.2).
func (e *Engine) StoredRecord() bool {
	a := e.acq
	return a.HW(0x02F)&0x8000 != 0 || a.HW(0x026) != 0 || a.HW(0x05B)&0x200 != 0 ||
		a.HW(0x120)&0x100 != 0 || a.HW(0x122) != 0 || a.HW(0x121)&1 != 0
}

// Scale is channel ch's word scale as applied now, for a frame read now.
func (e *Engine) Scale(ch int) Scale { return scaleOf(e.cur.Ch[ch], e.FE.Derived(ch)) }
