// Package converted converts the gear it holds to an interface.
package converted

import "stdlike/internal/gear"

type Box struct{ gear *gear.Gear }

func (b Box) Inner() any { return b.gear }
