package panel

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/labeth/open-dso-core/hal"
	"github.com/labeth/open-sds800xhd/app/internal/mmio"
)

// Device nodes of the panel (spec 08 §1, §7).
const (
	KeyDevice   = "/dev/siglent_kb"
	TouchCtl    = "/dev/siglent_touch"
	inputList   = "/proc/bus/input/devices"
	touchDevice = "goodix-ts"
)

// Panel is the front panel. Events are fed by two reader goroutines of
// the panel, one blocked in read(2) on the key device and one on the touch
// screen's event node; they touch no registers (the kernel driver reads
// the key matrix), except for the beeper's click.
type Panel struct {
	events chan hal.InputEvent
	leds   func(uint32)
	beeper *Beeper
	sound  atomic.Bool

	mu      sync.Mutex
	word    uint32 // the LED word written last
	dropped atomic.Uint64
	records atomic.Uint64
	touches atomic.Uint64

	contacts *Contacts
	taken    atomic.Bool  // the contacts go to TakeContacts' caller
	touch    *touchReader // nil without a touch screen
}

// New returns the panel; leds writes the LED word (the map engine's), beeper
// may be nil.
func New(leds func(uint32), beeper *Beeper) *Panel {
	p := &Panel{events: make(chan hal.InputEvent, 64), leds: leds, beeper: beeper, contacts: newContacts()}
	p.sound.Store(true)
	return p
}

// Events is the input event stream.
func (p *Panel) Events() <-chan hal.InputEvent { return p.events }

// SetSound switches the key and touch clicks (the Sound setting, on by
// default).
func (p *Panel) SetSound(on bool) { p.sound.Store(on) }

// SetLamps writes the LED word of the named lamps (spec 08 §6.2). Names
// this panel has no lamp for light nothing.
func (p *Panel) SetLamps(on []string) error {
	w, _ := LampWord(on)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.word = w
	p.leds(w)
	return nil
}

// Word is the LED word written last.
func (p *Panel) Word() uint32 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.word
}

// Stats are the panel's counters: records read, touches, events dropped
// because nobody took them (a finger's move, for its next one).
func (p *Panel) Stats() (records, touches, dropped uint64) {
	merged, _ := p.contacts.stats()
	return p.records.Load(), p.touches.Load(), p.dropped.Load() + merged
}

func (p *Panel) send(ev hal.InputEvent) {
	select {
	case p.events <- ev:
	default:
		p.dropped.Add(1)
	}
}

// Beep sounds the beeper for d whether or not clicks are on (an alert);
// false without a beeper.
func (p *Panel) Beep(d time.Duration) bool {
	if p.beeper == nil {
		return false
	}
	p.beeper.Beep(d)
	return true
}

func (p *Panel) click() {
	if p.beeper != nil && p.sound.Load() {
		p.beeper.Beep(Click)
	}
}

// Start starts the readers. The key matrix must be configured first (the
// knob period, MAP 0x16D, is written by the map engine's start-up): the
// driver drops every key event that arrives while no reader is blocked in
// read(2), so the reader goes back to read at once (spec 08 §3.1).
// TRLC-LINKS: REQ-HD-008
func (p *Panel) Start(log func(string, ...any)) error {
	fd, err := syscall.Open(KeyDevice, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("open %s: %w", KeyDevice, err)
	}
	go p.readKeys(fd, log)
	p.startTouch(openTouch, log)
	return nil
}

// openTouch opens the touch screen's event node.
// TRLC-LINKS: REQ-HD-019
func openTouch() (evdev, func(), error) {
	name, err := touchNode()
	if err != nil {
		return nil, nil, err
	}
	fd, err := syscall.Open(name, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("open %s: %w", name, err)
	}
	return node(fd), func() { _ = syscall.Close(fd) }, nil
}

// startTouch starts the reader of the touch screen that open gives, and
// without a taker of the contacts (TakeContacts) what passes them to Events.
// TRLC-LINKS: REQ-HD-019
func (p *Panel) startTouch(open func() (evdev, func(), error), log func(string, ...any)) {
	if !p.taken.Load() {
		go (&pump{q: p.contacts, send: func(ev hal.InputEvent) { p.events <- ev }}).run()
	}
	go p.keepTouch(open, log)
}

// How long until the touch screen is opened again after it failed: the first
// time, and at most.
const reopenFirst, reopenMost = 100 * time.Millisecond, 5 * time.Second

// keepTouch reads the touch screen, and opens it again for as long as the panel
// runs when it fails: a controller that resets takes its event node away and
// brings another. A failure is logged once until it is another one.
// TRLC-LINKS: REQ-HD-019
func (p *Panel) keepTouch(open func() (evdev, func(), error), log func(string, ...any)) {
	for wait, told := reopenFirst, ""; ; wait = min(2*wait, reopenMost) {
		dev, shut, err := open()
		if err == nil {
			r := newTouchReader(dev, p.contacts, func() { p.touches.Add(1); p.click() })
			p.setReader(r)
			if told != "" {
				log("touch screen: it is back")
				told = ""
			}
			start := time.Now()
			err = r.run()
			p.setReader(nil)
			shut()
			if time.Since(start) >= reopenMost {
				wait = reopenFirst
			}
		}
		if t := err.Error(); t != told {
			log("touch screen: %v", err)
			told = t
		}
		time.Sleep(wait)
	}
}

