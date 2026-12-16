// Package instanced converts a value of a generic type that holds the gear,
// whose own code converts it later.
package instanced

import "stdlike/internal/gear"

type Case[T any] struct{ held T }

func (c Case[T]) Show() any { return c.held }

type Box struct{ gear *gear.Gear }

func (b Box) Inner() any { return Case[*gear.Gear]{held: b.gear} }
