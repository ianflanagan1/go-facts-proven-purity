// Package shallow passes a copy of a value to a function that changes only
// the storage that its argument refers to itself, as sorting a slice does:
// the call changes none of what the copy shares with the original.
package shallow

import (
	"maps"
	"slices"
)

type T struct{ N int }

type Box struct {
	P *T
}

// What changes only the storage that its argument refers to.

func swap(ys []*T) { ys[0], ys[1] = ys[1], ys[0] } // want `swap: fails argument-changing\(ys\)`

func swapThrough(ys []*T) { swap(ys) } // want `swapThrough: fails argument-changing\(ys\)`

func swapGeneric[S ~[]E, E any](x S) { x[0], x[1] = x[1], x[0] } // want `swapGeneric: fails argument-changing\(x\)`

func clearBox(b *Box) { b.P = nil } // want `clearBox: fails argument-changing\(b\)`

// Each changes only the copy it made.

func SortedCopy(xs []*T) []*T { // want `SortedCopy: proven`
	ys := slices.Clone(xs)
	slices.SortFunc(ys, func(a, b *T) int { return a.N - b.N })
	return ys
}

func SortedBy(xs []*T, key func(*T) int) []*T { // want `SortedBy: proven; runs code through key`
	ys := slices.Clone(xs)
	slices.SortFunc(ys, func(a, b *T) int { return key(a) - key(b) })
	return ys
}

func ReversedCopy(xs []*T) []*T { ys := slices.Clone(xs); slices.Reverse(ys); return ys } // want `ReversedCopy: proven`

func SwappedCopy(xs []*T) []*T { ys := slices.Clone(xs); swapThrough(ys); return ys } // want `SwappedCopy: proven`

func SwappedGeneric(xs []*T) []*T { ys := slices.Clone(xs); swapGeneric(ys); return ys } // want `SwappedGeneric: proven`

func ClearedCopy(b *Box) Box { c := *b; clearBox(&c); return c } // want `ClearedCopy: proven`

func DeletedCopy(m map[int]*T) map[int]*T { c := maps.Clone(m); delete(c, 0); return c } // want `DeletedCopy: proven`

// Each changes what its argument reaches.

func setFirst(ys []*T) { ys[0].N = 1 } // want `setFirst: fails argument-changing\(ys\)`

func setInBox(b *Box) { b.P.N = 1 } // want `setInBox: fails argument-changing\(b\)`

func SortedInPlace(xs []*T) { slices.SortFunc(xs, func(a, b *T) int { return a.N - b.N }) } // want `SortedInPlace: fails argument-changing\(xs\)`

func SortedPart(xs []*T) { slices.Reverse(xs[1:]) } // want `SortedPart: fails argument-changing\(xs\)`

func SetInCopy(xs []*T) { ys := slices.Clone(xs); setFirst(ys) } // want `SetInCopy: fails argument-changing\(xs\)`

func SetInBoxCopy(b *Box) { c := *b; setInBox(&c) } // want `SetInBoxCopy: fails argument-changing\(b\)`

func SortedChanging(xs []*T) { // want `SortedChanging: fails argument-changing\(xs\)`
	ys := slices.Clone(xs)
	slices.SortFunc(ys, func(a, b *T) int { a.N = 1; return 0 })
}

// A function that binds its parameter to another value can change what
// that reaches, so the check takes it to change whatever its argument does.

func rebound(ys []*T) { ys = []*T{ys[0]}; ys[0].N = 1 } // want `rebound: fails argument-changing\(ys\)`

func Rebound(xs []*T) { ys := slices.Clone(xs); rebound(ys) } // want `Rebound: fails argument-changing\(xs\)`

// A callee can put a value that carries code in what its argument refers
// to, and running that later can change what the code passes it. One that
// only moves what its arguments hold puts no code there that the caller
// didn't pass.

type Setter interface{ Set(t *T) }

type Keyer interface{ Key() int }

type Plain struct{ K int }

func (p Plain) Set(t *T) { t.N = p.K } // want `Set: fails argument-changing\(t\)`

func swapSetters(ss []Setter) { s := ss[0]; ss[0] = ss[1]; ss[1] = s } // want `swapSetters: fails argument-changing\(ss\)`

