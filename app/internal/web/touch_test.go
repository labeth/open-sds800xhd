package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labeth/open-dso-core/engine"
	"github.com/labeth/open-dso-core/engine/fanout"
	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-dso-core/hal/halfake"
	"github.com/labeth/open-dso-core/instrument"
	"github.com/labeth/open-dso-core/render"
	"github.com/labeth/open-dso-core/scopeweb"
	"github.com/labeth/open-dso-core/uimodel/panel"
	"github.com/labeth/open-dso-core/webserver"
	"github.com/labeth/open-dso-core/webserver/webtest"

	"github.com/labeth/open-sds800xhd/app/internal/frontend"
	"github.com/labeth/open-sds800xhd/app/internal/scpi"
)

// The page of this scope has the drawers of its screen,
// each control of them and no other (REQ-DSO-418), for this scope's channels,
// record word, probes and defaults, in the states that change the drawers. It
// offers no typeface, which the layout fixes.
func TestTouchDrawers(t *testing.T) {
	h, pc, ctl := touchScope(t)
	states := []func(){func() { ctl.SetRunning(false); time.Sleep(50 * time.Millisecond) }}
	for _, x := range [][2]string{
		{"trig.type", "Pulse"},
		{"trig.type", "Slope"},
		{"trig.type", "Video"},
		{"trig.type", "Edge"},
		{"bus.protocol", "UART"},
		{"bus.protocol", "I2C"},
		{"bus.protocol", "SPI"},
		{"bus.protocol", "CAN"},
		{"curs.mode", "Time"},
		{"time.zoom", "10x"},
		{"cmp.math", "C1-C2"},
	} {
		states = append(states, func() {
			if r := pc.SheetSet(x[0], nil, x[1]); !r.OK {
				t.Fatalf("%v: %s", x, r.Error)
			}
		})
	}
	webtest.DrawersCatalogue(t, h, pc, states...)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/sheets", http.NoBody))
	var m struct {
		Tabs []struct {
			Rows []struct {
				ID        string
				Available bool
			}
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tab := range m.Tabs {
		for _, r := range tab.Rows {
			if r.ID == "sys.typeface" {
				found = true
				if !r.Available {
					t.Error("the page is told that the typeface cannot be changed")
				}
			}
		}
	}
	if !found {
		t.Error("no typeface row")
	}
}

// touchScope is fakeScope with the touch layout on its 1024 x 600 screen and
// its page's drawers.
func touchScope(t *testing.T) (http.Handler, *panel.Controller, *instrument.Model) {
	t.Helper()
	b := halfake.New(halfake.Config{Channels: 4, Format: format12})
	st := scpi.Defaults(4)
	st.TimeDivS, st.Depth = 1e-6, 0
	ctl := instrument.New(st, nil)
	frames := fanout.NewFrames()
	ctl.SetFrames(frames)
	mask := engine.NewFrameMask()
	loop, cycle := engine.NewHALLoop(engine.HALConfig{Board: b, Instrument: ctl, Mask: mask, WaitSlice: 5 * time.Millisecond, IdleWait: 5 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, 2)
	go func() { loop.Run(ctx); done <- struct{}{} }()
	go func() { frames.Run(cycle, ctx.Done()); done <- struct{}{} }()
	t.Cleanup(func() { cancel(); <-done; <-done })
	if frames.WaitNext(0, 2*time.Second) == 0 {
		t.Fatal("no frame published")
	}
	us := panel.NewHALScope(ctl, b, "test").WithMask(mask)
	ctl.SetTimebases(us.Tdivs())
	pc := panel.New(us.Engine(), us.Analog(), us.Levels(), us.Hardware(), us.Tdivs(), st.TimeDivS, t.Logf)
	pc.SetFrameSource(frames.WithFrame)
	m := &render.Metrics1024x600
	pc.SetScreen(m.W, m.H)
	hd, err := pc.EnableHD(panel.HDOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var board hal.Board = b
	sc := scopeweb.New(scopeweb.Config{
		Board: board, Instrument: ctl, Frames: frames, Version: "test", Product: "open-sds800xhd", UI: pc,
		Probes: frontend.Probes(), BWLimits: frontend.BWLimits(), Drawers: panel.NewTouchPage(pc, hd),
	}).WithCaps()
	return webserver.New(sc).Handler(), pc, ctl
}
