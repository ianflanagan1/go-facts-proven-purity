package provenpurity

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// Where a function runs code of what a func value or a method that its
// caller supplied gives back, as f().(Setter).Set(t) does, that code is its
// caller's too. So a verdict names each parameter that the function does so
// through, and a caller that passes code to one answers for the methods of
// what that code gives, as it does for those of a value it passes.

// suppliesGiven records that the function runs code of what code that v's
// value supplies gives back.
func (j *judge) suppliesGiven(v *types.Var) {
	if name, ok := j.Params[v]; ok {
		j.ResultRunning[name] = true
	}
}

// mayRunGiven records that code the check can't read takes each of operands,
// so can run code of what code that they supply gives back.
func (j *judge) mayRunGiven(operands []ast.Expr) {
	for _, e := range operands {
		for _, o := range j.Flows.origins(e) {
			if fromVariable(o) {
				j.suppliesGiven(o.Var)
			}
		}
	}
}

// runsGivenOfEach is runsGiven of each of operands, with any of them.
func (j *judge) runsGivenOfEach(operands []ast.Expr, pos token.Pos, what string, in codeIn) {
	for _, op := range operands {
		j.runsGiven(op, pos, what, in, operands)
	}
}

// runsGiven judges a call-site that runs code of what code that e supplies
// gives back, with any of operands. in is where in the value the code that
// gives it can be.
func (j *judge) runsGiven(e ast.Expr, pos token.Pos, what string, in codeIn, operands []ast.Expr) {
	all := distinct(append([]ast.Expr{e}, operands...))
	if !j.firstRun("given|"+in.key(), pos, e, all) {
		return
	}
	run := givenRun{In: in, Through: e, Pos: pos, What: what + ", and code of what that gives", Operands: all, Seen: map[*ast.FuncLit]bool{}}
	j.runsGivenFrom(j.Flows.origins(e), j.Pass.TypesInfo.TypeOf(e), run)
}

// givenRun is a call-site that runs code of what other code gives back.
type givenRun struct {
	// In is where in the value the code that gives it can be. Of a value
	// whose own methods the code there can call only by name, they are that
	// code's own.
	In       codeIn
	Through  ast.Expr
	Pos      token.Pos
	What     string
	Operands []ast.Expr
	// Seen holds each function literal whose results have been judged.
	Seen map[*ast.FuncLit]bool
}

// runsGivenFrom is runsGiven where what supplies the code comes from
// origins, and holder is the type of the value that holds it. What a
// package-level variable, an untraced value or a value that a callee built
// supplies, runsCode judges whatever it gives back.
func (j *judge) runsGivenFrom(origins []origin, holder types.Type, run givenRun) {
	gives := run.In == codeInWhole && j.methodGives(j.concrete(holder))
	through := j.convertibleThrough(origins, j.Types.reached(holder), anywhere(codeInWhole))
	for _, o := range origins {
		switch o.Kind {
		case originParam, originCopy:
			j.suppliesGiven(o.Var)
			gives = gives || j.methodGives(j.Types.heldBySome(through, j.concrete(o.Var.Type())))
		case originLocal:
			gives = gives || j.methodGives(j.Types.heldBySome(through, j.concrete(o.Var.Type())))
		case originTyped:
			gives = gives || j.methodGives(j.Types.heldBySome(through, puttableTypes(o.Type)))
		case originFunc:
			gives = gives || j.givesCode(o.Func)
		case originLiteral:
			j.runsGivenByLiteral(o.Lit, run)
		case originGlobal, originFresh, originUnknown, originUntold, originGiven:
		}
	}
	if gives {
		j.mayChangeAll(run.Operands, run.What, run.Pos)
	}
}

// runsGivenByLiteral is runsGiven of what a call of lit gives, which the
// flows trace.
func (j *judge) runsGivenByLiteral(lit *ast.FuncLit, run givenRun) {
	if run.Seen[lit] {
		return
	}
	run.Seen[lit] = true
	sig, ok := j.Pass.TypesInfo.TypeOf(lit).(*types.Signature)
	if !ok || !j.Flows.givesCodeIn(sig) {
		return
	}
	given := slices.DeleteFunc(sortedOrigins(j.Flows.result(lit)), func(o origin) bool {
		return (o.Kind == originUntold || o.Kind == originGlobal) && !j.isActingCode(o)
	})
	j.runsCodeFrom(given, sig.Results(), run.Through, run.Pos, run.What, runsWithAnyOperand, anywhere(codeInParts), run.Operands)
	j.runsGivenFrom(given, sig.Results(), run)
}

