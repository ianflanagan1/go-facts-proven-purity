// Package closed holds a gear in an unexported field and never lets it out.
package closed

import "stdlike/internal/gear"

type Box struct {
	gear *gear.Gear
	note key
}

// key holds a gear where only this package's code can reach it.
type key struct{ gear *gear.Gear }

func (b Box) Count() int { return gear.Count(b.gear) + b.copied().Teeth }

func (b Box) copied() *gear.Gear {
	held := b.gear
	return held
}

// Key is an interface value that holds a gear in an unexported field.
func (b Box) Key() any { return b.note }

// empty changes b, and no code calls it through an interface.
func (b *Box) empty() { b.gear = nil }

func Emptied(b Box) Box {
	b.empty()
	return b
}
