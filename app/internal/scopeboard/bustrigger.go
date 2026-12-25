package scopeboard

import (
	"fmt"
	"math"
	"math/bits"

	"github.com/labeth/open-dso-core/engine"
	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/hal/prototrig"
)

// The slowest and the fastest SPI idle time the decoder counts: one and
// 0xFFFFF units of 8 ns (spec 05 §10.5).
const (
	spiMinIdleS = 8e-9
	spiMaxIdleS = 0xFFFFF * 8e-9
)

// busTrigger is the core's bus request (prototrig.Bus: the panel's and the
// web page's bus trigger) as the decoder's own trigger of its protocol, or
// the refusal of what the decoder does not match. The decoder compares the
// first bytes of a frame (I2C after the address, CAN and LIN after the
// identifier): a request matches there and not later in the frame.
func busTrigger(b *prototrig.Bus) (hal.ProtoTrigger, error) {
	r := &b.Request
	at := func(ch, level int) prototrig.Line {
		return prototrig.Line{Source: hal.Source{Kind: hal.Analog, Index: ch}, Level: b.Levels[level]}
	}
	pat := engine.PatternOf(*r)
	switch r.Proto {
	case engine.SerI2C:
		return busI2C(r, pat, at(r.ChA, 0), at(r.ChB, 1))
	case engine.SerSPI:
		return busSPI(r, pat, at(r.ChA, 0), at(r.ChB, 1))
	case engine.SerUART:
		return busUART(r, pat, at(r.ChA, 0))
	case engine.SerCAN:
		return busCAN(r, pat, at(r.ChA, 0))
	case engine.SerLIN:
		return busLIN(r, pat, at(r.ChA, 0))
	}
	return nil, hal.Refuse("bus trigger", "this scope triggers on I2C, SPI, UART, CAN and LIN only: this bus is decoded, not triggered on")
}

// frameStart reports a match that any frame meets: nothing asked, a frame's
// start, or its first unit whatever it is.
func frameStart(pat []engine.PatternElem) bool {
	if len(pat) > 0 && pat[0].Kind == engine.PatternStart {
		pat = pat[1:]
	}
	return len(pat) == 0 || len(pat) == 1 && pat[0].Kind == engine.PatternData && pat[0].Mask == 0
}

// exactBytes are the bytes a match asks for at the beginning of a frame, at
// most n of them. The decoder has no mask within I2C, CAN and LIN bytes.
func exactBytes(what string, pat []engine.PatternElem, n int) ([]uint8, error) {
	if frameStart(pat) {
		return nil, nil
	}
	if pat[0].Kind == engine.PatternStart {
		pat = pat[1:]
	}
	if len(pat) > n {
		return nil, hal.Refuse(what, fmt.Sprintf("it compares at most %d bytes", n))
	}
	out := make([]uint8, len(pat))
	for i, e := range pat {
		switch {
		case e.Kind != engine.PatternData:
			return nil, hal.Refuse(what, "it looks for bytes, not for errors")
		case e.Mask&0xff != 0xff:
			return nil, hal.Refuse(what, "it compares whole bytes: no ? in the match")
		case e.Value < 0 || e.Value > 0xff:
			return nil, hal.Refuse(what, "a byte is 00 … FF")
		}
		out[i] = uint8(e.Value)
	}
	return out, nil
}

func busI2C(r *prototrig.SerialParams, pat []engine.PatternElem, scl, sda prototrig.Line) (hal.ProtoTrigger, error) {
	if r.Inverted {
		return nil, hal.Refuse("I2C trigger", "the decoder takes no inverted lines")
	}
	c := prototrig.I2C{SCL: scl, SDA: sda, Condition: prototrig.I2CAddr7Data, Address: r.Addr, RW: prototrig.RW(r.RW)}
	if r.Addr < 0 && r.RW == int(prototrig.AnyRW) && len(pat) == 1 && pat[0].Kind == engine.PatternStart {
		c.Condition = prototrig.I2CStart
		return c, nil
	}
	var err error
	c.Data, err = exactBytes("I2C trigger", pat, 2)
	return c, err
}

// spiGapClocks is the idle time that ends an SPI frame, in clock periods:
// one and a half, as the software decoder's and the other scopes'
// receivers.
const spiGapClocks = 1.5

