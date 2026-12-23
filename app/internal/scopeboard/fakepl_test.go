package scopeboard

import (
	"encoding/binary"
	"math/bits"
	"syscall"
	"testing"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-sds800xhd/app/internal/acq"
	hwboard "github.com/labeth/open-sds800xhd/app/internal/board"
	"github.com/labeth/open-sds800xhd/app/internal/mmio"
	"github.com/labeth/open-sds800xhd/app/internal/openpl"
	"github.com/labeth/open-sds800xhd/app/internal/platform"
)

// fakePL is a record memory without hardware: the read registers of the
// maker's image (spec 03 §4.3) or the readout engine of the open one (spec
// 20 §6.4) decide what the DMA moves into the window, and what it moved is
// counted.
type fakePL struct {
	regs [mmio.NumRegs]uint32
	mem  map[uint32]uint32 // the open plane
	buf  []byte
	open bool

	noise  []uint16       // the record: a power of two of codes, repeated
	pulses map[int]uint16 // over it, by record index

	n     int // bytes of the block under way
	first int // record index of the last read's first sample
	pos   int // samples streamed since the read start
	words int // moved in all
	comp  int // reads with the compressor on

	bus func(plane string, off, v uint32, write bool) // hears every access; nil: nobody
}

const lowest, highest = 0x0810, 0xF7E0

func newFakePL(open bool) *fakePL {
	f := &fakePL{mem: map[uint32]uint32{}, buf: make([]byte, acq.MaxBlock), open: open, noise: make([]uint16, 1<<16), pulses: map[int]uint16{}}
	x := uint32(1)
	for i := range f.noise {
		x = x*1664525 + 1013904223
		f.noise[i] = uint16(0x7000+x>>20) &^ 15
	}
	return f
}

// at is sample i of channel ch's record.
func (f *fakePL) at(ch, i int) uint16 {
	if v, ok := f.pulses[i]; ok {
		return v
	}
	return f.noise[(i+ch*777)&(len(f.noise)-1)]
}

// put fills the window with n samples from record sample first, step apart.
func (f *fakePL) put(ch, first, step, n int) {
	for i := range n {
		binary.LittleEndian.PutUint16(f.buf[2*i:], f.noise[(first+i*step+ch*777)&(len(f.noise)-1)])
	}
	for at, v := range f.pulses {
		if d := at - first; d >= 0 && d < n*step && d%step == 0 {
			binary.LittleEndian.PutUint16(f.buf[2*(d/step):], v)
		}
	}
	f.words += n
}

// block is a DMA block of the maker's image.
func (f *fakePL) block() {
	delta := int(4 * (f.regs[0x10E] - f.regs[0x092]) & 0xFFFF)
	if delta <= 0 || delta > 160 {
		delta = 80
	}
	step := 1
	if r := int(f.regs[0x0D5]); r > 0 && r < 0x1000 {
		step = 2 * r
		if f.pos == 0 {
			f.comp++
		}
	}
	n := f.n / 2
	o := int(f.regs[0x0C3] | f.regs[0x0C4]<<16)
	if f.pos == 0 {
		f.first = delta * o
	}
	f.put(int(f.regs[0x0C1]), delta*o+f.pos*step, step, n)
	f.pos += n
}

// acqBus is the register plane.
type acqBus struct{ f *fakePL }

// heard tells bus of an access.
func (f *fakePL) heard(plane string, off, v uint32, write bool) {
	if f.bus != nil {
		f.bus(plane, off, v, write)
	}
}

func (b acqBus) Read32(off uint32) uint32 {
	b.f.heard("acq", off, 0, false)
	switch off / 4 {
	case 0x0A4, 0x02F:
		return 0xFFFF
	case 0x0A6, 0x0AA:
		return 0
	}
	return b.f.regs[off/4]
}

func (b acqBus) Write32(off, v uint32) {
	b.f.heard("acq", off, v, true)
	b.f.regs[off/4] = v
	if off/4 == 0x0C2 && v == 1 {
		b.f.pos = 0
	}
	if off/4 == 0x0C8 && v == 1 {
		b.f.block()
	}
}

// dmaBus is the AXI DMA.
type dmaBus struct{ f *fakePL }

func (b dmaBus) Read32(off uint32) uint32 {
	b.f.heard("dma", off, 0, false)
	return 0
}

func (b dmaBus) Write32(off, v uint32) {
	b.f.heard("dma", off, v, true)
	if off == hwboard.S2MMLen {
		b.f.n = int(v)
	}
}

// openBus is the open plane: the readout engine over a ring that starts at
// ring word 0.
type openBus struct{ f *fakePL }

func (b openBus) Read32(off uint32) uint32 {
	b.f.heard("open", off, 0, false)
	if off == openpl.ReadoutStatus {
		return 0
	}
	return b.f.mem[off]
}

