// Package cloned states that a collection a function of the standard library
// makes is the caller's own to change, and that the copy is shallow: what its
// elements point to is still what the original's do.
package cloned

import (
	"maps"
	"slices"
)

type T struct{ N int }

type pair struct{ P *T }

// Changing which elements the copy holds leaves the original as it was.

func Map(m map[string]int) map[string]int { // want `Map: proven$`
	c := maps.Clone(m)
	c["a"] = 1
	return c
}

func MapOfAny(m map[string]any, v any) map[string]any { // want `MapOfAny: proven$`
	c := maps.Clone(m)
	c["a"] = v
	return c
}

func MapOfPointers(m map[string]*T, t *T) map[string]*T { // want `MapOfPointers: proven$`
	c := maps.Clone(m)
	c["a"] = t
	delete(c, "b")
	return c
}

func Slice(s []int) []int { // want `Slice: proven$`
	c := slices.Clone(s)
	c[0] = 1
	return c
}

func SliceOfAny(s []any, v any) []any { // want `SliceOfAny: proven$`
	c := slices.Clone(s)
	c[0] = v
	return c
}

func SliceOfStructs(s []T) []T { // want `SliceOfStructs: proven$`
	c := slices.Clone(s)
	c[0].N = 1
	return c
}

func Sorted(s []int) []int { // want `Sorted: proven$`
	c := slices.Clone(s)
	slices.Sort(c)
	return c
}

func Joined(a []int, b []int) []int { // want `Joined: proven$`
	c := slices.Concat(a, b)
	c[0] = 1
	return c
}

func Repeated(s []int) []int { // want `Repeated: proven$`
	c := slices.Repeat(s, 2)
	c[0] = 1
	return c
}

func InClosure(m map[string]any, fails func(map[string]any) bool) bool { // want `InClosure: proven; runs code through fails$`
	failsWith := func(value any) bool {
		changed := maps.Clone(m)
		changed["a"] = value
		return fails(changed)
	}
	return failsWith(1)
}

// A change made through a pointer, a slice or a map that the copy holds is a
// change to the original's.

func ThroughPointer(s []*T) { // want `ThroughPointer: fails argument-changing\(s\)$`
	c := slices.Clone(s)
	c[0].N = 1
}

func ThroughMapPointer(m map[string]*T) { // want `ThroughMapPointer: fails argument-changing\(m\)$`
	c := maps.Clone(m)
	c["a"].N = 1
}

func ThroughVariable(m map[string]*T) { // want `ThroughVariable: fails argument-changing\(m\)$`
	p := maps.Clone(m)["a"]
	p.N = 1
}

func ThroughRange(s []*T) { // want `ThroughRange: fails argument-changing\(s\)$`
	for _, p := range slices.Clone(s) {
		p.N = 1
	}
}

func ThroughInnerSlice(s [][]int) { // want `ThroughInnerSlice: fails argument-changing\(s\)$`
	c := slices.Clone(s)
	c[0][0] = 1
}

func ThroughInnerMap(m map[string]map[string]int) { // want `ThroughInnerMap: fails argument-changing\(m\)$`
	c := maps.Clone(m)
	c["a"]["b"] = 1
}

func ThroughInterface(s []any) { // want `ThroughInterface: fails argument-changing\(s\)$`
	c := slices.Clone(s)
	c[0].(*T).N = 1
}

func ThroughStruct(s []pair) { // want `ThroughStruct: fails argument-changing\(s\)$`
	c := slices.Clone(s)
	c[0].P.N = 1
}

func ThroughSubslice(s []*T) { // want `ThroughSubslice: fails argument-changing\(s\)$`
	c := slices.Clone(s)[1:]
	c[0].N = 1
}

func ThroughAppend(s []*T) { // want `ThroughAppend: fails argument-changing\(s\)$`
	c := append(slices.Clone(s), nil)
	c[0].N = 1
}

func ThroughAddress(s []*T) { // want `ThroughAddress: fails argument-changing\(s\)$`
	c := slices.Clone(s)
	p := &c[0]
	(*p).N = 1
}

func ThroughField(s []*T) { // want `ThroughField: fails argument-changing\(s\)$`
	h := &struct{ S []*T }{S: nil}
	h.S = slices.Clone(s)
	h.S[0].N = 1
}

func ThroughLiteral(s []*T) { // want `ThroughLiteral: fails argument-changing\(s\)$`
	c := slices.Clone(s)
	func() { c[0].N = 1 }()
}

func ThroughSecondCopy(s []*T) { // want `ThroughSecondCopy: fails argument-changing\(s\)$`
	c := slices.Clone(slices.Clone(s))
	c[0].N = 1
}

func ThroughJoined(a []*T, b []*T) { // want `ThroughJoined: fails argument-changing\(a\), argument-changing\(b\)$`
	c := slices.Concat(a, b)
	c[0].N = 1
}

func ThroughCollected(m map[string]*T) { // want `ThroughCollected: fails .*argument-changing\(m\).*$`
	c := maps.Collect(maps.All(m))
	c["a"].N = 1
}

func zero(s []*T) { // want `zero: fails argument-changing\(s\)$`
	for _, p := range s {
		p.N = 0
	}
}

func ThroughCallee(s []*T) { zero(slices.Clone(s)) } // want `ThroughCallee: fails argument-changing\(s\)$`

func ThroughStored(m map[string]*T, t *T) { // want `ThroughStored: fails argument-changing\(m\), argument-changing\(t\)$`
	c := maps.Clone(m)
	c["a"] = t
	c["a"].N = 1
}

type set map[string]*T

func (s set) reset() { // want `reset: fails .*argument-changing\(this\).*$`
	for _, t := range s {
		t.N = 0
	}
}

func ThroughMethod(s set) { maps.Clone(s).reset() } // want `ThroughMethod: fails .*argument-changing\(s\).*$`

// A variable that can be the original is one, on whichever path.

func MaybeOriginal(s []int, b bool) { // want `MaybeOriginal: fails argument-changing\(s\)$`
	c := slices.Clone(s)
	if b {
		c = s
	}
	c[0] = 1
}

// A slice of an array's, or of a slice's, storage is no copy.

func Subslice(s []int) { // want `Subslice: fails argument-changing\(s\)$`
	c := s[1:]
	c[0] = 1
}

func Grown(s []int) { // want `Grown: fails argument-changing\(s\)$`
	c := slices.Grow(s, 1)
	c[0] = 1
}
