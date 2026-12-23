// ENGMODEL-OWNER-UNIT: FU-HD-APP

package app

import (
	"github.com/labeth/open-dso-core/scopeapp"
	coreui "github.com/labeth/open-dso-core/uimodel/panel"
	"github.com/labeth/open-sds800xhd/app/internal/platform"
	"github.com/labeth/open-sds800xhd/app/internal/scopeboard"
)

// touchOptions gives the core this scope's screen, fingers and facts for the
// touch layout. Call it before the board is brought up.
// TRLC-LINKS: REQ-HD-018, REQ-HD-019
func touchOptions(o *scopeapp.Options, b *scopeboard.Board, log *platform.Log) {
	b.TakeContacts()
	o.Touch = func(*scopeapp.Env) coreui.HDOptions {
		opt := coreui.HDOptions{Board: b.TouchFacts()}
		if c := b.Contacts(); c != nil { // no nil pointer in the interface
			opt.Contacts = c
		}
		log.Printf("shown to work on a unit: %+v", b.TouchFacts())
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
