package provenpurity

import (
	"go/types"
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

// laysOutAs reports whether storage that holds a source can be read and
// written as a target: a target is no larger and asks for no stricter an
// alignment, and has the same kind of value as a source at each place. A type
// parameter is judged by every type that its constraint allows.
func laysOutAs(sizes types.Sizes, target types.Type, source types.Type) bool {
	if types.Identical(target, source) {
		return true
	}
	targets, targetsListed := allowedTypes(target)
	sources, sourcesListed := allowedTypes(source)
	if !targetsListed || !sourcesListed {
		return false
	}
	return !slices.ContainsFunc(targets, func(t types.Type) bool {
		return slices.ContainsFunc(sources, func(s types.Type) bool { return !startsAs(sizes, t, s) })
	})
}

// startsAs is laysOutAs of two types that aren't type parameters.
func startsAs(sizes types.Sizes, target types.Type, source types.Type) bool {
	targetSpans, targetKnown := layoutOf(sizes, target)
	sourceSpans, sourceKnown := layoutOf(sizes, source)
	if !targetKnown || !sourceKnown {
		return false
	}
	size := sizes.Sizeof(target)
	if size > sizes.Sizeof(source) || sizes.Alignof(target) > sizes.Alignof(source) {
		return false
	}
	return slices.EqualFunc(targetSpans, spansBefore(sourceSpans, size), sameSpan)
}

func sameSpan(a span, b span) bool {
	if a.Start != b.Start || a.End != b.End || a.Kind != b.Kind {
		return false
	}
	return a.Kind != spanValue || types.Identical(a.Type, b.Type)
}

// spansBefore lists what spans hold before end, the last cut off there.
func spansBefore(spans []span, end int64) []span {
	var before []span
	for _, s := range spans {
		if s.Start < end {
			before = append(before, span{Start: s.Start, End: min(s.End, end), Kind: s.Kind, Type: s.Type})
		}
	}
	return before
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
