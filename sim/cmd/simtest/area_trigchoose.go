package main

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/labeth/open-sds800xhd/sim/harness"
)

// The trigchoose area chooses every trigger type the way an owner does on a
// scope at its default setup: from the settings sheet (the UI model's own
// path, which the screen and the web share) and over SCPI. The type must
// still run when the board has had its say: it refuses what it cannot
// program a moment after the choice was taken, and the scope then goes back.
func init() {
	register(area{
		name: "trigchoose", title: "every trigger type can be chosen as the scope has it by default",
		runs: func(e *env) []harness.Spec {
			return []harness.Spec{{
				Name: e.prefix + "trigchoose", Secs: 290, Ports: true, SimdArgs: uiSignals,
				App: e.app, Hook: e.hook, GuestBoot: e.guestBoot,
				Host: trigChooseHost,
			}}
		},
		check: func(_ *env, runs []*harness.Run) []harness.Result {
			return hostResultsOf(runs[0], "trigchoose", trigChooseHostFile)
		},
	})
}

const trigChooseHostFile = "trigchoose-host.txt"

func trigChooseHost(ctx context.Context, dir string) {
	f, err := os.Create(filepath.Join(dir, trigChooseHostFile)) //nolint:gosec // G304: the run's own directory
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	u := &uiRig{ctx: ctx, dir: dir, h: hostLog{f}, cl: &http.Client{Timeout: 10 * time.Second}}
	defer u.ctl("quit")
	if !u.h.check("serving", u.until(func() bool { return u.status()["run"] != nil }), "the app's web server answered") {
		return
	}
	scpi := func(line string) string {
		r, err := scpiQuery(ctx, line)
		if err != nil {
			return "err " + err.Error()
		}
		return strings.TrimSpace(r)
	}
	// stays reports whether the board still runs the type some passes later.
	stays := func(want string) (string, string, bool) {
		time.Sleep(1500 * time.Millisecond) // the owner commits at its next pass
		got, q := scpi(":TRIG:TYPE?"), scpi(":SYST:ERR?")
		return got, q, got == want
	}
	reset := func() {
		scpi("*RST;:CHAN2:SWIT ON;:CHAN3:SWIT ON;:TRIG:EDGE:SOUR C3;*CLS;*OPC?")
		time.Sleep(500 * time.Millisecond)
	}
	reset()
	row, _ := u.sheetRow("trig.type")
	names := strings.NewReplacer(" ", "_", "/", "_")
	n := 0
	for _, t := range row.Options {
		name := names.Replace(strings.ToLower(t.Text))
		want, ok := scpiTypes[name]
		if !ok { // the bus trigger, which needs a bus
			continue
		}
		n++
		reset()
		out := u.setRow("trig.type", t.Value)
		got, q, ok := stays(want)
		u.h.check("sheet-"+name, ok && strings.HasPrefix(q, "0,"), "taken %t; the scope runs %q, chosen %q; error queue %q", out.OK, got, want, q)
	}
	u.h.check("types", n == len(scpiTypes), "%d of %d types chosen from the sheet", n, len(scpiTypes))
	for _, name := range []string{"pattern", "qualified", "delay"} {
		reset()
		want := scpiTypes[name]
		scpi(":TRIG:TYPE " + want + ";*OPC?")
		got, q, ok := stays(want)
		u.h.check("scpi-"+name, ok && strings.HasPrefix(q, "0,"), "the scope runs %q, chosen %q; error queue %q", got, want, q)
	}
}
