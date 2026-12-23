package scopeboard

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/sample"
	"github.com/labeth/open-sds800xhd/app/internal/openpl"
)

func readOne(tb testing.TB, b *Board, w hal.Window) *sample.Frame {
	tb.Helper()
	f := &sample.Frame{}
	if err := b.Readout().Read(tb.Context(), hal.ReadRequest{Record: b.status.Record, Windows: []hal.Window{w}}, []*sample.Frame{f}, nil); err != nil {
		tb.Fatalf("read %+v: %v", w, err)
	}
	return f
}

// every is window w word for word: samples, or a peak record's pairs.
func every(w hal.Window, peak bool) hal.Window {
	w.Points, w.Want = int(w.Span), sample.RawDecimated
	if peak {
		w.Points, w.Want = 0, sample.PeakPairs
	}
	return w
}

// held checks env, window w reduced, against raw, the same window word for
// word: each bucket holds its samples' extremes, in the order they were
// reached where the frame says so, the time axes agree and the trigger lies
// at the same place to a tenth of a column.
func held(t *testing.T, env, raw *sample.Frame, w hal.Window) {
	t.Helper()
	if env.Content != sample.PeakPairs || env.Len()%2 != 0 || env.Len() > 2*w.Points {
		t.Fatalf("%v, %d values for %d buckets", env.Content, env.Len(), w.Points)
	}
	x, y := env.Traces[0].Codes16, raw.Traces[0].Codes16[:raw.Traces[0].Valid]
	n := int(math.Round(2 * env.SampleS / raw.SampleS))
	if len(x) != 2*((len(y)+n-1)/n) {
		t.Fatalf("%d values in buckets of %d for %d samples", len(x), n, len(y))
	}
	for b := range len(x) / 2 {
		in := y[b*n : min(len(y), (b+1)*n)]
		lo, hi := slices.Min(in), slices.Max(in)
		first, second := x[2*b], x[2*b+1]
		if min(first, second) != lo || max(first, second) != hi {
			t.Fatalf("bucket %d of %d holds %#x, %#x; its samples lie from %#x to %#x", b, n, first, second, lo, hi)
		}
		if !env.Flags.Has(sample.Ordered) && first > second {
			t.Fatalf("bucket %d is (%#x, %#x) and says nothing of an order", b, first, second)
		}
	}
	column := float64(raw.WinPoints) * raw.SampleS / 1000
	if d := env.TriggerAt*env.SampleS - raw.TriggerAt*raw.SampleS; math.Abs(d) > column/10 {
		t.Errorf("the trigger lies %g columns off", d/column)
	}
	if d := float64(env.WinPoints)*env.SampleS - float64(raw.WinPoints)*raw.SampleS; math.Abs(d) > env.SampleS {
		t.Errorf("the screen is %g s longer", d)
	}
}

// The reduced picture against the whole record, over depths, times a
// division, delays, zoom windows, channels and peak detect, on both images.
// TRLC-LINKS: REQ-HD-005
func TestReducedAgainstWhole(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for _, open := range []bool{false, true} {
		for _, c := range []struct {
			tdiv  float64
			depth int
		}{{2e-6, 10_000}, {50e-6, 1_000_000}, {200e-6, 1_000_000}, {500e-6, 10_000_000}, {1e-3, 10_000_000}, {20e-3, 1_000_000}} {
			for _, mask := range []uint{1, 0b110, 0b1011, 0b1111} {
				for _, delay := range []float64{0, 3.3, -4.9, 5.2} {
					for _, mode := range []hal.AcqMode{hal.Normal, hal.PeakDetect} {
						if (delay != 0 || mode != hal.Normal || c.depth == 10_000_000) && mask != 1 && mask != 0b1111 {
							continue
						}
						name := fmt.Sprintf("open=%v/%gs/%d/mask%b/delay%g/mode%d", open, c.tdiv, c.depth, mask, delay, mode)
						t.Run(name, func(t *testing.T) {
							f := newFakePL(open)
							b := reducedBoard(t, f, hal.Request{Channels: on(mask), TimePerDivS: c.tdiv, Depth: c.depth, DelayS: delay * c.tdiv, Mode: mode})
							peak := peakActive(b.eng.Timebase())
							if open {
								peak = b.open.rec.Mode == openpl.Peak
							}
							full, err := screenReader(t, b).ScreenWindow(hal.ScreenRequest{PosFrac: .5, Envelope: true})
							if err != nil {
								t.Fatal(err)
							}
							if (full.Points > 0) != (full.Span > screenRaw) {
								t.Fatalf("the screen window of %d samples has %d points", full.Span, full.Points)
							}
							if !peak {
								for range 20 {
									f.pulses[rng.IntN(int(full.Span))] = []uint16{lowest, highest}[rng.IntN(2)]
								}
							}
							for i, ch := range on(mask) {
								w := full
								if i > 0 || !open && w.Points == 0 {
									// a zoom window anywhere in the record
									w.Span = 1 + rng.Int64N(full.Span)
									w.StartSample += rng.Int64N(full.Span - w.Span + 1)
									if peak {
										w.StartSample, w.Span = w.StartSample&^1, max(w.Span&^1, 2)
										w.StartSample = max(w.StartSample, full.StartSample)
									}
								}
								w.Channels, w.Points, w.Want = []int{ch}, screenBuckets, sample.PeakPairs
								if open && w.Span <= screenBuckets {
									continue // the engine delivers so few as words
								}
								raw, env := readOne(t, b, every(w, peak)), readOne(t, b, w)
								held(t, env, raw, w)
								if !peak && !open && f.comp > 0 {
									t.Error("the PL's compressor ran")
								}
							}
						})
					}
				}
			}
		}
	}
}