// heldBySome lists those of named that one of dynamic, as convertibleThrough
// lists them, can hold.
func (c *typeCache) heldBySome(dynamic []types.Type, named []*types.Named) []*types.Named {
	return slices.DeleteFunc(slices.Clone(named), func(n *types.Named) bool {
		return !slices.ContainsFunc(dynamic, func(d types.Type) bool { return c.mayHold(d, n) })
	})
}

// methodGives reports whether a method of a type that each of named is or
// reaches, which code that runs on a value of it can call, gives a value
// that can carry code the check can't tell.
func (j *judge) methodGives(named []*types.Named) bool {
	return slices.ContainsFunc(named, func(n *types.Named) bool {
		return slices.ContainsFunc(j.methodsOfAll(j.concrete(n), anywhere(codeInWhole)).Funcs, j.givesCode)
	})
}

// givesCode is [flows.givesCode], for what the code at a call-site can run.
func (j *judge) givesCode(fn *types.Func) bool {
	j.Reached[fn.Origin()] = true
	return j.Flows.givesCode(fn)
}

// runsGivenCode reports whether what call runs can run code of what code that
// the call passes gives back. Where it runs only code that the function's
// caller supplied, the caller answers for that.
func (f *flows) runsGivenCode(call *ast.CallExpr) bool {
	fn, ok := calleeOf(f.Info, call).(*types.Func)
	if !ok || isDynamicMethod(f.Info, call) {
		return !f.runsCallersCode(call)
	}
	v, ok := f.Lookup(fn)
	return !ok || len(v.ResultRunningParameters) > 0
}

// givesMade reports whether code that o supplies, only method of it where
// that isn't nil, gives code that the check can't tell, which can change
// what it is passed.
func (f *flows) givesMade(o origin, method *types.Func) bool {
	switch o.Kind {
	case originFunc:
		return f.givesCode(o.Func)
	case originTyped:
		code := supplied{In: codeInWhole, Method: method, AsPassed: false}
		return slices.ContainsFunc(f.ownMethods(o.Type), func(fn *types.Func) bool { return code.calls(fn) && f.givesCode(fn) })
	case originParam, originGlobal, originLiteral, originFresh, originLocal, originUnknown, originCopy, originUntold, originGiven:
		return false
	}
	return true
}

// givesCode reports whether what fn gives can carry code that its result
// types don't write, that it wasn't passed and that can do something to what
// it is passed. What it was passed, the value
// it is bound to or a call-site's operands, is judged there.
func (f *flows) givesCode(fn *types.Func) bool {
	if !f.givesCodeIn(fn.Signature()) {
		return false
	}
	v, ok := f.Lookup(fn)
	return !ok || v.GivesActingCode
}

// givesCodeIn reports whether a result of sig can carry code that its type
// doesn't write.
func (f *flows) givesCodeIn(sig *types.Signature) bool {
	return slices.ContainsFunc(slices.Collect(sig.Results().Variables()), func(result *types.Var) bool { return f.suppliesCode(result.Type()) })
}

// gives records whether what decl, the function judged, whose signature is
// sig, returns can carry code that the function wasn't passed and that can
// do something to what it is passed.
func (j *judge) gives(sig *types.Signature, decl *ast.FuncDecl) {
	if !j.Flows.givesCodeIn(sig) {
		return
	}
	results := sig.Results()
	for i, name := range fieldNames(decl.Type.Results) {
		j.givesAs(results.At(i).Type(), name)
	}
	for _, ret := range returnsIn(decl.Body) {
		j.givesEach(ret.Results, results)
	}
}

// givesEach is gives of values, what a return statement lists: one for each
// of results, or a call that gives them all.
func (j *judge) givesEach(values []ast.Expr, results *types.Tuple) {
	for i, e := range values {
		if len(values) == results.Len() {
			j.givesAs(results.At(i).Type(), e)
		} else {
			j.givesAll(results, e)
		}
	}
}

// givesAs is gives of e, which the function returns as a t. What has that
// very type the result type shows.
func (j *judge) givesAs(t types.Type, e ast.Expr) {
	if j.Flows.suppliesCode(t) {
		j.givesFrom(j.Flows.into(t, e), t)
	}
}

// givesAll is gives of e, a call that gives a value for each of results.
func (j *judge) givesAll(results *types.Tuple, e ast.Expr) {
	given, ok := j.Pass.TypesInfo.TypeOf(e).(*types.Tuple)
	if !ok {
		j.GivesActingCode = true
		return
	}
	j.givesFrom(j.Flows.within(e), given)
	for i := range results.Len() {
		t := given.At(i).Type()
		if isPlainInterface(results.At(i).Type()) && !isPlainInterface(t) {
			j.givesFrom(originSet{typedOrigin(t): true}, results.At(i).Type())
		}
	}
}

