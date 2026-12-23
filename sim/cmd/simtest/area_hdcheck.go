// ENGMODEL-OWNER-UNIT: FU-HD-SIM

package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/labeth/open-sds800xhd/sim/harness"
)

// The hdcheck area: the owner's check program (app/cmd/hdcheck) on the
// simulated scope. It checks that the program runs to its end and writes
// its result file, that its register writes arrive with the documented
// values, and that the registers are back at the app's start-up layout both
// at its end and when it is killed. The simulator's capture has no waveform
// layer, so what the plane shows is not checked here.
// TRLC-LINKS: REQ-HD-014, REQ-HD-020
func init() {
	register(area{
		name: "hdcheck", title: "the owner's check program: writes, result, recovery",
		runs: func(e *env) []harness.Spec {
			return []harness.Spec{{
				Name: e.prefix + "hdcheck", Secs: 280, SimdArgs: "-afe real,seed=1 -signals C1=square,1e3,3,1.5",
				Guest: filepath.Join(e.root, "sim", "guest", "hdcheck.sh"),
				Files: map[string]string{"hdcheck": filepath.Join(e.root, "build", "hdcheck")},
			}}
		},
		check: func(_ *env, runs []*harness.Run) []harness.Result { return checkHdcheck(runs[0]) },
	})
}

// hdcheckLayout is the plane's start-up layout (spec 07 §7.4, §7.10,
// §3.2): MAP register to value.
var hdcheckLayout = map[int]uint16{
	0x10A: 0, 0x090: 1, 0x091: 480, 0x092: 480, 0x093: 0, 0x08F: 0,
	0x0C3: 1000, 0x0C4: 1000, 0x0C5: 0xA0, 0x0C6: 0x9E, 0x0C7: 0x3FF, 0x0FF: 0,
}

// checkHdcheck checks the run's two parts.
// TRLC-LINKS: REQ-HD-014, REQ-HD-020
func checkHdcheck(r *harness.Run) []harness.Result {
	const name = "hdcheck"
	var res []harness.Result
	add := func(c string, ok bool, format string, a ...any) {
		if ok {
			res = append(res, harness.Pass(name, c, fmt.Sprintf(format, a...)))
		} else {
			res = append(res, harness.Fail(name, c, format, a...))
		}
	}
	zoom := func(from, to string) (last int) {
		last = -1
		for _, e := range r.Log.Window(from, to) {
			if e.Ev == evMMIO && e.Op == "w" && e.Address() == harness.BaseACQ+4*0x089 {
				last = int(e.Value()) //nolint:gosec // G115: a 16-bit register
			}
		}
		return last
	}
	auto := mapWrites(r.Log.Window("hdcheck auto start", "hdcheck auto exit"))
	exit := r.Log.Marks("hdcheck auto exit")
	add("runs to its end", len(exit) == 1 && exit[0] == "hdcheck auto exit 0", "%v", exit)
	narrow := slices.ContainsFunc(auto, func(w harness.RegWrite) bool { return w.Reg.Index == 0x0C4 && w.Val == 804 })
	add("804 columns written", narrow, "MAP 0x0C4 = 804 among %d MAP writes", len(auto))
	split := slices.ContainsFunc(auto, func(w harness.RegWrite) bool { return w.Reg.Index == 0x092 && w.Val == 115 })
	add("zoom split written", split, "MAP 0x092 = 115")
	wrong := layoutMisses(auto)
	z := zoom("hdcheck auto start", "hdcheck auto exit")
	add("registers back at the end", len(wrong) == 0 && z == 0, "misses: %v; ACQ 0x089 = %d", wrong, z)

	before := mapWrites(r.Log.Window("hdcheck kill start", "hdcheck worker killed"))
	after := mapWrites(r.Log.Window("hdcheck worker killed", "hdcheck kill exit"))
	add("killed with the plane hidden", lastOf(before, 0x0FF) == 1, "MAP 0x0FF was %d when the worker died", lastOf(before, 0x0FF))
	wrong = layoutMisses(after)
	z = zoom("hdcheck worker killed", "hdcheck kill exit")
	add("registers back after the kill", len(wrong) == 0 && z == 0, "misses: %v; ACQ 0x089 = %d", wrong, z)
	return append(res, hdcheckReport(r)...)
}

