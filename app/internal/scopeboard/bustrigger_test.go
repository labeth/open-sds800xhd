package scopeboard

import (
	"maps"
	"math"
	"strings"
	"testing"

	"github.com/labeth/open-dso-core/engine"
	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/hal/prototrig"
	"github.com/labeth/open-sds800xhd/app/internal/trigger"
)

// busSpec is a bus trigger as the core sends it (engine.HALCycle.busStage).
func busSpec(r engine.SerialParams) hal.TriggerSpec {
	r.HaveThr, r.HaveThrB = true, true
	return hal.TriggerSpec{Sweep: hal.NormalSweep, Stages: []hal.TrigStage{{
		Node: hal.NodeProtocol, Source: hal.Source{Kind: hal.Analog, Index: r.ChA},
		Proto: &prototrig.Bus{Request: r, Levels: [2]float64{1.5, 0.5}},
	}}}
}

// The panel's and the page's bus trigger is programmed into the decoder:
// each protocol's match, on any of the four channels, at the levels asked.
// The register values are those of spec 05 §10.
func TestBusTriggerIsProgrammed(t *testing.T) {
	bytes := func(v ...int) []int { return v }
	for _, c := range []struct {
		name  string
		r     engine.SerialParams
		lines [2]trigger.Line
		check func(t *testing.T, s *trigger.SerialSet)
		regs  map[string]uint16
	}{
		{
			name:  "I2C address and two bytes on C3 and C4",
			r:     engine.SerialParams{Proto: engine.SerI2C, ChA: 2, ChB: 3, Addr: 0x50, RW: 1, Bytes: bytes(0x12, 0x34)},
			lines: [2]trigger.Line{{Source: 2, Level: 1.5}, {Source: 3, Level: 0.5}},
			regs:  map[string]uint16{"map:0x36": 0x1234, "map:0x42": 0xffff, "map:0x43": 2},
		},
		{
			name:  "I2C any address",
			r:     engine.SerialParams{Proto: engine.SerI2C, ChA: 0, ChB: 1, Addr: -1, RW: 2},
			lines: [2]trigger.Line{{Source: 0, Level: 1.5}, {Source: 1, Level: 0.5}},
			regs:  map[string]uint16{"map:0x42": 0, "map:0x43": 0},
		},
		{
			name:  "SPI mode 1, most significant bit first",
			r:     engine.SerialParams{Proto: engine.SerSPI, ChA: 1, ChB: 0, SPIClockHz: 1e6, CPHA: true, MSB: true, Bytes: bytes(0xA3, 0x0F)},
			lines: [2]trigger.Line{{Source: 1, Level: 1.5}, {Source: 0, Level: 0.5}},
			check: func(t *testing.T, s *trigger.SerialSet) {
				t.Helper()
				if s.SPI.Select != 2 || math.Abs(s.SPI.IdleS-1.5e-6) > 1e-12 || !s.SPI.LatchFalling {
					t.Errorf("a frame ends after %g s idle, latch on fall %v: want 1.5 clocks of 1 µs, falling", s.SPI.IdleS, s.SPI.LatchFalling)
				}
			},
			// 1500 ns are 187 units of 8 ns
			regs: map[string]uint16{"map:0x36": 0xA30F, "map:0x42": 0xffff, "map:0x43": 16, "map:0x4e": 187},
		},
		{
			name: "SPI, a wildcard nibble, least significant bit first",
			r: engine.SerialParams{
				Proto: engine.SerSPI, ChA: 0, ChB: 1, SPIClockHz: 10e6,
				Pattern: []engine.PatternElem{{Kind: 2, Value: 0xA0, Mask: 0xF0}},
			},
			lines: [2]trigger.Line{{Source: 0, Level: 1.5}, {Source: 1, Level: 0.5}},
			regs:  map[string]uint16{"map:0x36": 0xA0, "map:0x42": 0xF0, "map:0x43": 8},
		},
		{
			name:  "UART byte on C4",
			r:     engine.SerialParams{Proto: engine.SerUART, ChA: 3, Baud: 115200, Parity: "even", Bytes: bytes(0x55)},
			lines: [2]trigger.Line{{Source: 3, Level: 1.5}},
			check: func(t *testing.T, s *trigger.SerialSet) {
				t.Helper()
				u := s.UART
				if u.Baud != 115200 || u.Bits != 8 || u.Parity != 2 || u.Condition != 2 || !u.IdleHigh || u.MSBFirst {
					t.Errorf("UART %+v", u)
				}
			},
			regs: map[string]uint16{"map:0x36": 0x55, "map:0x42": 0xff},
		},
		{
			name:  "UART, any error, resting low",
			r:     engine.SerialParams{Proto: engine.SerUART, ChA: 0, Baud: 9600, Inverted: true, Pattern: []engine.PatternElem{{Kind: 4}}},
			lines: [2]trigger.Line{{Source: 0, Level: 1.5}},
			check: func(t *testing.T, s *trigger.SerialSet) {
				t.Helper()
				if s.UART.Condition != 3 || s.UART.IdleHigh {
					t.Errorf("UART %+v", s.UART)
				}
			},
		},
		{
			name:  "CAN data",
			r:     engine.SerialParams{Proto: engine.SerCAN, ChA: 2, Baud: 500_000, Bytes: bytes(0xAB)},
			lines: [2]trigger.Line{{Source: 2, Level: 1.5}},
			regs:  map[string]uint16{"map:0x36": 0xAB, "map:0x42": 0xff, "map:0x43": 8},
		},
		{
			name:  "CAN, any frame",
			r:     engine.SerialParams{Proto: engine.SerCAN, ChA: 0, Baud: 500_000},
			lines: [2]trigger.Line{{Source: 0, Level: 1.5}},
			check: func(t *testing.T, s *trigger.SerialSet) {
				t.Helper()
				if s.CAN.Condition != 0 {
					t.Errorf("CAN %+v", s.CAN)
				}
			},
		},
		{
			name:  "LIN identifier and data",
			r:     engine.SerialParams{Proto: engine.SerLIN, ChA: 1, Baud: 19200, Bytes: bytes(0xE2, 0x01)}, // identifier 0x22
			lines: [2]trigger.Line{{Source: 1, Level: 1.5}},
			regs:  map[string]uint16{"map:0x32": 0x22, "map:0x3e": 0x3F, "map:0x36": 0x01, "map:0x43": 1},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			b, tr, ch, ab, mb := goldenBoard()
			ts, err := b.triggerSettings(busSpec(c.r))
			if err != nil {
				t.Fatal(err)
			}
			if ts.Type != trigger.Serial {
				t.Fatalf("trigger type %v", ts.Type)
			}
			s := &ts.Serial
			got := [2]trigger.Line{}
			switch s.Protocol {
			case trigger.I2C:
				got = [2]trigger.Line{s.I2C.SCL, s.I2C.SDA}
			case trigger.SPI:
				got = [2]trigger.Line{s.SPI.Clock, s.SPI.Data}
			case trigger.UART:
				got[0] = s.UART.Line
			case trigger.CAN:
				got[0] = s.CAN.Line
			case trigger.LIN:
				got[0] = s.LIN.Line
			}
			if got != c.lines {
				t.Errorf("lines %+v, want %+v", got, c.lines)
			}
			if c.check != nil {
				c.check(t, s)
			}
			tr.Program(ts, ch)
			checkRegs(t, c.name, ab, mb, maps.Clone(c.regs))
		})
	}
}

