package provenpurity

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// The function that builds a value is charged with what the value's methods
// do to what it held then. So code that stores something more in a value
// answers for what those methods do to what it stores, whoever built it and
// whoever calls them later. A value here is the storage it is in, since the
// code can reach that by a name of another type than the value's.

// assignsPart judges an assignment of what values give to dst, where dst is
// a part of a value, for what the value's methods can do to them. An
// assignment of a whole variable stores in no value it held.
func (j *judge) assignsPart(dst ast.Expr, values []ast.Expr) {
	if _, isVariable := ast.Unparen(dst).(*ast.Ident); isVariable {
		return
	}
	var assigned []origin
	for _, e := range values {
		assigned = append(assigned, j.Flows.origins(e)...)
	}
	if x, ok := ast.Unparen(dst).(*ast.IndexExpr); ok {
		// Assigning an element of a map stores its key there too.
		assigned = append(assigned, j.Flows.origins(x.Index)...)
	}
	for _, o := range sortedOrigins(j.Flows.storing(dst)) {
		j.charge(o, assigned, dst, dst.Pos())
	}
	if !j.fillsWithArguments(dst, values) {
		j.fillsOtherwise(sortedOrigins(j.Flows.storing(dst)))
	}
}

// fillsWithArguments reports whether every value that values and, where dst
// is an element of a map, its key give is one that the function's arguments
// hold, or a zero value, or can carry no code where it is stored. That is
// judged by the type of the place, since a value of a type with methods
// carries them into an interface it is stored in.
func (j *judge) fillsWithArguments(dst ast.Expr, values []ast.Expr) bool {
	given := slices.Clone(values)
	place := j.Pass.TypesInfo.TypeOf(dst)
	if x, ok := ast.Unparen(dst).(*ast.IndexExpr); ok && mayBeMap(j.Pass.TypesInfo.TypeOf(x.X)) {
		given = append(given, x.Index)
		place = j.Pass.TypesInfo.TypeOf(x.X)
	}
	return j.fillsWith(place, given)
}

// fillsWith reports whether every value that given gives, stored in a
// place of type place, is one that the function's arguments hold, or a zero
// value, or carries no code there.
func (j *judge) fillsWith(place types.Type, given []ast.Expr) bool {
	if !j.mayPutCode(place, keySet[types.Type]{}) {
		return true
	}
	return !slices.ContainsFunc(given, func(e ast.Expr) bool {
		if j.isZeroValue(e) {
			return false
		}
		origins := j.Flows.origins(e)
		return len(origins) == 0 || slices.ContainsFunc(origins, func(o origin) bool {
			_, isOwn := j.Params[o.Var]
			return o.Kind != originParam || !isOwn
		})
	})
}

// isZeroValue reports whether e gives a zero value as the code writes it:
// nil, an empty composite literal, or a conversion of one. A zero value
// carries no code.
func (j *judge) isZeroValue(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.CompositeLit:
		return len(x.Elts) == 0
	case *ast.CallExpr:
		tv, ok := j.Pass.TypesInfo.Types[x.Fun]
		return ok && tv.IsType() && len(x.Args) == 1 && j.isZeroValue(x.Args[0])
	default:
		tv, ok := j.Pass.TypesInfo.Types[x]
		return ok && tv.IsNil()
	}
}

// storesOnlyZeroValues reports whether the operation name, one that
// changes what its operand refers to, stores nothing there but zero values,
// as clear does, or only takes something out, as delete does.
func storesOnlyZeroValues(name string) bool {
	return name == "clear" || name == "delete"
}

// fillsOtherwise records that the code can put, in the storage of each of
// the function's own parameters among places, a value that none of the
// arguments holds.
func (j *judge) fillsOtherwise(places []origin) {
	for _, o := range places {
		if name, ok := j.Params[o.Var]; ok && o.Kind == originParam {
			j.FilledOtherwise.add(name)
		}
	}
}

// isAssignment reports whether name is an operation of the syntax that
// assigns a part of a value, which assignsPart judges.
func isAssignment(name string) bool {
	switch name {
	case opPointerFieldWrite, opDerefWrite, opSliceWrite, opArrayPtrWrite, opMapWrite, opIfaceMapWrite:
		return true
	default:
		return false
	}
}

