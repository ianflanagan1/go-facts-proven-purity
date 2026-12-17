package provenpurity

import (
	"go/types"
	"maps"
	"slices"
)

// Code that converts an unsafe.Pointer to a *T reads, and can write, the
// storage it points to as a T, whatever the storage holds. That does what Go's
// typed code does only where a T lays the same kinds of value out at the same
// places as the type that the storage has: otherwise the code can read an
// address as a number, follow a number as an address, read bytes that nothing
// sets or reach past the storage.

// spanKind is what a stretch of storage holds.
type spanKind int

const (
	// spanNumber is numbers, of any type: every pattern of bytes is one, and
	// a number's value fixes its bytes.
	spanNumber spanKind = iota
	// spanUnset is padding, or a blank field, whose bytes nothing sets.
	spanUnset
	// spanValue is one value of any other type, such as a pointer, a string,
	// an interface or a bool, which only that type reads as it was written.
	spanValue
)

// span is a stretch of the storage of a value: its bytes from Start to
// before End, which hold what Kind says, and for a spanValue one value of the
// underlying type Type.
type span struct {
	Start int64
	End   int64
	Kind  spanKind
	Type  types.Type
}

// maxSpans is the most spans that layoutOf lists for an array, so that a
// huge one doesn't stall the check.
const maxSpans = 1024

// misfit is a way in which storage differs from a type that code rereads it
// as.
type misfit string

const (
	// misfitIdentity is that the type has a number where the storage holds a
	// value that is an address, or holds one.
	misfitIdentity misfit = "identity"
	// misfitMismatched is that the type reaches past the storage, asks for a
	// stricter alignment, or has a value that is an address, or holds one,
	// where the storage has a number, or a number where nothing sets the
	// storage's bytes.
	misfitMismatched misfit = "mismatched"
	// misfitUntold is that they differ in another way, or that the check
	// can't tell whether they do.
	misfitUntold misfit = "untold"
)

// misfitSet is every way in which some storage differs from a type, none
// where code can read and write the storage as that type as Go's typed code
// would.
type misfitSet map[misfit]bool

// misfitBetween is how storage that holds a source differs from a target. A
// type parameter is judged by every type that its constraint allows.
func misfitBetween(sizes types.Sizes, target types.Type, source types.Type) misfitSet {
	if types.Identical(target, source) {
		return misfitSet{}
	}
	targets, targetsListed := allowedTypes(target)
	sources, sourcesListed := allowedTypes(source)
	if !targetsListed || !sourcesListed {
		return misfitSet{misfitUntold: true}
	}
	found := misfitSet{}
	for _, t := range targets {
		for _, s := range sources {
			maps.Copy(found, misfitOfListed(sizes, t, s))
		}
	}
	return found
}

// misfitOfListed is misfitBetween of two types that aren't type parameters.
func misfitOfListed(sizes types.Sizes, target types.Type, source types.Type) misfitSet {
	targetSpans, targetKnown := layoutOf(sizes, target)
	sourceSpans, sourceKnown := layoutOf(sizes, source)
	if !targetKnown || !sourceKnown {
		return misfitSet{misfitUntold: true}
	}
	found := misfitOfLayouts(targetSpans, sourceSpans)
	if sizes.Sizeof(target) > sizes.Sizeof(source) || sizes.Alignof(target) > sizes.Alignof(source) {
		found[misfitMismatched] = true
	}
	return found
}

// misfitOfLayouts is how the spans of some storage, source, differ from
// those of the type that it is reread as, target, where they overlap.
func misfitOfLayouts(target []span, source []span) misfitSet {
	found := misfitSet{}
	for _, t := range target {
		for _, s := range source {
			if t.Start < s.End && s.Start < t.End {
				maps.Copy(found, misfitOfSpans(t, s))
			}
		}
	}
	return found
}

