// ENGMODEL-OWNER-UNIT: FU-HD-APP

package app

import (
	"os"

	"github.com/labeth/open-dso-core/scopeapp"
	coreui "github.com/labeth/open-dso-core/uimodel/panel"
	"github.com/labeth/open-sds800xhd/app/internal/platform"
	"github.com/labeth/open-sds800xhd/app/internal/scopeboard"
)

// touchSwitch turns the touch layout on for one run of the app when it is
// "1": it is being built and has been seen on no unit. Without it the app is
// as it was, in every picture and every register.
const touchSwitch = "OPEN_DSO_TOUCH_GUI"

// touchAsked reports whether the touch layout is switched on.
// TRLC-LINKS: REQ-HD-018
func touchAsked() bool { return os.Getenv(touchSwitch) == "1" }

// touchOptions puts the touch layout in place of the core's display and F-key
// interface. Call it before the board is brought up.
// TRLC-LINKS: REQ-HD-018, REQ-HD-019
func touchOptions(o *scopeapp.Options, b *scopeboard.Board, log *platform.Log) {
	b.TakeContacts()
	o.Touch = func(*scopeapp.Env) coreui.HDOptions {
		opt := coreui.HDOptions{Board: b.TouchFacts()}
		if c := b.Contacts(); c != nil { // no nil pointer in the interface
			opt.Contacts = c
		}
		log.Printf("touch layout on; proven on a unit: %+v", b.TouchFacts())
		return opt
	}
	o.Display.Touch = func() (scopeapp.TouchScreen, error) {
		scr, err := b.NewTouchScreen()
		if err != nil {
			return nil, err // no nil pointer in the interface
		}
		return scr, nil
	}
}