// A pulse one sample wide at the first, the last, a middle and each block's
// and piece's edge sample of a 10 M record is in its picture, at its place,
// before or after the bucket's other extreme as it occurred.
// TRLC-LINKS: REQ-HD-005
func TestOneSamplePulseInTheReducedPicture(t *testing.T) {
	f := newFakePL(false)
	b := reducedBoard(t, f, hal.Request{Channels: []int{0}, TimePerDivS: 1e-3, Depth: 10_000_000})
	w, err := screenReader(t, b).ScreenWindow(hal.ScreenRequest{Envelope: true})
	if err != nil {
		t.Fatal(err)
	}
	w.Channels = []int{0}
	S := int(w.Span)
	// the record index of the screen's first sample, found with a full-rate look
	first := -1
	z := readOne(t, b, hal.Window{Channels: []int{0}, StartSample: w.StartSample, Span: 4000, Want: sample.RawFullRate})
	for o := f.first; o < f.first+20_000; o++ {
		if slices.Equal(z.Traces[0].Codes16[:64], f.noiseFrom(o, 64)) {
			first = o
			break
		}
	}
	if first < 0 {
		t.Fatal("the screen's first sample is not found")
	}
	for _, at := range []int{0, 1, S / 2, S - 1, 3_499_000, 3_500_001, 5_000_000 - first, 5_000_001, 6_999_999, S - 2500} {
		clear(f.pulses)
		f.pulses[first+at] = highest
		e := readOne(t, b, w)
		x := e.Traces[0].Codes16
		i := slices.Index(x, highest)
		if i < 0 {
			t.Errorf("the pulse at sample %d is lost", at)
			continue
		}
		if bucket := S / screenBuckets; i/2 != at/bucket {
			t.Errorf("the pulse at sample %d lies in bucket %d", at, i/2)
		}
	}
}

func (f *fakePL) noiseFrom(o, n int) []uint16 {
	out := make([]uint16, n)
	for i := range out {
		out[i] = f.at(0, o+i)
	}
	return out
}

// What a live picture costs. On the open image a 10 M record moves at most
// two words for each of 4,000 buckets a channel; on the maker's image the
// transfer is the record's, and what is held is not, and nothing is allocated
// once the frames have their storage.
// TRLC-LINKS: REQ-HD-005
func TestReducedPictureCost(t *testing.T) {
	for _, open := range []bool{false, true} {
		f := newFakePL(open)
		b := reducedBoard(t, f, hal.Request{Channels: on(0b1111), TimePerDivS: 2e-3, Depth: 10_000_000})
		sr := screenReader(t, b)
		w, err := sr.ScreenWindow(hal.ScreenRequest{Envelope: true})
		if err != nil {
			t.Fatal(err)
		}
		if w.Span < 5_000_000 {
			t.Fatalf("a record of %d samples: not the deep one asked for", w.Span)
		}
		req := hal.ReadRequest{Record: b.status.Record}
		fs := make([]*sample.Frame, 4)
		for ch := range fs {
			fs[ch] = &sample.Frame{}
			w.Channels = []int{ch}
			req.Windows = append(req.Windows, w)
		}
		pass := func() {
			if err := b.Readout().Read(t.Context(), req, fs, nil); err != nil {
				t.Fatal(err)
			}
		}
		pass()
		f.words = 0
		pass()
		if most := 4 * 2 * screenBuckets; open && f.words > most {
			t.Errorf("the open image moved %d words for a picture, at most %d", f.words, most)
		}
		if most := 4 * (int(w.Span) + 4000); !open && f.words > most {
			t.Errorf("the maker's image moved %d words for 4 × %d samples", f.words, w.Span)
		}
		for _, x := range fs {
			if n := cap(x.Traces[0].Codes16) + cap(x.Traces[0].Min16) + cap(x.Traces[0].Max16); n > 2*screenBuckets+1024 {
				t.Errorf("open %v: a picture of %d samples holds %d words", open, w.Span, n)
			}
		}
		// the open image's readout engine takes a buffer for each window
		if n := testing.AllocsPerRun(2, pass); n != 0 && !open || n > 8*4 {
			t.Errorf("open %v: %g allocations a picture", open, n)
		}
	}
}

