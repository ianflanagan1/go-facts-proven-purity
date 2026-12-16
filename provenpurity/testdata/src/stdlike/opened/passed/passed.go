// Package passed passes the gear it holds to a package that converts it.
package passed

import (
	"stdlike/internal/gear"
	"stdlike/internal/rack"
)

type Box struct{ gear *gear.Gear }

func (b Box) Inner() any { return rack.Show(b.gear) }
