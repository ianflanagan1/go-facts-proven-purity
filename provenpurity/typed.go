package provenpurity

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"

	"github.com/ianflanagan1/code-rulebook/gocatalog"
)

// Where code runs a method through an interface, which method it runs turns
// on the type of the value there. The flows carry the type of each value
// the code has from where it has it as that type, whether it built the value,
// left a variable at its zero value or wrote a constant, to wherever the
// value goes.

// addType adds to set, what the value e gives can be or reach, its type,
// where that has methods, or holds or is a type that does or that a type
// parameter stands for.
func (f *flows) addType(set originSet, e ast.Expr) {
	if tv, ok := f.Info.Types[e]; ok && (tv.IsType() || tv.IsNil()) {
		return
	}
	if t := f.Info.TypeOf(e); t != nil && !isPlainInterface(t) && f.hasMethods(t) {
		set.add(typedOrigin(t))
	}
}

// narrowResults leaves in set, what src gives a variable of type t, the types
// of only those of several results that can be the one the code assigns it:
// those that Go lets it assign there.
func (f *flows) narrowResults(set originSet, t types.Type, src ast.Expr) {
	results, ok := f.Info.TypeOf(src).(*types.Tuple)
	if !ok || !set.has(typedOrigin(results)) {
		return
	}
	delete(set, typedOrigin(results))
	for result := range results.Variables() {
		if given := result.Type(); types.AssignableTo(given, t) && !isPlainInterface(given) && f.hasMethods(given) {
			set.add(typedOrigin(given))
		}
	}
}

// passing is what call passes as a, one of its operands: what a gives, as
// the type that the parameter of a declared function that takes it has.
// Where such a function puts it in an interface, its own verdict, or a value
// of a type the check can't tell that the call gives or stores, covers that.
func (f *flows) passing(call *ast.CallExpr, a ast.Expr) originSet {
	fn, ok := calleeOf(f.Info, call).(*types.Func)
	if !ok || isDynamicMethod(f.Info, call) {
		return f.of(a)
	}
	recv, args := receiverOf(f.Info, call)
	if _, several := severalResults(f.Info, call.Args); several {
		return f.of(a)
	}
	if a == recv {
		return f.within(a)
	}
	params := fn.Signature().Params()
	i := slices.Index(args, a)
	if i < 0 || params.Len() == 0 {
		return f.of(a)
	}
	t := params.At(min(i, params.Len()-1)).Type()
	if spread, isSlice := t.(*types.Slice); isSlice && fn.Signature().Variadic() && i >= params.Len()-1 && !call.Ellipsis.IsValid() {
		t = spread.Elem()
	}
	return f.into(t, a)
}

// placeType is the type of the place that s stores in, nil where the code
// doesn't say.
func (f *flows) placeType(s storeEdge) types.Type {
	t := f.Info.TypeOf(s.Dst)
	if s.Into == storePlace || t == nil {
		return t
	}
	switch u := coreType(t).(type) {
	case *types.Slice:
		return u.Elem()
	case *types.Chan:
		return u.Elem()
	default:
		return nil
	}
}

// elementType is the type of the place that the composite literal x puts
// its element i in, other than a field that it names, nil where the code
// doesn't say.
func (f *flows) elementType(x *ast.CompositeLit, i int) types.Type {
	switch u := coreType(f.Info.TypeOf(x)).(type) {
	case *types.Struct:
		if i < u.NumFields() {
			return u.Field(i).Type()
		}
		return nil
	case *types.Slice:
		return u.Elem()
	case *types.Array:
		return u.Elem()
	case *types.Map:
		return u.Elem()
	default:
		return nil
	}
}

// refersOn is the function of that name, found once for each type.
func (f *flows) refersOn(t types.Type) bool {
	refers, ok := f.Refers[t]
	if !ok {
		refers = refersOn(t)
		f.Refers[t] = refers
	}
	return refers
}

// deleteTypes deletes from set what says only what type a value is.
func deleteTypes(set originSet) {
	maps.DeleteFunc(set, func(o origin, _ struct{}) bool { return o.Kind == originTyped || o.Kind == originUntold })
}

// addUntold adds to set, what call gives, a value of a type the check can't
// tell, where what call gives can carry one that its callee built: fn, or
// one that the code doesn't name where that is nil.
func (f *flows) addUntold(set originSet, call *ast.CallExpr, fn *types.Func) {
	if f.suppliesCode(f.Info.TypeOf(call)) {
		set.add(untoldOrigin(fn))
	}
}

