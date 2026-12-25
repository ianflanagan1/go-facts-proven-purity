package provenpurity

import (
	"go/ast"
	"go/types"
	"maps"
	"slices"
)

// A call can store what it is passed only in what the callee can change. So
// the flows ask the verdict on the callee, as it stands, what that is: it
// only grows while the package is judged, so what they hold only grows too.

// settle takes the sets to a fixed point, with lookup giving the verdicts on
// the functions the code calls as they stand. They stand where they did
// unless what one of those functions can change has grown since. What a call
// can store turns on the sets too, so it is asked again once they stand.
func (f *flows) settle(lookup func(fn *types.Func) (Verdict, bool)) {
	f.Lookup = lookup
	settled := f.Settled == settledOnce
	for f.linksMore() || !settled {
		for f.step() {
		}
		settled = true
		clear(f.Reached)
		clear(f.Yielded)
		clear(f.Referred)
	}
	f.Settled = settledOnce
}

// linksMore finds what each call can store as the sets and the verdicts
// stand, and reports whether that differs from what it last found.
func (f *flows) linksMore() bool {
	more := false
	for _, call := range f.Calls {
		changed := f.changedBy(call)
		if !slices.Equal(changed, f.Changed[call]) {
			more = true
		}
		f.Changed[call] = changed
		built := f.builtInto(call)
		if last, ok := f.Built[call]; !ok || len(built) != len(last) {
			more = true
		}
		f.Built[call] = built
	}
	return more
}

// linkOperands lets the storage that each operand call's callee can change
// reaches hold what the call passes, all, and reports whether any set grew.
func (f *flows) linkOperands(call *ast.CallExpr, all originSet) bool {
	into := originSet{}
	if f.givesOnlyLiterals(call) {
		return false
	}
	for _, a := range f.Changed[call] {
		if f.refersOn(f.Info.TypeOf(a)) {
			into.addAll(f.of(a))
		}
	}
	f.addResults(into)
	if f.runsCallersCode(call) {
		f.deleteCallers(into)
		return f.store(into, all)
	}
	grew := f.linkBuilt(call, all)
	grew = f.store(into, all) || grew
	built, ok := f.Built[call]
	if !ok {
		return grew
	}
	return f.store(built, originSet{untoldOrigin(nil): {}}) || grew
}

// linkBuilt lets what the function built, of the storage that the operands
// of call reach, hold all, what the call passes, where the callee runs code
// that they supply: what its caller supplied can store things there.
func (f *flows) linkBuilt(call *ast.CallExpr, all originSet) bool {
	fn, ok := calleeOf(f.Info, call).(*types.Func)
	if !ok || isDynamicMethod(f.Info, call) {
		return false
	}
	if v, judged := f.Lookup(fn); !judged || !f.runsSuppliedCode(call, v) || !slices.ContainsFunc(slices.Collect(maps.Keys(all)), f.suppliesCallersCode) {
		return false
	}
	into := originSet{}
	for _, a := range callOperands(call) {
		if f.refersOn(f.Info.TypeOf(a)) {
			into.addAll(f.of(a))
		}
	}
	f.addResults(into)
	f.deleteCallers(into)
	return f.store(into, all)
}

// suppliesCallersCode reports whether o is what a parameter holds that can
// carry code that the function's caller supplied.
func (f *flows) suppliesCallersCode(o origin) bool {
	return fromVariable(o) && f.suppliesCode(o.Var.Type())
}