// TRLC-LINKS: REQ-HD-019
func (p *Panel) setReader(r *touchReader) {
	p.mu.Lock()
	p.touch = r
	p.mu.Unlock()
}

// TakeContacts gives the fingers as contacts, with their landings, times and
// counted extras, in place of the touch events in Events. Call it before
// Start.
// TRLC-LINKS: REQ-HD-019
func (p *Panel) TakeContacts() *Contacts {
	p.taken.Store(true)
	return p.contacts
}

func (p *Panel) readKeys(fd int, log func(string, ...any)) {
	var d decoder
	var buf [4]byte
	for {
		n, err := syscall.Read(fd, buf[:])
		if errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil || n != 4 {
			log("%s: read %d bytes: %v", KeyDevice, n, err)
			time.Sleep(100 * time.Millisecond)
			continue
		}
		p.records.Add(1)
		ev, ok := d.decode(buf)
		if !ok {
			continue
		}
		if ev.Kind == hal.KeyEvent && ev.Down && !strings.HasSuffix(ev.Key, "-push") {
			p.click() // button presses click; knobs do not (spec 08 §8.2)
		}
		p.send(ev)
	}
}

// touchNode finds the touch screen's event node in the input device list.
func touchNode() (string, error) {
	b, err := os.ReadFile(inputList)
	if err != nil {
		return "", err
	}
	return parseInputDevices(string(b), touchDevice)
}

// parseInputDevices returns the event node of the named device in a
// /proc/bus/input/devices listing.
func parseInputDevices(list, name string) (string, error) {
	match := false
	for l := range strings.SplitSeq(list, "\n") {
		switch {
		case strings.HasPrefix(l, "N: Name="):
			match = strings.Trim(strings.TrimPrefix(l, "N: Name="), `"`) == name
		case match && strings.HasPrefix(l, "H: Handlers="):
			for h := range strings.FieldsSeq(strings.TrimPrefix(l, "H: Handlers=")) {
				if strings.HasPrefix(h, "event") {
					return "/dev/input/" + h, nil
				}
			}
		}
	}
	return "", fmt.Errorf("no %s input device", name)
}

// SetTouch suspends or resumes the touch controller. A finger that is down
// when it is suspended ends: the controller will not say when it lifts.
// TRLC-LINKS: REQ-HD-019
func (p *Panel) SetTouch(on bool) error {
	if err := setTouch(on); err != nil {
		return err
	}
	if !on {
		p.forgetTouch()
	}
	return nil
}

// forgetTouch ends the contacts that are down.
// TRLC-LINKS: REQ-HD-019
func (p *Panel) forgetTouch() {
	p.mu.Lock()
	r := p.touch
	p.mu.Unlock()
	if r != nil {
		r.Forget()
	}
}

// setTouch suspends or resumes the touch controller (spec 08 §7).
func setTouch(on bool) error {
	fd, err := syscall.Open(TouchCtl, syscall.O_RDWR|syscall.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = syscall.Close(fd) }()
	req := uintptr(0x900)
	if on {
		req = 0x901
	}
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, 0); e != 0 {
		return e
	}
	return nil
}

// TTC0 counter 1 registers (spec 08 §8).
const (
	ttcClock1    = 0x00
	ttcCounter1  = 0x0C
	ttcInterval1 = 0x24
	ttcMatch1    = 0x30
)

// The beeps of spec 08 §8.2.
const (
	Click     = 1700 * time.Microsecond
	FailAlarm = 50 * time.Millisecond
	LongAlarm = 120 * time.Millisecond
)

// Beeper is the buzzer on TTC0 counter 1.
type Beeper struct {
	mu  sync.Mutex
	ttc mmio.Bus
	on  bool
}

// NewBeeper initialises the beeper's timer (spec 08 §8.1) and leaves it
// silent.
func NewBeeper(ttc mmio.Bus) *Beeper {
	b := &Beeper{ttc: ttc}
	b.field(1<<0, 1)
	ttc.Write32(ttcClock1, 0)
	b.field(1<<5, 0)
	b.field(1<<3, 1<<3)
	b.field(1<<1, 1<<1)
	ttc.Write32(ttcInterval1, 27770)
	ttc.Write32(ttcMatch1, 13885)
	b.field(1<<0, 0)
	b.field(1<<0, 1)
	return b
}

// field is a read-modify-write of Counter_Control_1 (a PS timer whose
// other bits must be kept).
func (b *Beeper) field(mask, v uint32) {
	b.ttc.Write32(ttcCounter1, b.ttc.Read32(ttcCounter1)&^mask|v&mask)
}

// Beep sounds for d, from any goroutine; the stop runs on a timer.
func (b *Beeper) Beep(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.on {
		return
	}
	b.on = true
	b.field(1, 0)
	time.AfterFunc(d, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.field(1, 1)
		b.on = false
	})
}