// builtInto is the storage in which code that call runs can store a value it
// built, of a type the check can't tell: what each operand that the callee
// changes reaches, and what every operand does where code that the operands
// supply can change what it is passed. What such code stores in the storage
// of a parameter of the function, whoever calls the function answers for.
func (f *flows) builtInto(call *ast.CallExpr) originSet {
	into := originSet{}
	for _, a := range f.fillable(call) {
		if f.suppliesCode(f.Info.TypeOf(a)) {
			into.addAll(f.of(a))
		}
	}
	f.addResults(into)
	f.deleteCallers(into)
	maps.DeleteFunc(into, func(o origin, _ struct{}) bool { return !isStorage(o) })
	return into
}

// fillable lists the operands of call that reach the storage builtInto
// gives.
func (f *flows) fillable(call *ast.CallExpr) []ast.Expr {
	operands := callOperands(call)
	fn, isFunc := calleeOf(f.Info, call).(*types.Func)
	if !isFunc {
		if f.suppliedChanges(call, append(operands, call.Fun), nil) {
			return append(operands, call.Fun)
		}
		return nil
	}
	if isDynamicMethod(f.Info, call) {
		if f.suppliedChanges(call, operands, fn) {
			return operands
		}
		return nil
	}
	v, ok := f.Lookup(fn)
	if !ok || hasForeignCode(v) || f.runsSuppliedCode(call, v) && f.suppliedChanges(call, operands, nil) {
		return operands
	}
	recv, args := receiverOf(f.Info, call)
	byParam := operandsOf(f.Info, fn.Signature(), recv, args)
	var changed []ast.Expr
	for _, param := range changedParameters(v) {
		changed = append(changed, byParam[param]...)
	}
	return changed
}

// suppliedChanges reports whether any of the code that operands of call supply, other
// than what the function's caller supplied, can change what it is passed:
// only method of it, where it isn't nil. What a function literal does the
// flows trace.
func (f *flows) suppliedChanges(call *ast.CallExpr, operands []ast.Expr, method *types.Func) bool {
	runsGiven := f.runsGivenCode(call)
	for _, a := range operands {
		supplied := f.passing(call, a)
		f.addResults(supplied)
		for o := range supplied {
			if f.changesPassed(o, method) || runsGiven && f.givesMade(o, method) {
				return true
			}
		}
	}
	return false
}

// changesPassed is suppliedChanges of what o supplies.
func (f *flows) changesPassed(o origin, method *types.Func) bool {
	switch o.Kind {
	case originFunc:
		return f.changesAny(o.Func)
	case originTyped:
		return f.methodsChange(o.Type, method)
	case originUntold:
		return o.Func == nil || f.givesCode(o.Func)
	case originGlobal, originUnknown:
		return true
	case originLiteral, originFresh, originParam, originCopy, originLocal, originGiven:
		return false
	}
	return true
}

// methodsChange reports whether a method of a type that t writes, only one
// for method where it isn't nil, can change what it is passed.
func (f *flows) methodsChange(t types.Type, method *types.Func) bool {
	code := supplied{In: codeInWhole, Method: method, Receiver: receiverAnyValue}
	return slices.ContainsFunc(f.ownMethods(t), func(fn *types.Func) bool { return code.calls(fn) && f.changesAny(fn) })
}

// ownMethods lists the methods of each type that t is or reaches, other than
// those of an interface.
func (f *flows) ownMethods(t types.Type) []*types.Func {
	if known, ok := f.Own[t]; ok {
		return known
	}
	var methods []*types.Func
	reached := typesReached(t)
	for _, named := range slices.Concat(reached.Concrete, reached.Held) {
		for selection := range types.NewMethodSet(types.NewPointer(named)).Methods() {
			if fn, isFunc := selection.Obj().(*types.Func); isFunc && !isInterfaceMethod(fn) {
				methods = append(methods, fn.Origin())
			}
		}
	}
	f.Own[t] = methods
	return methods
}

// changesAny reports whether fn can change any of what it is passed.
func (f *flows) changesAny(fn *types.Func) bool {
	v, ok := f.Lookup(fn)
	return !ok || hasForeignCode(v) || len(changedParameters(v)) > 0
}

// addInstance adds to set, what x, which names fn, gives, code the check
// can't tell, where x gives an instance of a generic function, or a method
// of a generic type's, whose type arguments supply methods that their
// constraints name: nothing says what it runs them with.
func (f *flows) addInstance(set originSet, x ast.Expr, fn *types.Func) {
	for _, argument := range typeArguments(f.Info, x, fn) {
		if !isDynamicReceiver(argument.Type) && argument.Constraint.NumMethods() > 0 {
			set.add(untoldOrigin(nil))
		}
	}
}