func busSPI(r *prototrig.SerialParams, pat []engine.PatternElem, clk, data prototrig.Line) (hal.ProtoTrigger, error) {
	if r.SPIDelayNs != 0 {
		return nil, hal.Refuse("SPI trigger", "the decoder reads the data at the clock's edge: set Read after the edge to 0")
	}
	if r.SPIClockHz <= 0 {
		return nil, hal.Refuse("SPI trigger", "the clock's speed is not known")
	}
	idle := spiGapClocks / float64(r.SPIClockHz)
	if idle > spiMaxIdleS {
		return nil, hal.Refuse("SPI trigger", fmt.Sprintf("the clock is too slow: %.0f Hz at the least", math.Ceil(spiGapClocks/spiMaxIdleS)))
	}
	c := prototrig.SPI{
		Clock: clk, Data: data, SelectMode: prototrig.SelectTimeout, IdleS: max(idle, spiMinIdleS),
		// data is read on the falling edge in modes 1 and 2, and an inverted
		// clock turns its edges about
		LatchFalling: (r.CPOL != r.CPHA) != r.Inverted, MSBFirst: r.MSB,
	}
	if frameStart(pat) {
		c.Bits = make([]hal.PatternState, 8)
		for i := range c.Bits {
			c.Bits[i] = hal.DontCare
		}
		return c, nil
	}
	if pat[0].Kind == engine.PatternStart {
		return nil, hal.Refuse("SPI trigger", "it finds the bytes anywhere in a frame, not only at its start")
	}
	if len(pat) > 12 {
		return nil, hal.Refuse("SPI trigger", "it compares at most 12 bytes")
	}
	for _, e := range pat {
		if e.Kind != engine.PatternData {
			return nil, hal.Refuse("SPI trigger", "it looks for bytes, not for errors")
		}
		for i := range 8 {
			k := i // the bit sent i-th
			if r.MSB {
				k = 7 - i
			}
			s := hal.DontCare
			if e.Mask>>k&1 != 0 {
				s = hal.Low
				if (e.Value>>k&1 != 0) != r.Inverted {
					s = hal.High
				}
			}
			c.Bits = append(c.Bits, s)
		}
	}
	return c, nil
}

func busUART(r *prototrig.SerialParams, pat []engine.PatternElem, line prototrig.Line) (hal.ProtoTrigger, error) {
	c := prototrig.UART{
		Line: line, Condition: prototrig.UARTData, Baud: float64(r.Baud), Bits: r.Bits,
		StopBits: 1, IdleHigh: !r.Inverted, Value: -1,
	}
	if c.Bits == 0 {
		c.Bits = 8
	}
	switch r.Parity {
	case "", "none":
	case "odd":
		c.Parity = prototrig.Odd
	case "even":
		c.Parity = prototrig.Even
	default:
		return nil, hal.Refuse("UART trigger", "parity "+r.Parity+" is not one the decoder takes")
	}
	switch {
	case len(pat) == 0:
		return c, nil
	case len(pat) > 1:
		return nil, hal.Refuse("UART trigger", "it compares one byte")
	}
	switch e := pat[0]; {
	case e.Kind == engine.PatternStart:
		c.Condition = prototrig.UARTStart
	case e.Kind == engine.PatternError:
		c.Condition = prototrig.UARTError
	case e.Mask == 0:
	default:
		full := 1<<c.Bits - 1
		if want := full & 0xff; e.Mask&want != want {
			return nil, hal.Refuse("UART trigger", "it compares a whole byte: no ? in the match")
		}
		if e.Value < 0 || e.Value > full || e.Value > 0xff { // a ninth bit has no place in the data word (spec 05 §10.6)
			return nil, hal.Refuse("UART trigger", fmt.Sprintf("the value is 00 … %02X", min(full, 0xff)))
		}
		c.Value = e.Value
	}
	return c, nil
}

func busCAN(r *prototrig.SerialParams, pat []engine.PatternElem, line prototrig.Line) (hal.ProtoTrigger, error) {
	if r.DataBaud > 0 && r.DataBaud != r.Baud {
		return nil, hal.Refuse("CAN trigger", "no trigger hardware for CAN FD's fast data")
	}
	c := prototrig.CAN{Line: line, Condition: prototrig.CANStart, Baud: float64(r.Baud), ID: -1}
	d, err := exactBytes("CAN trigger", pat, 2)
	if len(d) > 0 {
		c.Condition, c.Data = prototrig.CANIDData, d
	}
	return c, err
}

// linPID is a LIN identifier with its two parity bits, as the header's byte.
func linPID(id int) int {
	odd := func(mask int) int { return bits.OnesCount(uint(id&mask)) & 1 } //nolint:gosec // G115: a mask of six bits
	return id | odd(0b010111)<<6 | (1-odd(0b111010))<<7
}

func busLIN(r *prototrig.SerialParams, pat []engine.PatternElem, line prototrig.Line) (hal.ProtoTrigger, error) {
	c := prototrig.LIN{Line: line, Condition: prototrig.LINBreak, Baud: float64(r.Baud), ID: -1}
	d, err := exactBytes("LIN trigger", pat, 3)
	if err != nil || len(d) == 0 {
		return c, err
	}
	// the decoder's first byte is the header's protected identifier
	c.Condition, c.ID = prototrig.LINID, int(d[0]&0x3f)
	if linPID(c.ID) != int(d[0]) {
		return nil, hal.Refuse("LIN trigger", fmt.Sprintf("the match starts with the header's byte: %02X is none (identifier %02X is %02X)", d[0], c.ID, linPID(c.ID)))
	}
	if len(d) > 1 {
		c.Condition, c.Data = prototrig.LINIDData, d[1:]
	}
	return c, nil
}