// givesFrom is gives of a value from given, which the function returns as a t.
func (j *judge) givesFrom(given originSet, t types.Type) {
	for _, o := range sortedOrigins(given) {
		isShown := o.Kind == originTyped && !isPlainInterface(t) && types.Identical(o.Type, t)
		j.GivesActingCode = j.GivesActingCode || !isShown && j.isActingCode(o)
	}
}

// isActingCode reports whether o supplies code, other than what the function
// was passed supplies, that can do something to what it is passed. A value
// that the function built or a variable of its own supplies only what its
// type writes, which another origin gives.
func (j *judge) isActingCode(o origin) bool {
	switch o.Kind {
	case originParam, originCopy, originGiven:
		_, isOwn := j.Params[o.Var]
		return !isOwn
	case originFresh, originLocal:
		return false
	case originTyped:
		return len(j.Types.typeParams(o.Type)) > 0 ||
			slices.ContainsFunc(j.methodsOfAll(j.concrete(o.Type), anywhere(codeInWhole)).Funcs, j.acts)
	case originFunc:
		return j.acts(o.Func)
	case originUntold:
		return o.Func == nil || j.givesCode(o.Func)
	case originGlobal:
		return !j.isQuiet(o.Var)
	case originLiteral, originUnknown:
		return true
	}
	return true
}

// acts reports whether a call of fn can do something to what it is passed:
// change it, keep it, read its identity or run its code, or give code that
// can. What a method does to the identity and the code of the value it is
// called on, whoever built that value answers for.
func (j *judge) acts(fn *types.Func) bool {
	j.Reached[fn.Origin()] = true
	v, ok := j.Lookup(fn)
	return !ok || keeps(v) || slices.ContainsFunc(v.CodeRunningParameters, isArgument) || j.givesCode(fn) ||
		slices.ContainsFunc(v.Failures, func(f Failure) bool { return f.Aspect == AspectIdentityReading && isArgument(f.Parameter) })
}

// hidesGiven reports whether fn can put a value of the type parameter that
// argument is for in an interface, where code that one of its parameters
// supplies gives it the value: what the call passes, byParam, then shows the
// type only as a result.
func (j *judge) hidesGiven(fn *types.Func, argument typeArgument, byParam map[string][]ast.Expr) bool {
	v, ok := j.Lookup(fn)
	if !ok || !slices.Contains(v.ConvertedTypeParameters, argument.Param.Obj().Name()) {
		return false
	}
	for name, declared := range declaredParams(fn.Origin().Signature()) {
		if slices.Contains(v.ResultRunningParameters, name) && givesType(declared, argument.Param) && len(byParam[name]) > 0 {
			return true
		}
	}
	return false
}

// giving sets in verdict, what the catalog's entry for fn says, what an entry
// doesn't: which of the code-running parameters fn runs code of what their
// code gives back through, and whether what fn gives can carry acting code.
// Its body shows both. Without one to read, they stay as verdictOf has them,
// true of everything. For fmt, its bodies don't let the analyzer see what
// is so: the methods that fmt runs on a value give it text, or an error that
// it returns and runs nothing of, and what fmt.Errorf gives has only an Error
// and an Unwrap method, which take nothing and give text or the errors that
// the call was passed.
func (packageJudge *packageJudge) giving(verdict *Verdict, fn *types.Func) {
	read, ok := packageJudge.read(fn)
	if !ok {
		return
	}
	verdict.GivesActingCode = read.GivesActingCode
	verdict.ResultRunningParameters = slices.DeleteFunc(verdict.ResultRunningParameters, func(param string) bool {
		return !slices.Contains(read.ResultRunningParameters, param)
	})
	verdict.ShallowChangedParameters = slices.DeleteFunc(changedParameters(*verdict), func(param string) bool {
		return !slices.Contains(read.ShallowChangedParameters, param)
	})
	verdict.ArgumentFilledParameters = slices.DeleteFunc(slices.Clone(verdict.ShallowChangedParameters), func(param string) bool {
		return !slices.Contains(read.ArgumentFilledParameters, param)
	})
	if fn.Pkg().Path() != "fmt" {
		return
	}
	verdict.ResultRunningParameters = nil
	verdict.GivesActingCode = verdict.GivesActingCode && fn.Name() != "Errorf"
}