// suppliesCode reports whether a value of t can carry code that t doesn't
// write, as maySupplyCode does.
func (f *flows) suppliesCode(t types.Type) bool {
	if t == nil {
		return true
	}
	may, ok := f.Supplies[t]
	if !ok {
		may = maySupplyCode(t)
		f.Supplies[t] = may
	}
	return may
}

// runsTypeArguments takes in, for a call c of fn, a generic function or a
// method of a generic type, the methods of each type argument that its
// constraint names, run with any of operands: the callee can call them on a
// value it makes, such as a zero value, that the call doesn't pass. Where
// such a method runs code of the value it is called on, it can call any
// method of what that holds. Any method can run too where hidesArgument
// reports that nothing the call passes shows the type.
func (j *judge) runsTypeArguments(fn *types.Func, c *ast.CallExpr, byParam map[string][]ast.Expr) {
	operands := allOperands(byParam)
	for _, argument := range typeArguments(j.Pass.TypesInfo, unwrapFun(c.Fun), fn) {
		named := j.concrete(argument.Type)
		runsAny := j.hidesArgument(fn, argument, byParam) || j.hidesGiven(fn, argument, byParam)
		for method := range argument.Constraint.Methods() {
			group := j.methodsOfAll(named, supplied{In: codeInWhole, Method: method, Receiver: receiverAnyValue})
			j.runs(group, c.Lparen, nil, operands, boundToEvery)
			runsAny = runsAny || slices.ContainsFunc(group.Funcs, j.runsReceiver)
		}
		if runsAny {
			j.runs(j.methodsOfAll(named, anywhere(codeInWhole)), c.Lparen, nil, operands, boundToEvery)
			j.runsUnnamedOf(argument.Type, c.Lparen, operands)
		}
	}
}

// runsReceiver reports whether method can run code that the value it is
// called on supplies.
func (j *judge) runsReceiver(method *types.Func) bool {
	v, ok := j.Lookup(method)
	return !ok || slices.Contains(v.CodeRunningParameters, gocatalog.Receiver)
}

// hidesArgument reports whether fn runs code that one of its parameters
// supplies, whose declared type gives values of the type parameter that
// argument is for, where what a call passes for it, byParam, has a type that
// doesn't give values of argument: nil, nothing for a variadic parameter, or
// a value for an interface. A verdict on fn leaves the methods of such values
// to the type of what the call passes.
func (j *judge) hidesArgument(fn *types.Func, argument typeArgument, byParam map[string][]ast.Expr) bool {
	v, ok := j.Lookup(fn)
	if !ok {
		return false
	}
	for name, declared := range declaredParams(fn.Origin().Signature()) {
		if !slices.Contains(v.CodeRunningParameters, name) || !givesType(declared, argument.Param) {
			continue
		}
		passed := byParam[name]
		if len(passed) == 0 || slices.ContainsFunc(passed, func(e ast.Expr) bool { return !givesType(j.Pass.TypesInfo.TypeOf(e), argument.Type) }) {
			return true
		}
	}
	return false
}

// declaredParams maps each parameter of sig, its receiver among them, named
// as the catalog names them, to its declared type.
func declaredParams(sig *types.Signature) map[string]types.Type {
	declared := map[string]types.Type{}
	if recv := sig.Recv(); recv != nil {
		declared[gocatalog.Receiver] = recv.Type()
	}
	for i := range sig.Params().Len() {
		declared[gocatalog.ParameterName(sig, i)] = sig.Params().At(i).Type()
	}
	return declared
}

// typeArgument is a type that code gives for a type parameter, Param, as the
// function or method declares it, and what its constraint asks of it.
type typeArgument struct {
	Param      *types.TypeParam
	Type       types.Type
	Constraint *types.Interface
}

// typeArguments lists the type arguments that fn has where x, a name or a
// selector, names it: those of the instance that x makes, and those of the
// type that fn is a method of. The methods of one that is an interface or a
// type parameter, the values it holds, or the function's caller, supply.
func typeArguments(info *types.Info, x ast.Expr, fn *types.Func) []typeArgument {
	var arguments []typeArgument
	id := identOf(x)
	if sel, ok := x.(*ast.SelectorExpr); ok {
		id = sel.Sel
		if selection, isSelection := info.Selections[sel]; isSelection {
			if method, isMethod := selection.Obj().(*types.Func); isMethod {
				arguments = append(arguments, receiverArguments(method)...)
			}
		}
	}
	if id == nil {
		return arguments
	}
	if inst, ok := info.Instances[id]; ok {
		arguments = append(arguments, argumentsFor(fn.Origin().Signature().TypeParams(), inst.TypeArgs)...)
	}
	return arguments
}