// mapWrites are the writes to the MAP plane among events.
// TRLC-LINKS: REQ-HD-014, REQ-HD-020
func mapWrites(evs []harness.Event) []harness.RegWrite {
	var out []harness.RegWrite
	for i := range evs {
		e := &evs[i]
		if g, ok := harness.RegOf(e); ok && e.Ev == evMMIO && e.Op == "w" && g.Plane == "map" {
			out = append(out, harness.RegWrite{Reg: g, Val: uint16(e.Value())}) //nolint:gosec // G115: the device model logs 16-bit register writes
		}
	}
	return out
}

// lastOf is the last value written to MAP register idx, -1 for none.
// TRLC-LINKS: REQ-HD-014, REQ-HD-020
func lastOf(ws []harness.RegWrite, idx int) int {
	for _, w := range slices.Backward(ws) {
		if w.Reg.Index == idx {
			return int(w.Val)
		}
	}
	return -1
}

// layoutMisses are the registers whose last write is not the layout's.
// TRLC-LINKS: REQ-HD-014, REQ-HD-020
func layoutMisses(ws []harness.RegWrite) []string {
	var out []string
	for idx, v := range hdcheckLayout {
		if got := lastOf(ws, idx); got != int(v) {
			out = append(out, fmt.Sprintf("0x%03X=%d (want %d)", idx, got, v))
		}
	}
	slices.Sort(out)
	return out
}

// hdcheckReport reads the result files the runs left on p12.
// TRLC-LINKS: REQ-HD-014, REQ-HD-020
func hdcheckReport(r *harness.Run) []harness.Result {
	const name, c = "hdcheck", "result file"
	files, _ := filepath.Glob(r.File("usr/open/log/hdcheck-*.zip"))
	if len(files) == 0 {
		return []harness.Result{harness.Fail(name, c, "none in open/log")}
	}
	slices.Sort(files)
	zr, err := zip.OpenReader(files[0])
	if err != nil {
		return []harness.Result{harness.Fail(name, c, "%v", err)}
	}
	defer func() { _ = zr.Close() }() // read only
	f, err := zr.Open("result.json")
	if err != nil {
		return []harness.Result{harness.Fail(name, c, "%v", err)}
	}
	var rep struct {
		End      string `json:"end"`
		Restored bool   `json:"registers_restored"`
		Board    struct {
			ReducedReadout string `json:"reduced_readout"`
		}
		Results []struct {
			ID, Verdict, Finding string
			Numbers              []struct {
				Name  string
				Value float64
			}
		}
	}
	if err := json.NewDecoder(f).Decode(&rep); err != nil {
		return []harness.Result{harness.Fail(name, c, "%v", err)}
	}
	if rep.End != "complete" || !rep.Restored || len(rep.Results) != 11 {
		return []harness.Result{harness.Fail(name, c, "end %q, restored %v, %d results", rep.End, rep.Restored, len(rep.Results))}
	}
	var line []string
	var records float64 // a second, read while U6 drew
	for _, x := range rep.Results {
		line = append(line, x.ID+" "+x.Verdict)
		for _, n := range x.Numbers {
			if n.Name == "records read a second while drawing" {
				records = n.Value
			}
		}
	}
	res := []harness.Result{harness.Pass(name, c, strings.Join(line, "; "))}
	const fact = "reduced readout held against the whole record"
	if f := rep.Board.ReducedReadout; f != "yes" {
		res = append(res, harness.Fail(name, fact, "%q", f))
	} else {
		res = append(res, harness.Pass(name, fact, f))
	}
	if records <= 0 {
		return append(res, harness.Fail(name, "records beside the software traces", "none"))
	}
	return append(res, harness.Pass(name, "records beside the software traces", fmt.Sprintf("%.2f a second", records)))
}
