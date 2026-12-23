// ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK

package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"strings"
	"time"
)

// The verdicts of a check.
const (
	passed   = "PASS"
	failed   = "FAIL"
	measured = "NUMBER"       // numbers without a limit to hold them against
	open     = "NOT ANSWERED" // it ran, but nothing decided it
	skipped  = "SKIPPED"
)

// number is one measured figure.
type number struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit,omitempty"`
}

// result is what one check found.
type result struct {
	ID       string   `json:"id"` // the design's number: U1 … U10, Z
	Title    string   `json:"title"`
	Verdict  string   `json:"verdict"`
	Finding  string   `json:"finding"` // in one sentence
	Numbers  []number `json:"numbers,omitempty"`
	Answers  []string `json:"answers,omitempty"` // the owner's, with the question
	Notes    []string `json:"notes,omitempty"`
	Pictures []string `json:"pictures,omitempty"` // files in the result
}

// num adds a figure.
// TRLC-LINKS: REQ-HD-020
func (r *result) num(name string, v float64, unit string) {
	r.Numbers = append(r.Numbers, number{name, v, unit})
}

// note adds a remark.
// TRLC-LINKS: REQ-HD-020
func (r *result) note(format string, a ...any) { r.Notes = append(r.Notes, fmt.Sprintf(format, a...)) }

// set is the verdict and its sentence.
// TRLC-LINKS: REQ-HD-020
func (r *result) set(verdict, format string, a ...any) {
	r.Verdict, r.Finding = verdict, fmt.Sprintf(format, a...)
}

// unitInfo is the unit as the report names it. The serial number is left
// out: the owner sends this file to others.
type unitInfo struct {
	Model    string `json:"model"`
	Hardware string `json:"hardware"`
	ADC      string `json:"adc"`
	Vendor   string `json:"vendor_firmware"`
	Channels int    `json:"channels"`
}

// board facts are the switches the program settles: two of the design's
// layout (touchui.Board) and the reduced readout (scopeboard.reducedReadout):
// "yes", "no" or "unknown".
type boardFacts struct {
	NarrowPlane    string `json:"narrow_plane"`
	FastTraces     string `json:"fast_traces"`
	ReducedReadout string `json:"reduced_readout"`
}

// report is the whole result.
type report struct {
	Program  string       `json:"program"`
	Started  time.Time    `json:"started"`
	Seconds  float64      `json:"seconds"`
	Mode     string       `json:"mode"`
	Unit     unitInfo     `json:"unit"`
	Board    boardFacts   `json:"board"`
	Results  []result     `json:"results"`
	NotSafe  []string     `json:"cannot_be_checked_safely"`
	Writes   []writeEntry `json:"register_writes"`
	WritesN  int          `json:"register_writes_count"`
	Restored bool         `json:"registers_restored"`
	End      string       `json:"end"` // how the program ended

	pics map[string][]byte
}

// unknown is a fact nothing settled.
const unknown = "unknown"

// newReport is an empty report.
// TRLC-LINKS: REQ-HD-020
func newReport(mode string) *report {
	return &report{
		Program: "hdcheck 1", Started: time.Now(), Mode: mode, NotSafe: notSafe,
		Board: boardFacts{unknown, unknown, unknown}, End: "still running", pics: map[string][]byte{},
	}
}

// picture keeps img as name.png for the result.
// TRLC-LINKS: REQ-HD-020
func (r *report) picture(res *result, name string, img image.Image) {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		res.note("picture %s: %v", name, err)
		return
	}
	r.pics[name+".png"] = b.Bytes()
	res.Pictures = append(res.Pictures, name+".png")
}

// text is the report for people.
// TRLC-LINKS: REQ-HD-020
func (r *report) text() string {
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	p("SDS800X HD touch interface: unit check (%s)", r.Program)
	p("%s, mode %s, %.0f s, ended: %s", r.Started.UTC().Format("2006-01-02 15:04 UTC"), r.Mode, r.Seconds, r.End)
	p("%s, hardware %s, ADC %s, vendor firmware %s, %d channels", r.Unit.Model, r.Unit.Hardware, r.Unit.ADC, r.Unit.Vendor, r.Unit.Channels)
	p("Ten divisions in 804 columns (NarrowPlane): %s. Software traces fast enough (FastTraces): %s. Reduced readout right (ReducedReadout): %s.",
		r.Board.NarrowPlane, r.Board.FastTraces, r.Board.ReducedReadout)
	p("Registers put back: %v (%d writes of this program's own)", r.Restored, r.WritesN)
	for _, c := range r.Results {
		p("\n%-3s %-12s %s", c.ID, c.Verdict, c.Title)
		p("    %s", c.Finding)
		for _, n := range c.Numbers {
			p("    %-44s %.4g %s", n.Name, n.Value, n.Unit)
		}
		for _, a := range c.Answers {
			p("    owner: %s", a)
		}
		for _, n := range c.Notes {
			p("    note: %s", n)
		}
		if len(c.Pictures) > 0 {
			p("    pictures: %s", strings.Join(c.Pictures, ", "))
		}
	}
	p("\nCannot be checked safely:")
	for _, n := range r.NotSafe {
		p("  - %s", n)
	}
	return b.String()
}

// zip is the result file: result.txt, result.json and the pictures.
// TRLC-LINKS: REQ-HD-020
func (r *report) zip(pictures bool) ([]byte, error) {
	js, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	add := func(name string, data []byte) {
		w, e := zw.Create(name)
		if e == nil {
			_, e = w.Write(data)
		}
		if err == nil {
			err = e
		}
	}
	add("result.txt", []byte(r.text()))
	add("result.json", js)
	if pictures {
		for _, c := range r.Results {
			for _, n := range c.Pictures {
				add(n, r.pics[n])
			}
		}
	}
	if e := zw.Close(); err == nil {
		err = e
	}
	return b.Bytes(), err
}