// receiverArguments lists the type arguments of the type that method is a
// method of.
func receiverArguments(method *types.Func) []typeArgument {
	recv := method.Signature().Recv()
	if recv == nil {
		return nil
	}
	t := types.Unalias(recv.Type())
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	named, ok := t.(*types.Named)
	if !ok {
		return nil
	}
	// The method can name the type parameters otherwise than the type does.
	return argumentsFor(method.Origin().Signature().RecvTypeParams(), named.TypeArgs())
}

func argumentsFor(params *types.TypeParamList, args *types.TypeList) []typeArgument {
	var arguments []typeArgument
	for i := range min(params.Len(), args.Len()) {
		constraint, ok := params.At(i).Constraint().Underlying().(*types.Interface)
		if ok {
			arguments = append(arguments, typeArgument{Param: params.At(i), Type: args.At(i), Constraint: constraint})
		}
	}
	return arguments
}

// runsTyped takes in, as code run on e, the methods that each value that the
// code has as a type among origins can run through one of dynamic, as
// convertibleThrough lists them, or through a func value bound to it.
func (j *judge) runsTyped(origins []origin, dynamic []types.Type, code supplied, pos token.Pos, e ast.Expr, operands []ast.Expr) {
	through := dynamic
	if slices.ContainsFunc(origins, isMethod) {
		// A func value bound to a value can hold one of any type.
		through = append(slices.Clone(dynamic), types.NewInterfaceType(nil, nil))
	}
	for _, o := range origins {
		if o.Kind != originTyped {
			continue
		}
		for _, named := range puttableTypes(o.Type) {
			if slices.ContainsFunc(through, func(d types.Type) bool { return j.Types.mayHold(d, named) }) {
				j.runsMethods(j.runOf(named, code), code, pos, e, operands)
			}
		}
	}
}

// runOf lists the types whose methods code can run on a value of named in an
// interface: a call of one method runs the one that the value's own type
// has, and any other code can run those of every type that it reaches too.
func (j *judge) runOf(named *types.Named, code supplied) []*types.Named {
	if code.Method != nil {
		return []*types.Named{named}
	}
	return j.concrete(named)
}

// puttableTypes lists the named types that the code can put in an interface
// from a value of t, without selecting a field of a named type: t, what it
// points to, its elements, which a range gives, the several results that it
// is the types of, and the fields of a struct with no name, whose methods it
// can have.
func puttableTypes(t types.Type) []*types.Named {
	var held []*types.Named
	for _, given := range puttable(t) {
		if named, ok := given.(*types.Named); ok {
			held = append(held, named)
		}
	}
	return held
}

// puttable lists every type that puttableTypes considers, other than an
// interface.
func puttable(t types.Type) []types.Type {
	var given []types.Type
	seen := keySet[types.Type]{}
	for waiting := []types.Type{t}; len(waiting) > 0; {
		next := types.Unalias(waiting[0])
		waiting = waiting[1:]
		if seen.has(next) || isPlainInterface(next) {
			continue
		}
		seen.add(next)
		given = append(given, next)
		waiting = append(waiting, givenTypes(next)...)
	}
	return given
}

// givenTypes lists the types of what a value of t gives without selecting a
// field of a named type.
func givenTypes(t types.Type) []types.Type {
	switch u := t.Underlying().(type) {
	case *types.Pointer:
		return []types.Type{u.Elem()}
	case *types.Slice:
		return []types.Type{u.Elem()}
	case *types.Array:
		return []types.Type{u.Elem()}
	case *types.Chan:
		return []types.Type{u.Elem()}
	case *types.Map:
		return []types.Type{u.Key(), u.Elem()}
	case *types.Tuple:
		var results []types.Type
		for v := range u.Variables() {
			results = append(results, v.Type())
		}
		return results
	case *types.Struct:
		if _, isNamed := t.(*types.Named); isNamed {
			return nil
		}
		return partTypes(u)
	default:
		return nil
	}
}

// isMethod reports whether o is the func value of a method.
func isMethod(o origin) bool {
	return o.Kind == originFunc && o.Func.Signature().Recv() != nil
}

// addDynamic adds to set, what a value that method, an interface's, is
// selected on can be or reach, the method that each type there has for it.
func (f *flows) addDynamic(set originSet, method types.Object) {
	for o := range maps.Clone(set) {
		if o.Kind != originTyped {
			continue
		}
		for _, fn := range f.ownMethods(o.Type) {
			if fn.Id() == method.Id() {
				set.add(funcOrigin(fn))
			}
		}
	}
}
