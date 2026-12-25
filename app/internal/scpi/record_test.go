package scpi

import (
	"testing"

	"github.com/labeth/open-dso-core/engine"
	"github.com/labeth/open-dso-core/sample"
	core "github.com/labeth/open-dso-core/scpi"
)

// A channel that was off when the record was taken has no waveform, no
// measurement and no mask: never a line at 0 V.
// TRLC-LINKS: REQ-HD-009
func TestAChannelNotInTheRecord(t *testing.T) {
	x := &fake{s: Defaults(4), run: core.Triggered}
	w := square(1000)
	tr := sample.Trace{Format: sample.CodeFormat{Bits: 12, Storage: sample.U16, Shift: 4, Mid: 0x8000}, Codes16: w, Valid: len(w), Scale: sample.Scale{PerCode: 1.0 / 7680, Zero: 0x8000}, CodesPerDiv: 7680}
	off := tr
	off.Ch, off.Unread, off.Codes16 = 1, true, make([]uint16, 1000)
	for i := range off.Codes16 {
		off.Codes16[i] = 0x8000
	}
	x.f = &sample.Frame{SampleS: 1e-9, TriggerAt: 500, WinPoints: 1000, Traces: []sample.Trace{tr, off}}
	mask := engine.NewFrameMask()
	d, err := Dialect(Config{Channels: 4, Mask: mask, Measure: measureQ8})
	if err != nil {
		t.Fatal(err)
	}
	e := core.New(d, x)
	run(t, e, [][2]string{
		{":WAV:SOUR C2;:WAV:DATA?", "C2:WF DAT2,#9000000000\n\n"},
		{"C2:WF? DAT2", "C2:WF DAT2,#9000000000\n\n"},
		{":MEAS:SIMP:SOUR C2;:MEAS:SIMP:VAL? PKPK", ""},
		{"*CLS;:MTES:SOUR C2;:MTES:MASK:CRE 0.2,0.5", ""},
		{":SYST:ERR?", "-221,\"Settings conflict;mask: no waveform of the source to build it from\"\n"},
	})
	if got := preambleOf(t, e); got.points != 0 {
		t.Errorf("the descriptor counts %d points", got.points)
	}
	if mask.Counts().Set {
		t.Error("a mask was built round a channel nobody sampled")
	}
}
