//go:build simboard

package boardtest

import (
	"testing"

	"github.com/labeth/open-dso-core/hal/conformance"
)

// TestConformance runs the core's HAL conformance suite against the board
// brought up in the simulator, one subtest per clause of the contract; the
// harness (sim/cmd/simtest, area conformance) reports each clause.
func TestConformance(t *testing.T) {
	conformance.Run(t, board, conformance.Options{})
}

// TestConformanceReduced runs it with the reduced readout on, as on a unit
// that was checked.
func TestConformanceReduced(t *testing.T) {
	board.UseReducedReadout(true)
	defer board.UseReducedReadout(false)
	conformance.Run(t, board, conformance.Options{})
}
