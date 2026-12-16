// Package exported gives the gear it holds to any code, which can convert
// it without naming its type.
package exported

import "stdlike/internal/gear"

type Box struct{ gear *gear.Gear }

func (b Box) Inner() *gear.Gear { return b.gear }

// Take takes a gear out of a box it is passed in an interface, and converts
// it.
func Take(x any) any {
	if b, ok := x.(Box); ok {
		return b.gear
	}
	return nil
}
