package provenpurity

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

// givesTyped reports whether converting a value of from to target may
// convert an unsafe.Pointer to a pointer to some type, through which code
// reads what is there as that type.
func givesTyped(from types.Type, target types.Type) bool {
	return !types.Identical(from, target) && mayBeBasic(from, types.UnsafePointer) && mayBe(target, func(allowed types.Type) bool {
		_, isPointer := allowed.Underlying().(*types.Pointer)
		return isPointer
	})
}

// isReread reports whether c, a conversion, may convert an unsafe.Pointer to
// a pointer to some type.
func (f *flows) isReread(c *ast.CallExpr) bool {
	return len(c.Args) == 1 && givesTyped(f.Info.TypeOf(c.Args[0]), f.Info.TypeOf(c.Fun))
}

// misfitOf is how what c, a conversion that isReread holds of, converts a
// pointer to differs from what it gives a pointer to, for every type that
// either can be.
func (f *flows) misfitOf(c *ast.CallExpr) misfitSet {
	if found, ok := f.Misfits[c]; ok {
		return found
	}
	found := f.findMisfit(c)
	f.Misfits[c] = found
	return found
}

func (f *flows) findMisfit(c *ast.CallExpr) misfitSet {
	sources, shown := f.pointees(c.Args[0], keySet[types.Object]{})
	if !shown {
		return misfitSet{misfitUntold: {}}
	}
	by, ok := f.Accesses[c]
	if !ok {
		by = accessAny
	}
	found := misfitSet{}
	for _, wanted := range pointedTo(f.Info.TypeOf(c.Fun)) {
		for _, source := range sources {
			compared := comparison{Sizes: f.Claims.Sizes, Taken: nil}
			maps.Copy(found, compared.between(wanted, source, by))
		}
	}
	return found
}

// givesUntraced reports whether call, a conversion to target, can give a
// pointer through which code reaches storage that what it converts doesn't
// lead to: one made from a number, or to a type that can reach past what is
// there, or that takes a number there for an address. One to a type that only
// has numbers where there are addresses still points to what is there.
func (f *flows) givesUntraced(call *ast.CallExpr, target types.Type) bool {
	if givesPointer(f.Info.TypeOf(call.Args[0]), target) {
		return true
	}
	if !f.isReread(call) {
		return false
	}
	found := f.misfitOf(call)
	return found.has(misfitMismatched) || found.has(misfitUntold)
}

// stepRereads lets storage that the code rereads as another type hold
// anything, where it has an address that the code can write a number over or
// the check can't tell what the code does to it, and reports whether any set
// grew.
func (f *flows) stepRereads() bool {
	grew := false
	for _, c := range f.Rereads {
		if found := f.misfitOf(c); found.has(misfitIdentity) || found.has(misfitUntold) {
			grew = f.store(f.isOf(c.Args[0]), originSet{newOrigin(originUnknown): {}}) || grew
		}
	}
	return grew
}

// rereads judges c, a conversion to target, where it may convert an
// unsafe.Pointer to a pointer to some type. It does nothing of its own where
// the check shows every type that what it converts was made a pointer to, and
// that each lays out as the type that target points to. Where that has a
// string in place of a slice, the string shares the slice's bytes.
func (j *judge) rereads(target types.Type, c *ast.CallExpr) {
	if !j.Flows.isReread(c) {
		return
	}
	found := j.Flows.misfitOf(c)
	if found.has(misfitUntold) {
		j.unsettled(c.Pos(), "a conversion of an unsafe.Pointer to "+types.TypeString(target, nil)+", where the check can't tell that what it points to lays out the same", c.Args)
		return
	}
	if found.has(misfitShared) {
		j.Shares = append(j.Shares, share{Of: c.Args[0], Storage: j.Flows.origins(c.Args[0]), Pos: c.Pos()})
	}
	operands := map[string][]ast.Expr{"p": {c.Args[0]}}
	if found.has(misfitIdentity) {
		j.op(opIdentityReread, c.Pos(), operands, "")
	}
	if found.has(misfitMismatched) {
		j.op(opMismatchedReread, c.Pos(), operands, "")
	}
}

