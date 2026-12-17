package provenpurity

import (
	"go/types"
	"slices"
)

// The types that a value of a type parameter can have are the type set of
// its constraint, which go/types works out but doesn't export. A constraint
// is an interface, and its type set is what those of all the elements it
// embeds have in common. A type's holds that type, that of ~T every type
// whose underlying type is T, a union's what any of its terms' holds, and an
// interface's, in its turn, what its own elements' have in common.

// allowedTypes lists the types that a value of t can have: t, or for a type
// parameter the type of each term of its type set, which for a term ~T
// stands for every type whose underlying type is T. ok is false where the
// check can't list them, because the constraint allows every type, or every
// one that is comparable or has some methods, or where it allows none.
func allowedTypes(t types.Type) (allowed []types.Type, ok bool) {
	if t == nil {
		return nil, false
	}
	tp, isParam := types.Unalias(t).(*types.TypeParam)
	if !isParam {
		return []types.Type{t}, true
	}
	terms, ok := typeSetTerms(tp.Constraint())
	if !ok || len(terms) == 0 {
		return nil, false
	}
	for _, term := range terms {
		allowed = append(allowed, term.Type())
	}
	return allowed, true
}

// underlyingTypes lists, each once, the underlying types of the types that
// allowedTypes lists for t, so at least one where ok.
func underlyingTypes(t types.Type) ([]types.Type, bool) {
	allowed, ok := allowedTypes(t)
	if !ok {
		return nil, false
	}
	var underlying []types.Type
	for _, a := range allowed {
		u := a.Underlying()
		if !slices.ContainsFunc(underlying, func(listed types.Type) bool { return types.Identical(listed, u) }) {
			underlying = append(underlying, u)
		}
	}
	return underlying, true
}

// coreType is the underlying type that every type a value of t can have
// shares, or nil where they share none or the check can't list them.
func coreType(t types.Type) types.Type {
	underlying, ok := underlyingTypes(t)
	if !ok || len(underlying) != 1 {
		return nil
	}
	return underlying[0]
}

// mayBe reports whether is holds for some type that a value of t can have,
// or the check can't list them.
func mayBe(t types.Type, is func(types.Type) bool) bool {
	allowed, ok := allowedTypes(t)
	return !ok || slices.ContainsFunc(allowed, is)
}

// typeSetTerms lists the terms whose types make up the type set of t, a
// constraint or an element or a term of one: none where no type is in it. It
// reports false where no list of terms names them all. As go/types does, it
// keeps a type that lacks a method the constraint asks for.
func typeSetTerms(t types.Type) ([]*types.Term, bool) {
	switch u := t.Underlying().(type) {
	case *types.Interface:
		terms, ok := interfaceTerms(u)
		if !ok {
			return nil, false
		}
		return terms, true
	case *types.Union:
		terms, ok := unionTerms(u)
		if !ok {
			return nil, false
		}
		return terms, true
	default:
		return []*types.Term{types.NewTerm(false, t)}, true
	}
}

func unionTerms(u *types.Union) ([]*types.Term, bool) {
	var terms []*types.Term
	for term := range u.Terms() {
		if !types.IsInterface(term.Type()) {
			terms = append(terms, term)
			continue
		}
		inner, ok := typeSetTerms(term.Type())
		if !ok {
			return nil, false
		}
		terms = append(terms, inner...)
	}
	return terms, true
}

// interfaceTerms is typeSetTerms of iface. An element that no terms list
// takes away none of what the others list, unless it allows comparable types
// only.
func interfaceTerms(iface *types.Interface) ([]*types.Term, bool) {
	var terms []*types.Term
	listed, comparableOnly := false, false
	for embedded := range iface.EmbeddedTypes() {
		inner, ok := typeSetTerms(embedded)
		switch {
		case !ok:
			comparableOnly = comparableOnly || allowsComparableOnly(embedded)
		case listed:
			terms = commonTerms(terms, inner)
		default:
			terms, listed = inner, true
		}
	}
	if !listed {
		return nil, false
	}
	if comparableOnly {
		terms = slices.DeleteFunc(slices.Clone(terms), func(term *types.Term) bool { return !types.Comparable(term.Type()) })
	}
	return terms, true
}

func allowsComparableOnly(constraint types.Type) bool {
	iface, ok := constraint.Underlying().(*types.Interface)
	return ok && iface.IsComparable()
}

// commonTerms lists the terms that name the types that both a and b name. Of
// two terms that have a type in common, one always names all that the other
// does.
func commonTerms(a []*types.Term, b []*types.Term) []*types.Term {
	var common []*types.Term
	for _, x := range a {
		if slices.ContainsFunc(b, func(y *types.Term) bool { return includes(y, x) }) {
			common = append(common, x)
			continue
		}
		for _, y := range b {
			if includes(x, y) {
				common = append(common, y)
			}
		}
	}
	return common
}

// includes reports whether x names every type that y does.
func includes(x *types.Term, y *types.Term) bool {
	if x.Tilde() {
		return types.Identical(x.Type().Underlying(), y.Type().Underlying())
	}
	return !y.Tilde() && types.Identical(x.Type(), y.Type())
}