// What the decoder does not match is refused with a reason a user can act
// on, never programmed as something else.
func TestBusTriggerRefusals(t *testing.T) {
	uart := engine.SerialParams{Proto: engine.SerUART, Baud: 9600}
	i2c := engine.SerialParams{Proto: engine.SerI2C, ChB: 1, Addr: -1, RW: 2}
	with := func(p engine.SerialParams, f func(*engine.SerialParams)) engine.SerialParams { f(&p); return p }
	for _, c := range []struct {
		r    engine.SerialParams
		want string
	}{
		{engine.SerialParams{Proto: engine.SerSENT}, "I2C, SPI, UART, CAN and LIN only"},
		{engine.SerialParams{Proto: engine.SerFlexRay, Baud: 10e6}, "I2C, SPI, UART, CAN and LIN only"},
		{with(uart, func(p *engine.SerialParams) { p.Bytes = []int{1, 2} }), "one byte"},
		{with(uart, func(p *engine.SerialParams) { p.Baud = 0 }), "bit rate"},
		{with(uart, func(p *engine.SerialParams) { p.Bits, p.Bytes = 7, []int{0xFF} }), "00 … 7F"},
		{with(uart, func(p *engine.SerialParams) { p.Pattern = []engine.PatternElem{{Kind: 2, Value: 0xA0, Mask: 0xF0}} }), "whole byte"},
		{with(i2c, func(p *engine.SerialParams) { p.Bytes = []int{1, 2, 3} }), "at most 2 bytes"},
		{with(i2c, func(p *engine.SerialParams) { p.Pattern = []engine.PatternElem{{Kind: 4}} }), "not for errors"},
		{with(i2c, func(p *engine.SerialParams) {
			p.Pattern = []engine.PatternElem{{Kind: 2}, {Kind: 2, Value: 0x55, Mask: 0xff}}
		}), "whole bytes"},
		{with(i2c, func(p *engine.SerialParams) { p.Inverted = true }), "inverted"},
		{with(i2c, func(p *engine.SerialParams) { p.ChB = 4 }), ""},
		{engine.SerialParams{Proto: engine.SerSPI, ChB: 1, SPIClockHz: 100}, "too slow"},
		{engine.SerialParams{Proto: engine.SerSPI, ChB: 1, SPIClockHz: 1e6, SPIDelayNs: 5}, "Read after the edge"},
		{engine.SerialParams{Proto: engine.SerCAN, Baud: 500_000, DataBaud: 2_000_000}, "CAN FD"},
		{engine.SerialParams{Proto: engine.SerLIN, Baud: 19200, Bytes: []int{0x22}}, "identifier 22 is E2"},
	} {
		b, _, _, _, _ := goldenBoard()
		if _, err := b.triggerSettings(busSpec(c.r)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: %v, want a refusal with %q", c.r, err, c.want)
		}
	}
}

// linPID is LIN 2.1's protected identifier: P0 = ID0^ID1^ID2^ID4 and
// P1 = !(ID1^ID3^ID4^ID5), each worked here bit by bit.
func TestLINHeaderByte(t *testing.T) {
	for id := range 64 {
		b := func(k int) int { return id >> k & 1 }
		if got, want := linPID(id), id|(b(0)^b(1)^b(2)^b(4))<<6|(1^b(1)^b(3)^b(4)^b(5))<<7; got != want {
			t.Errorf("identifier %#x: %#x, want %#x", id, got, want)
		}
	}
}