// pointedTo lists the type that each pointer type a value of t can have
// points to.
func pointedTo(t types.Type) []types.Type {
	allowed, _ := allowedTypes(t)
	var elems []types.Type
	for _, a := range allowed {
		if pointer, ok := a.Underlying().(*types.Pointer); ok {
			elems = append(elems, pointer.Elem())
		}
	}
	return elems
}

// pointees lists the types of what the pointer that e gives can have been
// made a pointer to, going back from an unsafe.Pointer through the
// conversions and the local variables that give it. It leaves out what a
// pointer made from a number points to, since the conversion that makes one
// fails by itself. It reports false where the code doesn't show them all.
// seen holds the variables gone through.
func (f *flows) pointees(e ast.Expr, seen keySet[types.Object]) ([]types.Type, bool) {
	if f.isNil(e) {
		return nil, true
	}
	t := f.Info.TypeOf(e)
	allowed, ok := allowedTypes(t)
	if !ok || slices.ContainsFunc(allowed, func(a types.Type) bool { return !isAddress(a) }) {
		return nil, false
	}
	found := pointedTo(t)
	if !mayBeBasic(t, types.UnsafePointer) {
		return found, true
	}
	givers, ok := f.givers(e, seen)
	if !ok {
		return nil, false
	}
	for _, giver := range givers {
		given, ok := f.pointees(giver, seen)
		if !ok {
			return nil, false
		}
		found = append(found, given...)
	}
	return found, true
}

// isNil reports whether e is nil, converted to whatever type or not.
func (f *flows) isNil(e ast.Expr) bool {
	if f.Info.Types[e].IsNil() {
		return true
	}
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	_, isNil := f.Info.Uses[id].(*types.Nil)
	return isNil
}

// isAddress reports whether a value of t is a pointer, an unsafe.Pointer or
// a uintptr.
func isAddress(t types.Type) bool {
	if _, ok := t.Underlying().(*types.Pointer); ok {
		return true
	}
	return mayBeBasic(t, types.UnsafePointer) || mayBeBasic(t, types.Uintptr)
}

// givers lists the expressions that the code shows e, an unsafe.Pointer, to
// have its value from: what a conversion converts, and all that the code
// assigns to a local variable, other than one it goes through already. It
// reports false for any other expression, for a parameter, and for a variable
// that code can assign through a pointer.
func (f *flows) givers(e ast.Expr, seen keySet[types.Object]) ([]ast.Expr, bool) {
	if call, ok := ast.Unparen(e).(*ast.CallExpr); ok {
		return call.Args, f.Info.Types[call.Fun].IsType()
	}
	v, ok := f.localVar(e)
	if !ok || f.Addressed.has(v) || f.isParameter(v) {
		return nil, false
	}
	if seen.has(v) {
		return nil, true
	}
	seen.add(v)
	given, ok := f.assignedWhole(v)
	if !ok {
		return nil, false
	}
	return given, true
}

// isParameter reports whether v is a parameter of the function or of a
// function literal in it.
func (f *flows) isParameter(v *types.Var) bool {
	held, ok := f.Vars[v]
	return ok && held.has(varOrigin(originParam, v))
}

// assignedWhole lists what the code assigns to v, a local variable. It
// reports false where that can be an element of what the code writes.
func (f *flows) assignedWhole(v *types.Var) ([]ast.Expr, bool) {
	var given []ast.Expr
	for _, edge := range f.Edges {
		if edge.Dst != v {
			continue
		}
		if edge.Holds != holdWhole {
			return nil, false
		}
		given = append(given, edge.Src)
	}
	return given, true
}

