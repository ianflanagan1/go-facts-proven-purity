// Package called passes the gear it holds to a func value.
package called

import "stdlike/internal/gear"

type Box struct {
	gear *gear.Gear
	show func(*gear.Gear) any
}

func (b Box) Inner() any { return b.show(b.gear) }