// storesByOperation is storesIn of what e refers to, for the operation name,
// which changes that, where assignsPart doesn't judge what it stores. Such
// an operation, one of the syntax or a predeclared function, as append,
// copy or a send on a channel are, stores there only what its other
// operands, others, give, or only zero values.
func (j *judge) storesByOperation(name string, e ast.Expr, pos token.Pos, others []ast.Expr) {
	if isAssignment(name) {
		return
	}
	j.storesIn(j.Flows.referred(e), e, pos)
	if !storesOnlyZeroValues(name) && !j.fillsWith(j.Pass.TypesInfo.TypeOf(e), others) {
		j.fillsOtherwise(j.Flows.referred(e))
	}
}

// storesIn judges code the check reads no assignment of, such as a callee or
// a call of append, that can store something in each of the storage that
// places name, reached through e: what it stores there is among what the
// storage holds.
func (j *judge) storesIn(places []origin, e ast.Expr, pos token.Pos) {
	for _, o := range places {
		if j.StoredIn.has(o) {
			continue
		}
		j.StoredIn.add(o)
		j.charge(o, j.Flows.stored(o), e, pos)
	}
}

// charge charges the code with what the methods of the value in the storage
// o names do to stored, what the code at pos stores in it through e. It asks
// only about what the code didn't build, since a change to anything else is
// nobody's to see.
func (j *judge) charge(o origin, stored []origin, e ast.Expr, pos token.Pos) {
	if !slices.ContainsFunc(stored, isOutside) {
		return
	}
	into := filling{Stored: stored, Through: e, Pos: pos}
	switch {
	case o.Kind == originLocal:
		j.chargeInline(o.Var.Type(), into)
	case o.Kind == originFresh && j.isCallResult(o.Site) && !j.Flows.Claims.isNewCollection(o.Site):
		j.chargeReached(j.Pass.TypesInfo.TypeOf(o.Site), into)
	case o.Kind == originFresh:
		j.chargeInline(j.Pass.TypesInfo.TypeOf(o.Site), into)
	}
}

// filling is what code stores in a value.
type filling struct {
	Stored []origin
	// Through is the expression the code reaches the value's storage
	// through, and Pos is where it stores.
	Through ast.Expr
	Pos     token.Pos
}

// isCallResult reports whether site is a call of a function or a func
// value, rather than a literal, a conversion or a call of a predeclared
// function.
func (j *judge) isCallResult(site ast.Expr) bool {
	call, ok := site.(*ast.CallExpr)
	if !ok {
		return false
	}
	if _, isFunc := calleeOf(j.Pass.TypesInfo, call).(*types.Func); isFunc {
		return true
	}
	tv, ok := j.Pass.TypesInfo.Types[call.Fun]
	return ok && tv.IsValue()
}

// chargeInline is charge for storage that a value of t is the whole of, or
// that it refers to, as a pointer or a slice does: the types whose values
// are in it are the ones t writes there.
func (j *judge) chargeInline(t types.Type, into filling) {
	held := inlineTypes(t)
	j.chargeMethods(held, into)
	for _, named := range held {
		for _, fn := range embeddedMethods(named) {
			j.runsCodeFrom(into.Stored, named, into.Through, into.Pos, j.embeddedCall(named, fn), runsWithAnyOperand, supplied{In: codeInParts, Method: fn, Receiver: receiverAnyValue}, nil)
		}
	}
}

// chargeReached is charge for what a call gives, whose storage isn't told
// apart from any that it reaches: the value stored in can be of any type
// that t is or reaches and that can hold a reference, or, where t reaches an
// interface or a type parameter, of one the check can't tell, whose methods
// can do anything.
func (j *judge) chargeReached(t types.Type, into filling) {
	reached := j.Types.reached(t)
	j.chargeMethods(slices.DeleteFunc(slices.Clone(j.concrete(t)), func(named *types.Named) bool {
		return !mayReach(named, keySet[types.Type]{})
	}), into)
	if len(reached.Dynamic) == 0 {
		return
	}
	what := "a method of the value this stores in, whose type the check can't tell, may "
	j.changesIn(into.Stored, into.Through, what+"change what it stores", into.Pos, direct())
	j.identityIn(into.Stored, into.Through, what+"read the identity of what it stores", into.Pos, direct())
	for _, o := range into.Stored {
		if fromVariable(o) {
			j.supplies(o.Var)
		}
		if o.Kind == originGiven {
			j.suppliesGiven(o.Var)
		}
	}
}