// A detail window of a 10 M record moves itself, not a piece of 5 M; and
// after a compressed read a piece read is not compressed.
// TRLC-LINKS: REQ-HD-005
func TestPieceReadMovesTheWindow(t *testing.T) {
	f := newFakePL(false)
	b := reducedBoard(t, f, hal.Request{Channels: []int{0}, TimePerDivS: 1e-3, Depth: 10_000_000})
	z := hal.Window{Channels: []int{0}, StartSample: 0, Span: 2048, Want: sample.RawFullRate}
	before := readOne(t, b, z)
	if f.words > 2048+4000 {
		t.Errorf("%d words moved for 2048 samples", f.words)
	}
	if c := readOne(t, b, hal.Window{Channels: []int{0}}); c.Len() != 5_000_000 || f.comp != 1 {
		t.Fatalf("the main window is %d values, %d compressed reads", c.Len(), f.comp)
	}
	after := readOne(t, b, z)
	if !slices.Equal(before.Traces[0].Codes16, after.Traces[0].Codes16) || f.comp != 1 {
		t.Error("the piece read after a compressed read is compressed")
	}
}

// What the screen window is, for each request, about the limits.
// TRLC-LINKS: REQ-HD-005
func TestScreenWindow(t *testing.T) {
	for _, c := range []struct {
		tdiv float64
		span int64
	}{{10e-6, 100_000}, {20e-6, 200_000}, {100e-6, 1_000_000}, {200e-6, 2_000_000}} {
		b := reducedBoard(t, newFakePL(false), hal.Request{Channels: []int{0, 1}, TimePerDivS: c.tdiv, Depth: 10_000_000})
		sr := screenReader(t, b)
		for bits := range 4 {
			q := hal.ScreenRequest{PosFrac: .3, PreRoom: 99, Envelope: bits&1 != 0, Record: bits&2 != 0}
			w, err := sr.ScreenWindow(q)
			if err != nil {
				t.Fatal(err)
			}
			if w.Span != c.span {
				t.Fatalf("%g s/div: %d samples, want %d", c.tdiv, w.Span, c.span)
			}
			reduced := q.Envelope && c.span > screenRaw
			if q.Record {
				reduced = c.span > wholeMost
			}
			if (w.Points == screenBuckets && w.Want == sample.PeakPairs) != reduced || !reduced && (w.Points != 0 || w.Want != 0) {
				t.Errorf("%d samples, %+v: %+v", c.span, q, w)
			}
			w.Channels = []int{0}
			if k, err := b.planWindow(w); err != nil || k.k != 0 {
				t.Errorf("the window starts on screen sample %d: %v", k.k, err)
			}
		}
		if b.open, _ = fakeOpen(newFakePL(true)); true {
			b.open.rec = openpl.Record{Pre: 1_000_000, Post: 1_000_000}
			if w, err := sr.ScreenWindow(hal.ScreenRequest{Record: true}); err != nil || w.Points != screenBuckets || w.StartSample != -1_000_000 || w.Span != 2_000_001 {
				t.Errorf("the open image's record: %+v, %v", w, err)
			}
			b.open.pl.ID.Caps = 0
			if w, _ := sr.ScreenWindow(hal.ScreenRequest{Record: true, Envelope: true}); w.Points != 0 {
				t.Errorf("an image without reductions is asked for one: %+v", w)
			}
		}
		b.stored = false
		if _, err := sr.ScreenWindow(hal.ScreenRequest{}); err == nil {
			t.Error("a window without a record")
		}
	}
}

// The order given to the open image's pairs.
// TRLC-LINKS: REQ-HD-005
func TestOrderPairs(t *testing.T) {
	for _, c := range []struct {
		in     []uint16
		follow bool
		want   []uint16
	}{
		{nil, true, nil},
		{[]uint16{9, 1}, true, []uint16{1, 9}},
		{[]uint16{9, 1, 9, 8}, false, []uint16{1, 9, 8, 9}},
		{[]uint16{1, 1, 9, 1, 9, 9}, true, []uint16{1, 1, 1, 9, 9, 9}}, // a rise
		{[]uint16{9, 1, 1, 1}, true, []uint16{9, 1, 1, 1}},             // a fall in the first bucket
		{[]uint16{9, 9, 9, 1, 1, 1}, true, []uint16{9, 9, 9, 1, 1, 1}}, // a fall
		{[]uint16{2, 1, 9, 1, 2, 1}, true, []uint16{1, 2, 1, 9, 2, 1}}, // a pulse
		{[]uint16{5, 5, 6, 4, 0xFFFF, 0}, true, []uint16{5, 5, 4, 6, 0, 0xFFFF}},
	} {
		got := slices.Clone(c.in)
		orderPairs(got, c.follow)
		if !slices.Equal(got, c.want) {
			t.Errorf("%v (follow %v): %v, want %v", c.in, c.follow, got, c.want)
		}
	}
}

// reducedBoard is fakeBoard with the reduced readout on, as on a unit that
// was checked.
func reducedBoard(tb testing.TB, f *fakePL, r hal.Request) *Board {
	tb.Helper()
	b := fakeBoard(tb, f, r)
	b.UseReducedReadout(true)
	return b
}

// screenReader is b's readout, which places the screen's window.
func screenReader(tb testing.TB, b *Board) hal.ScreenReader {
	tb.Helper()
	sr, ok := b.Readout().(hal.ScreenReader)
	if !ok {
		tb.Fatal("the readout places no screen window")
	}
	return sr
}
