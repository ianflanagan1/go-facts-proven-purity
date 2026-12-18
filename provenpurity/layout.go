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
	// misfitShared is that the type has a string where the storage holds a
	// slice of bytes, which code only loads: a change to those bytes is then
	// one to the string's.
	misfitShared misfit = "shared"
	// misfitUntold is that they differ in another way, or that the check
	// can't tell whether they do.
	misfitUntold misfit = "untold"
)

// misfitSet is every way in which some storage differs from a type, none
// where code can read and write the storage as that type as Go's typed code
// would.
type misfitSet map[misfit]bool

// access is what code does with storage that it rereads as another type.
type access int

const (
	// accessAny is anything: the code has a pointer to the storage as that
	// type, through which it can write there too.
	accessAny access = iota
	// accessLoad is that it only loads the value there, or a part of it, as
	// soon as it has the pointer.
	accessLoad
)

// comparison compares the storage of one conversion with the type that it
// rereads the storage as.
type comparison struct {
	Sizes types.Sizes
	// Taken lists each pair of types that one value refers to one of, and a
	// value in its place the other, whose comparison has begun. It takes them
	// to fit from then on, since one that doesn't makes the whole not fit, so
	// that types that lead back to themselves end.
	Taken []typePair
}

// typePair is a type that code rereads storage as, and the storage's.
type typePair struct {
	Target types.Type
	Source types.Type
}

// maxTaken is the most pairs of types that one comparison follows, since a
// generic type can lead to ever more of its own instances.
const maxTaken = 256

// between is how storage that holds a source differs from a target, for code
// that does with it what by says. A type parameter is judged by every type
// that its constraint allows.
func (c *comparison) between(target types.Type, source types.Type, by access) misfitSet {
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
			maps.Copy(found, c.betweenListed(t, s, by))
		}
	}
	return found
}

// betweenListed is between of two types that aren't type parameters.
func (c *comparison) betweenListed(target types.Type, source types.Type, by access) misfitSet {
	targetSpans, targetKnown := layoutOf(c.Sizes, target)
	sourceSpans, sourceKnown := layoutOf(c.Sizes, source)
	if !targetKnown || !sourceKnown {
		return misfitSet{misfitUntold: true}
	}
	found := c.betweenLayouts(targetSpans, sourceSpans, by)
	if c.Sizes.Sizeof(target) > c.Sizes.Sizeof(source) || c.Sizes.Alignof(target) > c.Sizes.Alignof(source) {
		found[misfitMismatched] = true
	}
	return found
}

// betweenLayouts is how the spans of some storage, source, differ from those
// of the type that it is reread as, target, where they overlap.
func (c *comparison) betweenLayouts(target []span, source []span, by access) misfitSet {
	found := misfitSet{}
	for _, t := range target {
		for _, s := range source {
			if t.Start < s.End && s.Start < t.End {
				maps.Copy(found, c.betweenSpans(t, s, by))
			}
		}
	}
	return found
}

// betweenSpans is how s, a span of some storage, differs from t, one that
// overlaps it, of the type that the storage is reread as.
func (c *comparison) betweenSpans(t span, s span, by access) misfitSet {
	switch {
	case t.Kind == spanValue && s.Kind == spanValue:
		return c.betweenValues(t, s, by)
	case t.Kind == s.Kind:
		return misfitSet{}
	case t.Kind == spanNumber && s.Kind == spanUnset, s.Kind == spanNumber && holdsAddress(t):
		return misfitSet{misfitMismatched: true}
	case t.Kind == spanNumber && holdsAddress(s):
		return misfitSet{misfitIdentity: true}
	case t.Kind == spanNumber && s.Kind == spanValue && by == accessLoad:
		// A bool is a byte that is 1 or 0, which code that writes a number
		// there could leave neither.
		return misfitSet{}
	default:
		return misfitSet{misfitUntold: true}
	}
}

// betweenValues is betweenSpans of two values that aren't numbers.
func (c *comparison) betweenValues(t span, s span, by access) misfitSet {
	if t.Start != s.Start {
		return misfitSet{misfitUntold: true}
	}
	if isString(t.Type) && by == accessLoad && c.isByteSlice(s.Type) {
		return misfitSet{misfitShared: true}
	}
	if t.End != s.End || !c.alike(t.Type, s.Type, by) {
		return misfitSet{misfitUntold: true}
	}
	return misfitSet{}
}

// alike reports whether a value of the underlying type source is one of the
// underlying type target too: they are one type, or two pointers, or two
// slices, to types that lay out the same.
func (c *comparison) alike(target types.Type, source types.Type, by access) bool {
	if types.Identical(target, source) {
		return true
	}
	switch t := target.(type) {
	case *types.Pointer:
		s, ok := source.(*types.Pointer)
		return ok && c.referentsFit(t.Elem(), s.Elem(), by)
	case *types.Slice:
		s, ok := source.(*types.Slice)
		return ok && c.elementsFit(t.Elem(), s.Elem()) && c.referentsFit(t.Elem(), s.Elem(), by)
	default:
		return false
	}
}

// elementsFit reports whether an element that is a target takes as much room
// as one that is a source, for every type that either can be, so that a slice
// of the one has its elements where a slice of the other does.
func (c *comparison) elementsFit(target types.Type, source types.Type) bool {
	targets, _ := allowedTypes(target)
	sources, _ := allowedTypes(source)
	for _, t := range targets {
		for _, s := range sources {
			if c.hasParameter(t) || c.hasParameter(s) || c.Sizes.Sizeof(t) != c.Sizes.Sizeof(s) {
				return false
			}
		}
	}
	return true
}

// hasParameter reports whether t holds in itself a value of a type parameter,
// or is too large to list, so that the check can't tell its size.
func (c *comparison) hasParameter(t types.Type) bool {
	_, known := layoutOf(c.Sizes, t)
	return !known
}

// referentsFit reports whether code can read and write a source, which a
// value refers to, as a target. Where code can also put a value that refers
// to a target in that value's place, which other code then follows to a
// source, that has to hold the other way round too.
func (c *comparison) referentsFit(target types.Type, source types.Type, by access) bool {
	if !c.referentFits(target, source) {
		return false
	}
	return by == accessLoad || c.referentFits(source, target)
}

func (c *comparison) referentFits(target types.Type, source types.Type) bool {
	if slices.ContainsFunc(c.Taken, func(taken typePair) bool {
		return types.Identical(taken.Target, target) && types.Identical(taken.Source, source)
	}) {
		return true
	}
	if len(c.Taken) >= maxTaken {
		return false
	}
	c.Taken = append(c.Taken, typePair{Target: target, Source: source})
	return len(c.between(target, source, accessAny)) == 0
}

// isByteSlice reports whether t, an underlying type, is a slice whose elements
// are each one byte that code can read as a number.
func (c *comparison) isByteSlice(t types.Type) bool {
	s, ok := t.(*types.Slice)
	if !ok {
		return false
	}
	elements, listed := allowedTypes(s.Elem())
	return listed && !slices.ContainsFunc(elements, func(element types.Type) bool {
		return c.hasParameter(element) || c.Sizes.Sizeof(element) != 1 ||
			len(c.between(types.Typ[types.Uint8], element, accessLoad)) > 0
	})
}

func isString(t types.Type) bool {
	basic, ok := t.(*types.Basic)
	return ok && basic.Info()&types.IsString != 0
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

// isStringType reports whether every value of t is a string.
func isStringType(t types.Type) bool {
	underlying := coreType(t)
	return underlying != nil && isString(underlying)
}