// chargeMethods charges the code with what the methods of each of named,
// run on a value that holds what into stores, do to that.
func (j *judge) chargeMethods(named []*types.Named, into filling) {
	var methods []*types.Func
	for _, n := range named {
		methods = append(methods, j.callableMethods(n)...)
	}
	if len(methods) == 0 {
		return
	}
	taken := j.ranAll(j.groupOf(methods), boundToReceiver)
	if f, ok := taken.Stands[AspectArgumentChanging]; ok {
		j.changesIn(into.Stored, into.Through, f.Cause, into.Pos, route{Via: f.Via, Uncataloged: f.Uncataloged})
	}
	if f, ok := taken.Stands[AspectIdentityReading]; ok {
		j.identityIn(into.Stored, into.Through, f.Cause, into.Pos, route{Via: f.Via, Uncataloged: f.Uncataloged})
	}
	if taken.Runs == runsNoParameterCode {
		return
	}
	for _, n := range named {
		j.runsCodeFrom(into.Stored, n, into.Through, into.Pos, taken.What, runsWithAnyOperand, anywhere(taken.In), nil)
	}
}

// callableMethods lists the methods of named, or of a pointer to it, that
// whoever has a value of it can call: an unexported method of another
// package runs only where that package's code calls it.
func (j *judge) callableMethods(named *types.Named) []*types.Func {
	return slices.DeleteFunc(slices.Clone(j.methodsOf(named)), func(fn *types.Func) bool {
		return !fn.Exported() && fn.Pkg() != j.Pass.Pkg
	})
}

// inlineTypes lists the named types of the values in the storage of a value
// of t, or in the storage that one refers to: t itself, or what it points to
// or holds as elements, then the types of its fields and elements in turn,
// through no pointer, slice, map or channel.
func inlineTypes(t types.Type) []*types.Named {
	var named []*types.Named
	seen := keySet[types.Type]{}
	for waiting := referredTypes(t); len(waiting) > 0; {
		next := waiting[0]
		waiting = waiting[1:]
		if seen.has(next) {
			continue
		}
		seen.add(next)
		if n, ok := types.Unalias(next).(*types.Named); ok && !types.IsInterface(n) {
			named = append(named, n)
		}
		waiting = append(waiting, partTypes(next)...)
	}
	return named
}

// partTypes lists the types of the fields of a struct type t, or of the
// elements of an array type, which its values hold in themselves.
func partTypes(t types.Type) []types.Type {
	switch u := t.Underlying().(type) {
	case *types.Struct:
		var parts []types.Type
		for _, field := range structFields(u) {
			parts = append(parts, field.Type())
		}
		return parts
	case *types.Array:
		return []types.Type{u.Elem()}
	default:
		return nil
	}
}

// referredTypes lists the types of the values in the storage that a value of
// t refers to, where it is a reference, and otherwise t, for each type that
// such a value can have. A type parameter whose types the check can't list
// gives itself: the methods of those are its caller's to supply.
func referredTypes(t types.Type) []types.Type {
	allowed, ok := allowedTypes(t)
	if !ok {
		return []types.Type{t}
	}
	var referred []types.Type
	for _, a := range allowed {
		referred = append(referred, referredByType(a)...)
	}
	return referred
}

// referredByType is referredTypes of t, which isn't a type parameter.
func referredByType(t types.Type) []types.Type {
	switch u := t.Underlying().(type) {
	case *types.Pointer:
		return []types.Type{u.Elem()}
	case *types.Slice:
		return []types.Type{t, u.Elem()}
	case *types.Map:
		return []types.Type{t, u.Key(), u.Elem()}
	case *types.Chan:
		return []types.Type{t, u.Elem()}
	default:
		return []types.Type{t}
	}
}

// isOutside reports whether o is what the code didn't build.
func isOutside(o origin) bool {
	switch o.Kind {
	case originParam, originGlobal, originUnknown, originCopy:
		return true
	case originLiteral, originFunc, originFresh, originLocal, originTyped, originUntold, originGiven:
		return false
	}
	return true
}
