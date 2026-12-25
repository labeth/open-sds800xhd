package scpi

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/labeth/open-dso-core/engine"
	"github.com/labeth/open-dso-core/instrument"
	"github.com/labeth/open-dso-core/sample"
	core "github.com/labeth/open-dso-core/scpi"
)

// wavedesc is the fields of a descriptor a host converts samples with.
type wavedesc struct {
	points                    int
	gain, codes, offset, step float64
	delay, probe              float64
	tdiv                      int
}

func preambleOf(t *testing.T, e *core.Engine) wavedesc {
	t.Helper()
	b := e.Exec([]byte(":WAV:PRE?"))
	i := strings.Index(string(b), "WAVEDESC")
	if i < 0 || len(b) < i+346 {
		t.Fatalf("preamble %q", b)
	}
	b = b[i:]
	le := binary.LittleEndian
	f := func(o int) float64 { return float64(math.Float32frombits(le.Uint32(b[o:]))) }
	return wavedesc{
		points: int(int32(le.Uint32(b[116:]))), gain: f(156), offset: f(160), codes: f(164), step: f(176),
		delay: math.Float64frombits(le.Uint64(b[180:])), tdiv: int(le.Uint16(b[324:])), probe: f(328),
	}
}

func (w wavedesc) volts(code float64) float64 { return code*w.gain/w.codes - w.offset }

// A held record keeps its volts and times over SCPI whatever is set since:
// the descriptor states the scale the record was taken with.
// TRLC-LINKS: REQ-HD-009
func TestPreambleIsTheRecords(t *testing.T) {
	e, x := newEngine(t)
	x.s.TimeDivS = 100e-9
	x.f.Snapshot.TdivS = 100e-9
	x.f.Traces[0].Probe = 1
	x.f.Traces[0].Scale.OffsetV = .25
	x.s.Channels[0].OffsetV = .25
	x.s.Running = false
	before := preambleOf(t, e)
	if v := before.volts(7680); math.Abs(v-.75) > 1e-6 || before.tdiv != 8 {
		t.Fatalf("a code a division up reads %g V, tdiv %d", v, before.tdiv)
	}
	for _, set := range []string{":CHAN1:SCAL 0.1", ":CHAN1:OFFS 0", ":TIM:SCAL 1E-3"} {
		e.Exec([]byte(set))
		if got := preambleOf(t, e); got != before {
			t.Errorf("%s: the held record's descriptor went from %+v to %+v", set, before, got)
		}
	}
	// a probe factor told to the scope afterwards is the record's too
	e.Exec([]byte(":CHAN1:PROB VAL,10"))
	if got := preambleOf(t, e); math.Abs(got.volts(7680)-.75) > 1e-6 || got.probe != 10 {
		t.Errorf("at 10x: %g V at the input behind %gx, want 0.75 behind 10", got.volts(7680), got.probe)
	}
	if got := string(e.Exec([]byte(":MEAS:SIMP:VAL? PKPK"))); got != "2.00E+01\n" {
		t.Errorf("at 10x a 2 V record measures %q, want 20 V", got)
	}
}

// In a record longer than the screen the trigger is at time 0 too, and an
// inverted channel's 0 V reads 0.
// TRLC-LINKS: REQ-HD-009
func TestPreambleOfALongAndAnInvertedRecord(t *testing.T) {
	e, x := newEngine(t)
	x.s.TimeDivS = 10e-9
	x.f.Snapshot.TdivS, x.f.TriggerAt = 10e-9, 300 // ten screens
	d := preambleOf(t, e)
	if at := -5*10e-9 + d.delay + 300*d.step; math.Abs(at) > 1e-13 {
		t.Errorf("the trigger's sample is at %g s", at)
	}
	// 0.5 V of offset puts the inverted trace's 0 V half a division down
	x.s.Channels[0].OffsetV, x.s.Channels[0].Invert = .5, true
	x.f.Traces[0].Scale = sample.Scale{PerCode: -1.0 / 7680, Zero: 0x8000, OffsetV: .5}
	if d := preambleOf(t, e); math.Abs(d.volts(-3840)) > 1e-6 || math.Abs(d.volts(3840)-1) > 1e-6 {
		t.Errorf("inverted: 0 V reads %g, a division above it %g", d.volts(-3840), d.volts(3840))
	}
}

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

// The mask commands change the test that runs, whoever started it.
// TRLC-LINKS: REQ-HD-009
func TestMaskCommandsFollowThePanel(t *testing.T) {
	mask := engine.NewFrameMask()
	d, err := Dialect(Config{Channels: 4, Mask: mask})
	if err != nil {
		t.Fatal(err)
	}
	e := core.New(d, &fake{s: Defaults(4)})
	mask.SetMaskMode(engine.MaskTest) // the panel starts it
	run(t, e, [][2]string{{":MTES?;:MTES:OPER?;:MTES:FUNC:SOF?", "ON;ON;OFF\n"}, {":MTES:FUNC:SOF ON", ""}})
	if m := mask.MaskMode(); m != engine.MaskStopFail {
		t.Fatalf("stop on fail set by the host left the panel's test in mode %d", m)
	}
	mask.SetMaskMode(engine.MaskOff) // and stops it
	run(t, e, [][2]string{{":MTES?;:MTES:OPER?;:MTES:FUNC:SOF?", "ON;OFF;ON\n"}, {":MTES:FUNC:SOF OFF", ""}})
	if m := mask.MaskMode(); m != engine.MaskOff {
		t.Fatalf("a flag started the test the panel stopped: mode %d", m)
	}
	run(t, e, [][2]string{{":MTES:OPER ON", ""}})
	if m := mask.MaskMode(); m != engine.MaskTest {
		t.Fatalf("operate on: mode %d", m)
	}
}

