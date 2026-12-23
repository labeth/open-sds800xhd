package scopeboard

import (
	"testing"

	"github.com/labeth/open-dso-core/engine"
	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/instrument"
	"github.com/labeth/open-dso-core/sample"
	"github.com/labeth/open-dso-core/uimodel/panel"
)

// A channel switched off stays sampled on this board while a decoder reads
// it, with the maker's image and the open one: the key's notice says so, and
// the record holds its samples. When nothing reads it any more it is not
// captured, and the panel knows that.
// TRLC-LINKS: REQ-HD-005, REQ-HD-006
func TestHiddenChannelIsSampledForItsReader(t *testing.T) {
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
			p, err := b.Planner().Plan(engine.StateRequest(s))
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
		set("trig.edge", "C1 Rise")
		set("bus.protocol", "SPI")
		set("bus.clk", "CH2")
		set("bus.data", "CH1")
		if r := pc.RemoteKey("ch2", true); !r.OK {
			t.Fatalf("the CH2 key: %+v", r)
		}
		if n := pc.PanelStatus().Notice; n != "CH2 off, still sampled: bus decode" {
			t.Errorf("open %v: notice %q", open, n)
		}
		if why, sampled := us.Engine().ChannelUse(1); why != "bus decode" || !sampled {
			t.Errorf("open %v: C2 read by %q, sampled %v", open, why, sampled)
		}
		configure()
		if err := read(); err != nil {
			t.Errorf("open %v: C2 off and read: %v", open, err)
		}
		set("bus.protocol", "Off")
		if why, sampled := us.Engine().ChannelUse(1); why != "" || sampled {
			t.Errorf("open %v: C2 read by %q, sampled %v, with no reader", open, why, sampled)
		}
		configure()
		if read() == nil {
			t.Errorf("open %v: C2 is off, nothing reads it, and it was captured", open)
		}
	}
}