func putFrom(ss []Setter, from []Setter) { ss[0] = from[0] } // want `putFrom: fails argument-changing\(ss\)`

func ReversedSetters(ss []Setter) []Setter { cs := slices.Clone(ss); slices.Reverse(cs); return cs } // want `ReversedSetters: proven`

func SortedKeyers(ks []Keyer) []Keyer { // want `SortedKeyers: proven; runs code through ks`
	cs := slices.Clone(ks)
	slices.SortFunc(cs, func(a, b Keyer) int { return a.Key() - b.Key() })
	return cs
}

func SwappedSetters(ss []Setter) []Setter { cs := slices.Clone(ss); swapSetters(cs); return cs } // want `SwappedSetters: proven`

func PutFromCopy(ss []Setter, from []Setter) []Setter { cs := slices.Clone(ss); putFrom(cs, from); return cs } // want `PutFromCopy: proven`

func ReversedFuncs(fs []func()) []func() { cs := slices.Clone(fs); slices.Reverse(cs); return cs } // want `ReversedFuncs: proven`

// A zero value carries no code, so clearing or deleting from a copy puts
// none there. A function that binds its parameter only to a part of
// itself, or to what append gives from one, still changes only the storage
// that its argument refers to, or storage that it made.

func clearFirst(ss []Setter) { ss[0] = nil } // want `clearFirst: fails argument-changing\(ss\)`

func clearRest(ss []Setter) { ss = ss[1:]; clear(ss) } // want `clearRest: fails argument-changing\(ss\)`

func ClearedSetters(ss []Setter) []Setter { cs := slices.Clone(ss); clearFirst(cs); return cs } // want `ClearedSetters: proven`

func ClearedRestCopy(ss []Setter) []Setter { cs := slices.Clone(ss); clearRest(cs); return cs } // want `ClearedRestCopy: proven`

func DeletedSetters(ss []Setter) []Setter { cs := slices.Clone(ss); return slices.Delete(cs, 0, 1) } // want `DeletedSetters: proven`

func DeletedInPlace(ss []Setter) []Setter { return slices.Delete(ss, 0, 1) } // want `DeletedInPlace: fails argument-changing\(ss\)`

func fill(ss []Setter) { ss[0] = Plain{K: 1} } // want `fill: fails argument-changing\(ss\)`

func fillLater(ss []Setter) { swapSetters(ss); func() { ss[0] = Plain{K: 1} }() } // want `fillLater: fails argument-changing\(ss\)`

func appendPlain(ss []Setter) { ss = append(ss[:0], Plain{K: 1}); _ = ss } // want `appendPlain: fails argument-changing\(ss\)`

func AppendedCopy(ss []Setter, t *T) { cs := slices.Clone(ss); appendPlain(cs); cs[0].Set(t) } // want `AppendedCopy: fails argument-changing\(ss\), argument-changing\(t\), identity-reading\(t\); runs code through ss`

func FilledLaterCopy(ss []Setter, t *T) { cs := slices.Clone(ss); fillLater(cs); cs[0].Set(t) } // want `FilledLaterCopy: fails argument-changing\(ss\), argument-changing\(t\), identity-reading\(t\); runs code through ss`

type cell struct{ S Setter }

func fillCell(c *cell) { c.S = Plain{K: 1} } // want `fillCell: fails argument-changing\(c\)`

func FilledCellCopy(c *cell, t *T) { d := *c; fillCell(&d); d.S.Set(t) } // want `FilledCellCopy: fails argument-changing\(c\), argument-changing\(t\), identity-reading\(t\); runs code through c`

func FilledCopy(ss []Setter, t *T) { cs := slices.Clone(ss); fill(cs); cs[0].Set(t) } // want `FilledCopy: fails argument-changing\(ss\), argument-changing\(t\), identity-reading\(t\); runs code through ss`

func install[S ~[]E, E any](x S) { // want `install: fails argument-changing\(x\)`
	var e E
	if p, ok := any(&e).(*Setter); ok {
		*p = Plain{K: 1}
	}
	x[0] = e
}

func InstalledCopy(ss []Setter, t *T) { cs := slices.Clone(ss); install(cs); cs[0].Set(t) } // want `InstalledCopy: fails argument-changing\(ss\), argument-changing\(t\), identity-reading\(t\); runs code through ss`
