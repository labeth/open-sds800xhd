// ENGMODEL-OWNER-UNIT: FU-HD-MAPENGINE

package mapengine

import "sync"

// The columns of the waveform on the screen, MAP 0x0C4 (spec 07 §3.1): the
// whole graticule, and what a side menu leaves of it.
const (
	wideColumns   = 1000
	narrowColumns = 804
)

// planeLayout is how the waveform plane is shown. Two goroutines have a say:
// the owner (the start-up, the XY display) and the one that draws the screen
// (the touch layout), so what each wants is kept apart, and the registers are
// written under the lock.
type planeLayout struct {
	mu     sync.Mutex
	shown  bool // the owner shows the waveforms
	hidden bool // the screen's layout hides them all the same
	narrow bool // the layout wants the narrow plane
	xy     bool // the XY mapping is on: it has columns of its own
}

// columns is the YT mapping's MAP 0x0C4.
// TRLC-LINKS: REQ-HD-017
func (l *planeLayout) columns() uint16 {
	if l.narrow {
		return narrowColumns
	}
	return wideColumns
}

// blank is MAP 0x0FF.
// TRLC-LINKS: REQ-HD-018
func (l *planeLayout) blank() uint16 { return b2u(!l.shown || l.hidden) }

// ShowWaveforms shows or hides the waveform layer (spec 07 §3.2). It stays
// hidden while the screen's layout hides it (Hide).
// TRLC-LINKS: REQ-HD-018
func (m *Engine) ShowWaveforms(on bool) {
	l := &m.plane
	l.mu.Lock()
	defer l.mu.Unlock()
	l.shown = on
	m.mp.Set(0x0FF, l.blank())
}

// Hide blanks the waveform layer for the screen's layout, or gives it back.
// It writes when that changes something, from any goroutine.
// TRLC-LINKS: REQ-HD-018
func (m *Engine) Hide(on bool) {
	l := &m.plane
	l.mu.Lock()
	defer l.mu.Unlock()
	was := l.blank()
	l.hidden = on
	if v := l.blank(); v != was {
		m.mp.Set(0x0FF, v)
	}
}

// Narrow squeezes the ten divisions into 804 columns, or gives them their
// 1000 again (spec 07 §3.1: MAP 0x0C4 alone). That it draws ten right
// divisions is not proven on a unit: only a board that knows it may ask. While
// the XY mapping is on, the columns wait for its end. It writes when that
// changes something, from any goroutine.
// TRLC-LINKS: REQ-HD-017
func (m *Engine) Narrow(on bool) {
	l := &m.plane
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.narrow == on {
		return
	}
	l.narrow = on
	if !l.xy {
		m.mp.Set(0x0C4, l.columns())
	}
}

// XYMapping writes the horizontal pixel mapping of the XY display, or
// restores the YT mapping (spec 07 §7.7), as wide as the layout has it.
// TRLC-LINKS: REQ-HD-017
func (m *Engine) XYMapping(on bool) {
	l := &m.plane
	l.mu.Lock()
	defer l.mu.Unlock()
	l.xy = on
	if on {
		m.mp.Set(0x0C4, 0x1E0)
		m.mp.Set(0x0C3, 0x1E0)
		m.mp.Set(0x0C5, 0x138)
		return
	}
	m.mp.Set(0x0C4, l.columns())
	m.mp.Set(0x0C3, 1000)
	m.mp.Set(0x0C5, 0xA0)
}