// runsCallersCode reports whether what call runs is code that the function's
// caller supplied, as it passed it: a func value, or a method of an
// interface value or of a value of a type parameter.
func (f *flows) runsCallersCode(call *ast.CallExpr) bool {
	if calleeOf(f.Info, call) == nil {
		return f.isAsPassed(call.Fun)
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	selection, ok := f.Info.Selections[sel]
	if !ok || selection.Kind() != types.MethodVal || !isDynamicSelection(selection) || !f.isAsPassed(sel.X) {
		return false
	}
	return isDynamicReceiver(selection.Recv()) || !selection.Indirect()
}

// deleteCallers deletes from into the storage that was there before the
// function was called. Whether a function is proven is asked only of calls
// whose arguments' code changes nothing that code outside the call could
// tell, so the caller's code can store things in what the function built,
// but not there.
func (f *flows) deleteCallers(into originSet) {
	maps.DeleteFunc(into, func(o origin, _ struct{}) bool {
		switch o.Kind {
		case originGlobal:
			return true
		case originParam:
			_, isLiteralParam := f.Literals[o.Var]
			return !isLiteralParam
		case originLiteral, originFunc, originFresh, originLocal, originUnknown, originCopy, originTyped, originUntold, originGiven:
			return false
		}
		return false
	})
}

// changedBy lists the operands of call in which the callee can store what
// the call passes: those bound to a parameter that its verdict says it can
// change; or each of them, with the func value that call calls, where it
// calls one, which can hold storage too, where the callee has no verdict, or
// runs code that the check can't read, or that the call supplies, other than
// the function's caller's, and that can change what it is passed. Where it
// runs only the caller's code, [flows.linkBuilt] links what that can store.
func (f *flows) changedBy(call *ast.CallExpr) []ast.Expr {
	callee := calleeOf(f.Info, call)
	if callee == nil {
		return append(callOperands(call), call.Fun)
	}
	fn, ok := callee.(*types.Func)
	if !ok || isDynamicMethod(f.Info, call) {
		return callOperands(call)
	}
	v, ok := f.Lookup(fn)
	if !ok || hasForeignCode(v) {
		return callOperands(call)
	}
	recv, args := receiverOf(f.Info, call)
	operands := operandsOf(f.Info, fn.Signature(), recv, args)
	if f.runsSuppliedCode(call, v) && !f.runsOnlyCallersCode(call, fn, v, operands) && f.suppliedChanges(call, callOperands(call), nil) {
		return callOperands(call)
	}
	var changed []ast.Expr
	for _, param := range changedParameters(v) {
		changed = append(changed, operands[param]...)
	}
	return changed
}

// runsOnlyCallersCode reports whether the only code that call supplies to fn,
// the declared function it calls, whose verdict is v, and that fn runs is
// code that the function's caller supplied, as it passed it. That code can
// run what else it is passed, such as the methods of an error that a
// package-level variable holds, but the caller answers for all it does, as
// where the function calls it itself: see [flows.runsCallersCode].
// operands maps fn's parameters to what call passes them.
func (f *flows) runsOnlyCallersCode(call *ast.CallExpr, fn *types.Func, v Verdict, operands map[string][]ast.Expr) bool {
	for _, argument := range typeArguments(f.Info, unwrapFun(call.Fun), fn) {
		if argument.Constraint.NumMethods() > 0 {
			return false
		}
	}
	for _, param := range v.CodeRunningParameters {
		for _, e := range operands[param] {
			if !f.isCallersCode(e) {
				return false
			}
		}
	}
	return true
}

// isCallersCode reports whether the code that e supplies is what the
// function's caller passed: whether e is a parameter, as it was passed, of
// a type that leaves that code to the caller, so an interface, a func or a
// type parameter. The program fixes the methods of any other type.
func (f *flows) isCallersCode(e ast.Expr) bool {
	t := f.Info.TypeOf(e)
	if t == nil || !f.isAsPassed(e) {
		return false
	}
	_, isFunc := types.Unalias(t).Underlying().(*types.Signature)
	return isFunc || isDynamicReceiver(t)
}

// runsSuppliedCode reports whether call, of a function whose verdict is v,
// runs code that it passes, other than an unordered argument's, which only
// gives what that argument's own call was passed.
func (f *flows) runsSuppliedCode(call *ast.CallExpr, v Verdict) bool {
	if len(v.CodeRunningParameters) == 0 {
		return false
	}
	unordered := f.Claims.unorderedArguments(call)
	return slices.ContainsFunc(v.CodeRunningParameters, func(param string) bool { return unordered[param] == nil })
}

// changedParameters lists, in order and each once, the parameters that v
// says its function can change.
func changedParameters(v Verdict) []string {
	var params []string
	for _, failure := range v.Failures {
		if failure.Aspect == AspectArgumentChanging {
			params = append(params, failure.Parameter)
		}
	}
	slices.Sort(params)
	return slices.Compact(params)
}

// givesOnlyLiterals reports whether call calls a func value that can only be
// a function literal of the function's, as the sets stand. The flows trace
// what one does with its parameters, so it changes nothing more.
func (f *flows) givesOnlyLiterals(call *ast.CallExpr) bool {
	if calleeOf(f.Info, call) != nil {
		return false
	}
	origins := f.of(call.Fun)
	for o := range origins {
		if o.Kind != originLiteral {
			return false
		}
	}
	return len(origins) > 0
}

func hasForeignCode(v Verdict) bool {
	return slices.ContainsFunc(v.Failures, func(failure Failure) bool { return failure.Aspect == AspectForeignCode })
}

// receiverOf gives the value a call of a declared function passes as its
// receiver, nil for a function, and the arguments it passes as its
// parameters.
func receiverOf(info *types.Info, call *ast.CallExpr) (ast.Expr, []ast.Expr) {
	sel, ok := unwrapFun(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil, call.Args
	}
	selection, ok := info.Selections[sel]
	if !ok {
		return nil, call.Args
	}
	switch selection.Kind() {
	case types.MethodVal:
		return sel.X, call.Args
	case types.MethodExpr:
		if len(call.Args) > 0 {
			return call.Args[0], call.Args[1:]
		}
	case types.FieldVal:
	}
	return nil, call.Args
}

// settling is whether flows have been taken to a fixed point.
type settling int

const (
	// settledNever is that they haven't yet.
	settledNever settling = iota
	// settledOnce is that they have, with the verdicts as they then stood.
	settledOnce
)
