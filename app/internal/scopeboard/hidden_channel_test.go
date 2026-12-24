package scopeboard

import (
	"testing"

	"github.com/labeth/open-dso-core/engine"
	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/instrument"
	"github.com/labeth/open-dso-core/sample"
	"github.com/labeth/open-dso-core/uimodel/panel"
)

// A channel switched off is no longer captured on this board, with the
// maker's image and the open one: the decoder that read it stops, and the
// key's notice says so. A bus trigger of two lines keeps its line sampled, and
// the record then holds the samples.
// TRLC-LINKS: REQ-HD-005, REQ-HD-006
func TestHiddenChannelIsSampledForABusTriggerOnly(t *testing.T) {
	for _, open := range []bool{false, true} {
		f := newFakePL(open)
		b := fakeBoard(t, f, hal.Request{Channels: on(0b11), TimePerDivS: 2e-6, Depth: 10_000})
		st := instrument.State{TimeDivS: 2e-6, Depth: 10_000, Running: true}
		for ch := range b.id.Channels {
			st.Channels = append(st.Channels, hal.Channel{On: ch < 2, VoltsDiv: 1, Probe: 1, Impedance: 1e6})
		}
		m := instrument.New(st, nil)
		us := panel.NewHALScope(m, b, "test")
		m.SetTimebases(us.Tdivs())
		pc := panel.New(us.Engine(), us.Analog(), us.Levels(), us.Hardware(), us.Tdivs(), st.TimeDivS, t.Logf)
		set := func(row, text string) {
			t.Helper()
			if r := pc.SheetSet(row, nil, text); !r.OK {
				t.Fatalf("%s %s: %+v", row, text, r)
			}
			pc.SyncLEDs()
		}
		// configure stages the wanted state in the owner loop's order
		configure := func() {
			t.Helper()
			s := m.State()
			for ch, c := range s.Channels {
				if _, err := b.FrontEnd().Set(ch, c); err != nil {
					t.Fatal(err)
				}
			}
			p, err := b.Planner().Plan(s.Request())
			if err != nil {
				t.Fatal(err)
			}
			if err := b.Acquirer().Configure(p); err != nil {
				t.Fatal(err)
			}
			b.eng.Commit(b.staged)
			if open {
				if b.open.rec, err = b.openRecord(&b.staged); err != nil {
					t.Fatal(err)
				}
			}
		}
		read := func() error {
			w := hal.Window{Role: hal.Main, Channels: []int{1}, Points: 700, Want: sample.RawDecimated}
			g := &sample.Frame{}
			err := b.Readout().Read(t.Context(), hal.ReadRequest{Record: b.status.Record, Windows: []hal.Window{w}}, []*sample.Frame{g}, func() {})
			if err == nil && (len(g.Traces) != 1 || g.Traces[0].Ch != 1 || g.Traces[0].Valid == 0) {
				t.Errorf("open %v: C2's record holds no samples", open)
			}
			return err
		}
		off := func(want string) {
			t.Helper()
			if r := pc.RemoteKey("ch2", true); !r.OK {
				t.Fatalf("the CH2 key: %+v", r)
			}
			if n := pc.PanelStatus().Notice; n != want {
				t.Errorf("open %v: notice %q, want %q", open, n, want)
			}
		}
		set("trig.edge", "C1 Rise")
		set("bus.protocol", "SPI")
		set("bus.clk", "CH2")
		set("bus.data", "CH1")
		off("CH2 off, bus decode off")
		configure()
		if read() == nil {
			t.Errorf("open %v: C2 is off, its reader too, and it was captured", open)
		}
		set("ch2.on", "On")
		set("bus.protocol", "SPI")
		m.SetSerialParams(engine.SerialParams{Proto: engine.SerSPI, ChA: 1, ChB: 0, SPIClockHz: 1e6})
		m.SetSerialMode(engine.SerialTrigger)
		off("CH2 off, still sampled: bus trigger")
		configure()
		if err := read(); err != nil {
			t.Errorf("open %v: the bus trigger's clock is off and read: %v", open, err)
		}
	}
}