// A probe factor set by a host keeps the trigger's comparator where it was,
// as one picked at the panel does.
// TRLC-LINKS: REQ-HD-009
func TestProbeKeepsTheTriggerAtTheInput(t *testing.T) {
	for _, set := range []string{":CHAN1:PROB VAL,10", "C1:ATTN 10"} {
		e, x := newEngine(t)
		e.Exec([]byte("C1:TRLV 1"))
		e.Exec([]byte(set))
		c := x.s.Channels[0]
		if lv := x.s.Trigger.LevelV(); math.Abs(lv-10) > 1e-9 || c.Probe != 10 || c.VoltsDiv != 10 {
			t.Errorf("%s: level %g V, %+v; want 10 V at the tip", set, lv, c)
		}
		if got := string(e.Exec([]byte(":SYST:ERR?"))); !strings.HasPrefix(got, "0,") {
			t.Errorf("%s: %s", set, got)
		}
	}
}

// C1:TRLV sets a pulse trigger's level alone: the width and condition set at
// the panel still place it.
// TRLC-LINKS: REQ-HD-009
func TestTRLVKeepsAPulseTriggersWidth(t *testing.T) {
	e, x := newEngine(t)
	x.s.Trigger.Type = instrument.TrigPulse
	x.s.Trigger.Running().Placed = true
	e.Exec([]byte("C1:TRLV 0.5"))
	if c := x.s.Trigger.Running(); !c.Placed || !c.AtLevel || x.s.Trigger.LevelV() != .5 {
		t.Errorf("placed %v, at level %v, level %g", c.Placed, c.AtLevel, x.s.Trigger.LevelV())
	}
}

// *RST returns the waveform transfer, the measurement source and the mask
// test to their start too.
// TRLC-LINKS: REQ-HD-009
func TestResetOfTheHostsOwnSettings(t *testing.T) {
	mask := engine.NewFrameMask()
	d, err := Dialect(Config{Channels: 4, Mask: mask})
	if err != nil {
		t.Fatal(err)
	}
	e := core.New(d, &fake{s: Defaults(4)})
	q := ":WAV:STAR?;INT?;POIN?;WIDT?;BYT?;SOUR?;:MEAS:SIMP:SOUR?;:MTES?;:MTES:OPER?;:MTES:SOUR?"
	first := string(e.Exec([]byte(q)))
	e.Exec([]byte(":WAV:STAR 5;INT 3;POIN 9;WIDT WORD;SOUR C3;:WAV:BYT MSB;:MEAS:SIMP:SOUR C2;:MTES ON;:MTES:OPER ON;:MTES:SOUR C4"))
	if string(e.Exec([]byte(q))) == first || mask.MaskMode() != engine.MaskTest {
		t.Fatal("the settings were not taken")
	}
	e.Exec([]byte("*RST"))
	if got := string(e.Exec([]byte(q))); got != first || mask.MaskMode() != engine.MaskOff {
		t.Errorf("after *RST: %q, mask mode %d; want %q and off", got, mask.MaskMode(), first)
	}
}

// *OPC? answers for the settings before it: a stopped scope at once.
// TRLC-LINKS: REQ-HD-009
func TestOPCWithTheModel(t *testing.T) {
	m := instrument.New(Defaults(4), nil)
	d, err := Dialect(Config{Channels: 4})
	if err != nil {
		t.Fatal(err)
	}
	e := core.New(d, m)
	capture := func(n int) {
		tr := sample.Trace{Codes16: make([]uint16, n), Valid: n, Format: sample.CodeFormat{Storage: sample.U16}}
		m.Published(&sample.Frame{CaptureGen: m.State().CaptureGen, SampleS: 1, Traces: []sample.Trace{tr}})
	}
	capture(10)
	was := m.State().CaptureGen
	go func() {
		for m.State().CaptureGen == was {
			time.Sleep(time.Millisecond)
		}
		capture(20)
	}()
	if got := string(e.Exec([]byte(":TIM:SCAL 1E-3;*OPC?;:ACQ:POIN?"))); got != "1;"+core.FormatNR3(20, 3)+"\n" {
		t.Errorf("after *OPC?: %q", got)
	}
	if got := string(e.Exec([]byte(":TRIG:STOP;:TIM:SCAL 1E-6;*OPC?"))); got != "1\n" {
		t.Errorf("stopped: %q", got)
	}
}
