package scopeboard

import (
	"crypto/sha256"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/sample"
)

// unchangedGolden is what the board's readout did before there was a reduced
// one: this test, run in a tree of commit 4850cc9 with UPDATE_READOUT=1.
// Do not write it anew from a later tree.
const unchangedGolden = "testdata/readout-4850cc9.txt"

// Until a unit was checked the board reads records as it did before the
// reduced readout: the same accesses to the acquisition registers, the DMA
// and the open image's registers, in the same order, with the same values
// and transfer lengths; and the same samples and frames, over record
// lengths, channels, delays, peak detect and every form of window, in fresh
// and in used frames, refusals included.
// TRLC-LINKS: REQ-HD-005
func TestDefaultReadoutIsUnchanged(t *testing.T) {
	var out strings.Builder
	for _, open := range []bool{false, true} {
		for _, c := range []struct {
			tdiv  float64
			depth int
		}{{2e-6, 10_000}, {50e-6, 100_000}, {1e-3, 10_000_000}, {10e-3, 10_000_000}, {20e-3, 100_000}} {
			for _, mask := range []uint{1, 0b1111} {
				for _, delay := range []float64{0, 3.3, -4.9} {
					if c.depth > 1_000_000 && (delay < 0 || c.tdiv > 1e-3 && (delay != 0 || mask != 1)) {
						continue // slow
					}
					for _, mode := range []hal.AcqMode{hal.Normal, hal.PeakDetect} {
						f := newFakePL(open)
						b := fakeBoard(t, f, hal.Request{Channels: on(mask), TimePerDivS: c.tdiv, Depth: c.depth, DelayS: delay * c.tdiv, Mode: mode})
						f.pulses[4711], f.pulses[4712] = lowest, highest
						fmt.Fprintf(&out, "open=%v %gs %d mask=%b delay=%g mode=%d: %s\n", open, c.tdiv, c.depth, mask, delay, mode, trace(t, f, b, on(mask)))
					}
				}
			}
		}
	}
	if os.Getenv("UPDATE_READOUT") == "1" {
		if err := os.WriteFile(unchangedGolden, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	golden, err := os.ReadFile(unchangedGolden)
	if err != nil {
		t.Fatal(err)
	}
	want, got := strings.Split(string(golden), "\n"), strings.Split(out.String(), "\n")
	if len(want) != len(got) {
		t.Fatalf("%d records, want %d", len(got), len(want))
	}
	for i := range want {
		if want[i] != got[i] {
			t.Errorf("the readout is not what it was:\n got %s\nwant %s", got[i], want[i])
		}
	}
}

// trace reads the stored record of b in every way and tells what went over
// the buses and what came back: counts in the clear, all of it in a digest.
func trace(t *testing.T, f *fakePL, b *Board, chs []int) string {
	t.Helper()
	bus, frames := sha256.New(), sha256.New()
	writes, reads, refused := 0, 0, 0
	f.bus = func(plane string, off, v uint32, write bool) {
		if write {
			writes++
		} else {
			reads++
		}
		_, _ = fmt.Fprintf(bus, "%s %x %x %v\n", plane, off, v, write)
	}
	used := &sample.Frame{}
	S := int64(b.eng.Timebase().S)
	first := int64(-b.triggerSample())
	if b.open != nil {
		first, S = int64(-b.open.rec.Pre), int64(b.open.rec.Words())
	}
	read := func(w hal.Window) {
		for i, x := range []*sample.Frame{{}, used} {
			if deep := max(w.Span, S); deep > 1_000_000 && w.Span != 2047 && i == 0 {
				continue // slow
			}
			err := b.Readout().Read(t.Context(), hal.ReadRequest{Record: b.status.Record, Windows: []hal.Window{w}}, []*sample.Frame{x}, func() { _, _ = fmt.Fprintln(bus, "yield") })
			if err != nil {
				refused++
				_, _ = fmt.Fprintf(frames, "%v\n", err)
				continue
			}
			tr := &x.Traces[0]
			_, _ = fmt.Fprintln(frames, x.Content, x.Flags, x.SampleS, x.CaptureS, x.AcqDecim, x.Depth, x.WinPoints, x.TriggerAt, x.TrigKind, x.Seq, x.ContentID, x.Status.Done, len(x.Traces))
			_, _ = fmt.Fprintln(frames, tr.Ch, tr.Valid, tr.Scale, tr.CodesPerDiv, tr.Format)
			for _, s := range [][]uint16{tr.Codes16, tr.Max16, tr.Min16} {
				digest := sha256.New()
				raw := make([]byte, 0, 2*len(s))
				for _, v := range s {
					raw = append(raw, byte(v), byte(v>>8))
				}
				_, _ = digest.Write(raw)
				_, _ = fmt.Fprintf(frames, "%d %x\n", len(s), digest.Sum(nil))
			}
		}
	}
	for _, ch := range slices.Compact([]int{chs[0], chs[len(chs)-1]}) {
		for _, span := range [][2]int64{{0, 0}, {first, S}, {first + S/3 | 1, 2047}, {first + S/2, min(S/2, 60_007)}, {first, S + 9}} {
			for _, want := range []sample.Content{0, sample.RawFullRate, sample.RawDecimated, sample.PeakPairs} {
				for _, points := range []int{0, 700, 4000, int(S)} {
					if S > 1_000_000 && (span[1] == S || span[1] == 0 && (points == 700 || points == int(S) && want != 0)) {
						continue // much as another, and slow
					}
					read(hal.Window{Role: hal.Main, Channels: []int{ch}, StartSample: span[0], Span: span[1], Points: points, Want: want})
				}
			}
		}
	}
	if b.open == nil {
		var tr sample.Trace
		err := b.Readout().Export(t.Context(), b.status.Record, chs[0], &tr)
		_, _ = fmt.Fprintln(frames, "export", err, tr.Valid)
	}
	return fmt.Sprintf("%d writes %d reads %d words %d refused bus %x frames %x", writes, reads, f.words, refused, bus.Sum(nil)[:12], frames.Sum(nil)[:12])
}
