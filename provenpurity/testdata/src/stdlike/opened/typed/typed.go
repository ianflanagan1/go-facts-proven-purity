// Package typed passes the gear it holds as a value of a type parameter.
package typed

import "stdlike/internal/gear"

type Box struct{ gear *gear.Gear }

func wrap[T any](x T) any { return x }

func (b Box) Inner() any { return wrap(b.gear) }
