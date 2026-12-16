// Package wrapped converts a struct that holds the gear in an exported
// field, which reflection reads.
package wrapped

import "stdlike/internal/gear"

type Box struct{ gear *gear.Gear }

type view struct{ Gear *gear.Gear }

func (b Box) Inner() any { return view{Gear: b.gear} }