// collectLoads records which of the conversions of code that reread storage
// the code only loads a value through, as soon as it has the pointer.
func (f *flows) collectLoads(code ast.Node) {
	if len(f.Rereads) == 0 {
		return
	}
	var path []ast.Node
	ast.Inspect(code, func(n ast.Node) bool {
		if n == nil {
			path = path[:len(path)-1]
			return true
		}
		path = append(path, n)
		if c, ok := n.(*ast.CallExpr); ok && slices.Contains(f.Rereads, c) {
			f.Accesses[c] = accessAny
			if f.isLoaded(path) {
				f.Accesses[c] = accessLoad
			}
		}
		return true
	})
}

// isLoaded reports whether the code only loads what the pointer that the last
// node of path gives points to, or a part of it. path is that node and those
// it is in, the outermost first.
func (f *flows) isLoaded(path []ast.Node) bool {
	side := atPointer
	for i := len(path) - 2; i >= 0; i-- {
		place, ok := path[i+1].(ast.Expr)
		if !ok {
			return false
		}
		switch f.partOf(path[i], place, side) {
		case partSame:
		case partFollowed:
			side = inPointee
		case partNone:
			return side == inPointee && !f.reachesPlace(path[i], place)
		}
	}
	return false
}

// part is how an expression that a place is in gives the place.
type part int

const (
	// partNone is that it doesn't: it takes the value there.
	partNone part = iota
	// partSame is that it is the place, or a part of it.
	partSame
	// partFollowed is that it is what the pointer there points to, or a part
	// of that.
	partFollowed
)

// partOf is how parent, the node that place is directly in, gives the place:
// what the pointer that place gives points to, unless side says that place
// is already in there.
func (f *flows) partOf(parent ast.Node, place ast.Expr, side pointerSide) part {
	followed := side == inPointee
	inPlace := partFollowed
	if followed {
		inPlace = partSame
	}
	switch x := parent.(type) {
	case *ast.ParenExpr:
		return partSame
	case *ast.StarExpr:
		if !followed {
			return partFollowed
		}
	case *ast.SelectorExpr:
		selection, ok := f.Info.Selections[x]
		if ok && selection.Kind() == types.FieldVal && selection.Indirect() != followed && len(selection.Index()) == 1 {
			return inPlace
		}
	case *ast.IndexExpr:
		if x.X == place && isArray(f.Info.TypeOf(place)) == followed && f.isArrayOrPointer(place) {
			return inPlace
		}
	}
	return partNone
}

// isArrayOrPointer reports whether e gives an array or a pointer to one, as
// code that indexes e can index.
func (f *flows) isArrayOrPointer(e ast.Expr) bool {
	t := f.Info.TypeOf(e)
	if isArray(t) {
		return true
	}
	_, isPointer := coreType(t).(*types.Pointer)
	return isPointer
}

// reachesPlace reports whether parent, the node that place is directly in,
// assigns the place or takes its address.
func (f *flows) reachesPlace(parent ast.Node, place ast.Expr) bool {
	switch x := parent.(type) {
	case *ast.AssignStmt:
		return slices.Contains(x.Lhs, place)
	case *ast.IncDecStmt:
		return true
	case *ast.UnaryExpr:
		return x.Op == token.AND
	case *ast.RangeStmt:
		return x.Key == place || x.Value == place
	case *ast.SliceExpr:
		return x.X == place && !isReference(f.Info.TypeOf(place)) && !isStringType(f.Info.TypeOf(place))
	case *ast.SelectorExpr:
		return f.AddressTaken.has(place) || f.selectsWithin(x)
	default:
		return false
	}
}

// selectsWithin reports whether x selects a field of what its operand gives,
// rather than of what a pointer there points to, or the check doesn't follow
// which.
func (f *flows) selectsWithin(x *ast.SelectorExpr) bool {
	selection, ok := f.Info.Selections[x]
	return ok && selection.Kind() == types.FieldVal && (!selection.Indirect() || len(selection.Index()) > 1)
}

// pointerSide is which side of the pointer that a path's last node gives a
// place is on.
type pointerSide int

const (
	// atPointer is the pointer itself, or a part of what holds it.
	atPointer pointerSide = iota
	// inPointee is what the pointer points to, or a part of it.
	inPointee
)
