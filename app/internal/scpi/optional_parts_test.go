package scpi

import "github.com/labeth/open-dso-core/instrument"

// The run commands look for the explicit setters: the model the app gives has them.
var _ runControl = (*instrument.Model)(nil)
