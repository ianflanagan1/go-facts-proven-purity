package provenpurity

import (
	"go/ast"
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
	sources, shown := f.pointees(c.Args[0], map[types.Object]bool{})
	if !shown {
		return misfitSet{misfitUntold: true}
	}
	found := misfitSet{}
	for _, wanted := range pointedTo(f.Info.TypeOf(c.Fun)) {
		for _, source := range sources {
			maps.Copy(found, misfitBetween(f.Claims.Sizes, wanted, source))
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
	return found[misfitMismatched] || found[misfitUntold]
}

// stepRereads lets storage that the code rereads as another type hold
// anything, where it has an address that the code can write a number over or
// the check can't tell what the code does to it, and reports whether any set
// grew.
func (f *flows) stepRereads() bool {
	grew := false
	for _, c := range f.Rereads {
		if found := f.misfitOf(c); found[misfitIdentity] || found[misfitUntold] {
			grew = f.store(f.isOf(c.Args[0]), originSet{newOrigin(originUnknown): true}) || grew
		}
	}
	return grew
}

// rereads judges c, a conversion to target, where it may convert an
// unsafe.Pointer to a pointer to some type. It does nothing of its own where
// the check shows every type that what it converts was made a pointer to, and
// that each lays out as the type that target points to.
func (j *judge) rereads(target types.Type, c *ast.CallExpr) {
	if !j.Flows.isReread(c) {
		return
	}
	found := j.Flows.misfitOf(c)
	if found[misfitUntold] {
		j.unsettled(c.Pos(), "a conversion of an unsafe.Pointer to "+types.TypeString(target, types.RelativeTo(j.Pass.Pkg))+", where the check can't tell that what it points to lays out the same", c.Args)
		return
	}
	operands := map[string][]ast.Expr{"p": {c.Args[0]}}
	if found[misfitIdentity] {
		j.op(opIdentityReread, c.Pos(), operands, "")
	}
	if found[misfitMismatched] {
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
func (f *flows) pointees(e ast.Expr, seen map[types.Object]bool) ([]types.Type, bool) {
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
func (f *flows) givers(e ast.Expr, seen map[types.Object]bool) ([]ast.Expr, bool) {
	if call, ok := ast.Unparen(e).(*ast.CallExpr); ok {
		return call.Args, f.Info.Types[call.Fun].IsType()
	}
	v, ok := f.localVar(e)
	if !ok || f.Addressed[v] || f.isParameter(v) {
		return nil, false
	}
	if seen[v] {
		return nil, true
	}
	seen[v] = true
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
	return ok && held[varOrigin(originParam, v)]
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
