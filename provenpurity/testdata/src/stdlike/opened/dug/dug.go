// Package dug stores the gear it holds in a value it was passed in an
// interface.
package dug

import "stdlike/internal/gear"

type Box struct{ gear *gear.Gear }

func (b Box) Fill(x any) {
	if at, ok := x.(**gear.Gear); ok {
		*at = b.gear
	}
}
