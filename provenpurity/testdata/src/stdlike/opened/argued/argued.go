// Package argued holds a pump, whose method changes what it is passed, and
// converts it to an interface.
package argued

import "stdlike/internal/gear"

type Box struct{ pump *gear.Pump }

func (b Box) Inner() any { return b.pump }