// misfitOfSpans is how s, a span of some storage, differs from t, one that
// overlaps it, of the type that the storage is reread as.
func misfitOfSpans(t span, s span) misfitSet {
	switch {
	case t.Kind == spanValue && s.Kind == spanValue:
		if t.Start == s.Start && t.End == s.End && types.Identical(t.Type, s.Type) {
			return misfitSet{}
		}
		return misfitSet{misfitUntold: true}
	case t.Kind == s.Kind:
		return misfitSet{}
	case t.Kind == spanNumber && s.Kind == spanUnset, s.Kind == spanNumber && holdsAddress(t):
		return misfitSet{misfitMismatched: true}
	case t.Kind == spanNumber && holdsAddress(s):
		return misfitSet{misfitIdentity: true}
	default:
		return misfitSet{misfitUntold: true}
	}
}

// holdsAddress reports whether s is a value that is an address, or holds
// one, as each that isn't a number does but a bool.
func holdsAddress(s span) bool {
	if s.Kind != spanValue {
		return false
	}
	basic, ok := s.Type.(*types.Basic)
	return !ok || basic.Info()&types.IsBoolean == 0
}

// layoutOf lists, in order, the spans that make up the storage of a t, of
// which two that meet are never both numbers or both unset. It reports false
// where t holds in itself a value of a type parameter, whose size the check
// can't tell, or is or holds too large an array.
func layoutOf(sizes types.Sizes, t types.Type) ([]span, bool) {
	if _, isParam := types.Unalias(t).(*types.TypeParam); isParam {
		return nil, false
	}
	switch u := t.Underlying().(type) {
	case *types.Struct:
		spans, ok := structLayout(sizes, u)
		if !ok {
			return nil, false
		}
		return spans, true
	case *types.Array:
		spans, ok := arrayLayout(sizes, u)
		if !ok {
			return nil, false
		}
		return spans, true
	case *types.Basic:
		if u.Info()&types.IsNumeric != 0 {
			return []span{{Start: 0, End: sizes.Sizeof(u), Kind: spanNumber, Type: nil}}, true
		}
	}
	return []span{{Start: 0, End: sizes.Sizeof(t), Kind: spanValue, Type: t.Underlying()}}, true
}

func structLayout(sizes types.Sizes, s *types.Struct) ([]span, bool) {
	fields := structFields(s)
	layouts := make([][]span, 0, len(fields))
	for _, field := range fields {
		layout, ok := layoutOf(sizes, field.Type())
		if !ok {
			return nil, false
		}
		layouts = append(layouts, layout)
	}
	var spans []span
	for i, offset := range sizes.Offsetsof(fields) {
		spans = withUnset(spans, offset)
		if fields[i].Name() != "_" {
			spans = withSpans(spans, layouts[i], offset)
		}
	}
	return withUnset(spans, sizes.Sizeof(s)), true
}

func arrayLayout(sizes types.Sizes, a *types.Array) ([]span, bool) {
	element, ok := layoutOf(sizes, a.Elem())
	if !ok {
		return nil, false
	}
	if a.Len() == 0 || len(element) == 0 {
		return nil, true
	}
	if len(element) == 1 && element[0].Kind != spanValue {
		size := sizes.Sizeof(a)
		return []span{{Start: 0, End: size, Kind: element[0].Kind, Type: nil}}, size > 0
	}
	if a.Len() > maxSpans/int64(len(element)) {
		return nil, false
	}
	var spans []span
	for i := range a.Len() {
		spans = withSpans(spans, element, i*sizes.Sizeof(a.Elem()))
	}
	return spans, true
}

// withUnset is spans and, where they end before end, an unset span up to
// there.
func withUnset(spans []span, end int64) []span {
	start := int64(0)
	if len(spans) > 0 {
		start = spans[len(spans)-1].End
	}
	if start >= end {
		return spans
	}
	return withSpans(spans, []span{{Start: start, End: end, Kind: spanUnset, Type: nil}}, 0)
}

// withSpans is spans and then those of more, moved by offset, the first
// joined to the last of spans where both are numbers or both unset.
func withSpans(spans []span, more []span, offset int64) []span {
	joined := slices.Clone(spans)
	for _, s := range more {
		start := offset + s.Start
		if last := len(joined) - 1; last >= 0 && s.Kind != spanValue && joined[last].Kind == s.Kind {
			start = joined[last].Start
			joined = joined[:last]
		}
		joined = append(joined, span{Start: start, End: offset + s.End, Kind: s.Kind, Type: s.Type})
	}
	return joined
}
