// Package assigned converts the gear it holds by assigning it, beside
// another result, to a variable of an interface type.
package assigned

import "stdlike/internal/gear"

type Box struct{ gear *gear.Gear }

func (b Box) both() (*gear.Gear, bool) { return b.gear, true }

func (b Box) Inner() any {
	var inner any
	inner, _ = b.both()
	return inner
}
