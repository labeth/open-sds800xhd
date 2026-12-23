// ENGMODEL-OWNER-UNIT: FU-HD-MAPENGINE
package mapengine

import (
	"slices"
	"testing"
)

// Without a layout's wish the start-up and the XY switch write what they
// always did.
// TRLC-LINKS: REQ-HD-017, REQ-HD-018
func TestPlaneUntouched(t *testing.T) {
	r := newRig(4)
	r.m.Init(DefaultDisplay())
	r.m.PixelMapping()
	r.m.ShowWaveforms(true)
	r.m.XYMapping(true)
	r.m.XYMapping(false)
	r.m.Hide(false)
	r.m.Narrow(false)
	if got, want := r.seq(0x0FF), []uint16{1, 0}; !slices.Equal(got, want) {
		t.Errorf("0x0FF %v, want %v", got, want)
	}
	if got, want := r.seq(0x0C4), []uint16{1000, 480, 1000}; !slices.Equal(got, want) {
		t.Errorf("0x0C4 %v, want %v", got, want)
	}
}

// The layout and the owner each keep their say, in every order.
// TRLC-LINKS: REQ-HD-018
func TestPlaneHide(t *testing.T) {
	r := newRig(4)
	r.m.Init(DefaultDisplay())
	r.m.Hide(false) // the start-up is not done: still hidden
	r.m.ShowWaveforms(true)
	r.m.Hide(true)
	r.m.Hide(true)
	r.m.Init(DefaultDisplay()) // the PL was reloaded
	r.m.ShowWaveforms(true)
	r.m.Hide(false)
	if got, want := r.seq(0x0FF), []uint16{1, 0, 1, 1, 1, 0}; !slices.Equal(got, want) {
		t.Errorf("0x0FF %v, want %v", got, want)
	}
}

// The width survives a reload and an XY display, which has its own.
// TRLC-LINKS: REQ-HD-017
func TestPlaneNarrow(t *testing.T) {
	r := newRig(4)
	r.m.PixelMapping()
	r.m.Narrow(true)
	r.m.Narrow(true)
	r.m.PixelMapping()
	r.m.XYMapping(true)
	r.m.Narrow(false)
	r.m.Narrow(true)
	r.m.XYMapping(false)
	r.m.Narrow(false)
	if got, want := r.seq(0x0C4), []uint16{1000, 804, 804, 480, 804, 1000}; !slices.Equal(got, want) {
		t.Errorf("0x0C4 %v, want %v", got, want)
	}
}