func (b openBus) Write32(off, v uint32) {
	f := b.f
	f.heard("open", off, v, true)
	f.mem[off] = v
	if off != openpl.ReadoutCtrl || v != 1 {
		return
	}
	ch, first, count := int(f.mem[openpl.ReadoutSrc]&3), int(f.mem[openpl.ReadoutStart]), int(f.mem[openpl.ReadoutCount])
	mode, k := f.mem[openpl.ReadoutMode]&3, int(f.mem[openpl.ReadoutMode]>>8)
	ring := 32 * int(f.mem[openpl.ACQRecGroups])
	if ring <= 0 {
		ring = 1 << 40
	}
	out := 0
	put := func(v uint16) {
		binary.LittleEndian.PutUint16(f.buf[2*out:], v)
		out++
	}
	switch mode {
	case openpl.ReadWords:
		for i := range count {
			put(f.at(ch, (first+i)%ring))
		}
	case openpl.ReadNth:
		for i := 0; i < count; i += k {
			put(f.at(ch, (first+i)%ring))
		}
	case openpl.ReadMinMax:
		for i := 0; i < count; i += k {
			lo, hi := uint16(0xFFFF), uint16(0)
			for j := i; j < min(count, i+k); j++ {
				v := f.at(ch, (first+j)%ring)
				lo, hi = min(lo, v), max(hi, v)
			}
			put(hi)
			put(lo)
		}
	}
	f.words += out
}

type noSPI struct{}

func (noSPI) Write(int, ...byte)           {}
func (noSPI) Xfer(_ int, tx []byte) []byte { return make([]byte, len(tx)) }

// dmaOf is the DMA path over f, its interrupt always due.
func dmaOf(tb testing.TB, f *fakePL, plane *mmio.Plane) *acq.DMA {
	tb.Helper()
	fd, _, e := syscall.Syscall(syscall.SYS_EVENTFD2, 1, 0, 0)
	if e != 0 {
		tb.Skipf("no event descriptor here: %v", e)
	}
	tb.Cleanup(func() { _ = syscall.Close(int(fd)) })
	return acq.NewDMA(plane, dmaBus{f}, f.buf, int(fd))
}

// fakeBoard is the board on f, a record of request r taken with the
// channels r names, stored and halted.
func fakeBoard(tb testing.TB, f *fakePL, r hal.Request) *Board {
	tb.Helper()
	plane, mp := mmio.NewPlane("acq", acqBus{f}), mmio.NewPlane("map", acqBus{newFakePL(false)})
	b := &Board{log: &platform.Log{}, id: platform.Identity{Channels: 4, BandwidthMHz: 200}, staged: acq.DefaultSettings()}
	b.regs = &hwboard.Board{ACQ: plane, MAP: mp, AXIDMA: dmaBus{f}}
	b.dma = dmaOf(tb, f, plane)
	b.eng = acq.New(b.regs, noSPI{}, b.id, b.dma, func(string, ...any) {})
	for c := range 4 {
		if _, err := b.FrontEnd().Set(c, hal.Channel{VoltsDiv: 1, Probe: 1, Coupling: hal.DC}); err != nil {
			tb.Fatal(err)
		}
	}
	p, err := b.Planner().Plan(r)
	if err != nil {
		tb.Fatal(err)
	}
	if err := b.Acquirer().Configure(p); err != nil {
		tb.Fatal(err)
	}
	b.eng.Commit(b.staged)
	b.state, b.stored, b.seq = hal.Idle, true, b.seq+1
	b.status = hal.Status{Done: true, Triggered: true, Record: hal.RecordID{Seq: 1}}
	if !f.open {
		return b
	}
	rec, err := b.openRecord(&b.staged)
	if err != nil {
		tb.Fatal(err)
	}
	if b.open, err = fakeOpen(f); err != nil {
		tb.Fatal(err)
	}
	b.open.rec, b.open.segs, b.open.winS = rec, 1, rec.Words()
	b.open.st.Pos = rec.Pre
	f.mem[openpl.ACQRecGroups] = uint32(rec.Groups)
	return b
}

// on is the channels of a mask.
func on(mask uint) []int {
	var cs []int
	for ; mask != 0; mask &= mask - 1 {
		cs = append(cs, bits.TrailingZeros(mask))
	}
	return cs
}

// fakeOpen is the open image over f.
func fakeOpen(f *fakePL) (*openBackend, error) {
	manifest := uint64(openpl.Manifest)
	f.mem[openpl.IDMagic], f.mem[openpl.IDABI] = openpl.Magic, openpl.ABIMajor<<16
	f.mem[openpl.IDManifestLo], f.mem[openpl.IDManifestHi] = uint32(manifest), uint32(manifest>>32)
	f.mem[openpl.IDCaps] = openpl.CapReducer
	f.mem[openpl.IDGeometry] = 500<<16 | 4<<8 | 8
	pl, err := openpl.New(openBus{f}, openBus{f})
	return &openBackend{pl: pl}, err
}
