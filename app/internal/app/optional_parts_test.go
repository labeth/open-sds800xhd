package app

import "github.com/labeth/open-sds800xhd/app/internal/scopeboard"

// selectChannel looks for it on the board.
var _ interface{ SelectChannel(ch int) } = (*scopeboard.Board)(nil)
