package provenpurity

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/ianflanagan1/code-rulebook/gocatalog"
)

// dynamicFact lists the name of each unexported method of an interface that
// a package's code calls or takes as a value. Only code of a package can
// call its unexported methods, and it calls one without naming the type
// that declares it through one of these. Every package exports one.
type dynamicFact struct {
	Names []string
}

// AFact marks dynamicFact as a fact.
func (*dynamicFact) AFact() {}

// exportDynamicNames exports the dynamicFact of the package analyzed.
func exportDynamicNames(pass *analysis.Pass) {
	names := keySet[string]{}
	for _, obj := range pass.TypesInfo.Uses {
		if fn, ok := obj.(*types.Func); ok && !fn.Exported() && isInterfaceMethod(fn) {
			names.add(fn.Name())
		}
	}
	pass.ExportPackageFact(&dynamicFact{Names: sortedKeys(names)})
}

// isUncallable reports whether fn, a method of a value that code runs on,
// is one that no such code can call: an unexported one, which only its
// package's code can call, where that code never calls one of its name
// through an interface or a type parameter. A call that names the method by
// the type that declares it is judged where it is made. The check never
// reads the code of a package the catalog has an entry for every function
// of, whose entries say what it runs. The code being judged can call its own
// package's.
func (j *judge) isUncallable(fn *types.Func) bool {
	if fn.Exported() || fn.Pkg() == nil || fn.Pkg() == j.Pass.Pkg {
		return false
	}
	if j.Catalog.CompletePackages[fn.Pkg().Path()] {
		return true
	}
	fact := dynamicFact{Names: nil}
	return j.Pass.ImportPackageFact(fn.Pkg(), &fact) && !slices.Contains(fact.Names, fn.Name())
}

// isInternal reports whether named is a type that an internal package of
// the standard library declares, which only the standard library can name.
func isInternal(named *types.Named) bool {
	pkg := named.Obj().Pkg()
	return pkg != nil && isStandardPath(pkg.Path()) && slices.Contains(strings.Split(pkg.Path(), "/"), "internal")
}

// isHiding reports whether only the code of the package that declares field
// can read it. Reflection reads the exported fields of an embedded struct
// whose type is unexported, so an embedded field hides nothing.
func isHiding(field *types.Var) bool {
	return !field.Exported() && !field.Embedded()
}

// chargedWhereConverted reports whether the methods of named, which a value
// holds only in an unexported field, need no charge where code runs on that
// value. Code that doesn't name one of them can run it only once some code
// takes the value of named out and converts it to an interface or a type
// parameter, and for an internal type runsConvertedInternal charges whatever
// converts it with what the methods do to it. That covers nothing they do
// through their other parameters, which the code that calls them passes, so
// each must do nothing there.
func (j *judge) chargedWhereConverted(named *types.Named) bool {
	if !isInternal(named) || named.Obj().Pkg() == j.Pass.Pkg {
		return false
	}
	return !slices.ContainsFunc(j.methodsOf(named), func(fn *types.Func) bool {
		v, ok := j.Lookup(fn.Origin())
		return !ok || slices.ContainsFunc(v.CodeRunningParameters, isArgument) ||
			slices.ContainsFunc(v.Failures, func(f Failure) bool { return f.Parameter != "" && isArgument(f.Parameter) })
	})
}

// isArgument reports whether param is a parameter other than the receiver.
func isArgument(param string) bool {
	return param != gocatalog.Receiver
}

// runsConvertedInternal takes in, at each place in root, a function or a
// piece of global initialization code, that converts a value to an interface
// or a type parameter, the methods of each internal type that the value is
// or holds, as code run on it: from there on, code that doesn't name the
// type can call them. targets is as conversions.in takes it.
func (j *judge) runsConvertedInternal(root ast.Node, targets []types.Type) {
	converted, found := j.Types.Converted[root]
	if !found {
		converted = conversions{Info: j.Pass.TypesInfo, Targets: toInterfacesAndTypeParameters, Holds: func(t types.Type) bool { return len(j.internalIn(t)) > 0 }}.in(root, targets)
		j.Types.Converted[root] = converted
	}
	for _, e := range converted {
		for _, named := range j.internalIn(j.Pass.TypesInfo.TypeOf(e)) {
			j.runs(j.groupOf(j.methodsOf(named)), e.Pos(), e, []ast.Expr{e}, boundToReceiver)
		}
	}
}

// concrete lists the named types whose methods code run on a value of t can
// call on it or on what it reaches.
func (j *judge) concrete(t types.Type) []*types.Named {
	if listed, ok := j.Types.Concrete[t]; ok {
		return listed
	}
	reached := j.Types.reached(t)
	listed := slices.Clone(reached.Concrete)
	for _, named := range reached.Held {
		if !j.chargedWhereConverted(named) {
			listed = append(listed, named)
		}
	}
	j.Types.Concrete[t] = listed
	return listed
}

// internalIn lists the internal types that a value of t is or holds outside
// an unexported field.
func (j *judge) internalIn(t types.Type) []*types.Named {
	return slices.DeleteFunc(slices.Clone(j.Types.reached(t).Concrete), func(named *types.Named) bool { return !isInternal(named) })
}

// conversions finds where code can convert a value of a type that Holds
// reports to an interface.
type conversions struct {
	Info *types.Info
	// Targets is what the conversions to find are to.
	Targets conversionTargets
	Holds   func(t types.Type) bool
}

// in lists each expression in root whose value the code can convert, or
// can't be seen not to. Where root is an expression, targets lists the type
// of each variable that its value, or a part of it, is stored in.
func (c conversions) in(root ast.Node, targets []types.Type) []ast.Expr {
	var converted []ast.Expr
	ast.PreorderStack(root, nil, func(n ast.Node, stack []ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		if tv := c.Info.Types[e]; tv.IsValue() && c.Holds(tv.Type) && !c.keepsType(e, tv.Type, stack, targets) {
			converted = append(converted, e)
		}
		return true
	})
	return converted
}

// keepsType reports whether the node that e, of type t, is a part of, the
// last of stack, or where e is the root what it is stored in, can be seen
// not to convert its value to a type that code can call its methods through.
// A node that passes on e's value or a part of it is an expression judged in
// turn, and a comparison, or a lookup in a map, calls no method.
func (c conversions) keepsType(e ast.Expr, t types.Type, stack []ast.Node, targets []types.Type) bool {
	if len(stack) == 0 {
		return c.keepsIn(t, targets...)
	}
	switch parent := stack[len(stack)-1].(type) {
	case *ast.ParenExpr, *ast.StarExpr, *ast.UnaryExpr, *ast.SliceExpr, *ast.BinaryExpr,
		*ast.ExprStmt, *ast.IncDecStmt, *ast.SwitchStmt, *ast.CaseClause, *ast.GoStmt, *ast.DeferStmt:
		return true
	case *ast.SelectorExpr:
		return c.Targets == toInterfaces || !c.selectsGeneric(parent)
	case *ast.IndexExpr:
		return e == parent.X || !isStored(parent, stack) || c.keepsIn(t, keyType(c.Info.TypeOf(parent.X)))
	case *ast.AssignStmt:
		return c.assignKeeps(e, t, parent)
	case *ast.ValueSpec:
		return c.declarationKeeps(e, t, parent)
	case *ast.ReturnStmt:
		return c.returnKeeps(e, t, parent, stack)
	case *ast.SendStmt:
		return e == parent.Chan || c.keepsIn(t, elementType(c.Info.TypeOf(parent.Chan)))
	case *ast.RangeStmt:
		return e != parent.X || parent.Tok != token.ASSIGN || c.keepsRanged(parent.Key) && c.keepsRanged(parent.Value)
	case *ast.CallExpr:
		return c.argumentKeeps(e, t, parent)
	case *ast.CompositeLit:
		return c.elementKeeps(e, t, parent)
	case *ast.KeyValueExpr:
		literal, ok := stack[len(stack)-2].(*ast.CompositeLit)
		return ok && c.pairKeeps(e, t, parent, literal)
	default:
		return false
	}
}

// isStored reports whether the code assigns x, the last of stack, rather
// than reading it.
func isStored(x *ast.IndexExpr, stack []ast.Node) bool {
	assigned := ast.Expr(x)
	for _, n := range slices.Backward(stack[:len(stack)-1]) {
		switch parent := n.(type) {
		case *ast.ParenExpr:
			assigned = parent
			continue
		case *ast.AssignStmt:
			return slices.Contains(parent.Lhs, assigned)
		case *ast.RangeStmt:
			return assigned == parent.Key || assigned == parent.Value
		case *ast.IncDecStmt:
			return true
		}
		return false
	}
	return false
}

// keepsRanged reports whether dst, which a range assigns, nil for nothing,
// keeps the type of what it is assigned.
func (c conversions) keepsRanged(dst ast.Expr) bool {
	return dst == nil || c.keepsTypes(c.assignedType(dst))
}

// selectsGeneric reports whether s selects a method of an instance of a
// generic type, whose code holds what it is called on as values of its type
// parameters.
func (c conversions) selectsGeneric(s *ast.SelectorExpr) bool {
	fn, ok := c.Info.Uses[s.Sel].(*types.Func)
	return ok && fn.Origin() != fn
}

// argumentKeeps is keepsType for e, a part of call. Where conversions to
// type parameters count, only a declared function that isn't generic is seen
// to take each argument as a value of the type its parameter is declared
// with; otherwise every function is.
func (c conversions) argumentKeeps(e ast.Expr, t types.Type, call *ast.CallExpr) bool {
	made := c.Info.Types[call]
	fun := c.Info.Types[call.Fun]
	if e == call.Fun || made.Value != nil {
		return true
	}
	if fun.IsType() {
		return c.keepsTypes(fun.Type)
	}
	if c.Targets == toInterfaces {
		return c.parameterKeeps(slices.Index(call.Args, e), t, call, fun.Type)
	}
	switch callee := calleeOf(c.Info, call).(type) {
	case *types.Builtin:
	case *types.Func:
		if isInterfaceMethod(callee) || callee.Origin() != callee || callee.Signature().TypeParams().Len() > 0 {
			return false
		}
	default:
		return false
	}
	return c.parameterKeeps(slices.Index(call.Args, e), t, call, fun.Type)
}

// parameterKeeps reports whether the parameter that call, of a function of
// type fun, passes its argument at i, of type t, to keeps its type.
func (c conversions) parameterKeeps(i int, t types.Type, call *ast.CallExpr, fun types.Type) bool {
	sig, ok := coreType(fun).(*types.Signature)
	if !ok || i < 0 {
		return false
	}
	// A call f(g()) passes each of g's results to a parameter.
	passed := 1
	if results, several := t.(*types.Tuple); several {
		passed = results.Len()
	}
	targets := make([]types.Type, 0, passed)
	for at := i; at < i+passed; at++ {
		targets = append(targets, parameterType(sig, at, passingOf(call)))
	}
	return c.keepsIn(t, targets...)
}

// parameterType is the type that a function of type sig takes the argument
// at i as, nil where it takes none, in a call that passes its last argument
// as passing says.
func parameterType(sig *types.Signature, i int, passing argumentPassing) types.Type {
	last := sig.Params().Len() - 1
	switch {
	case sig.Variadic() && i >= last && passing == passesAsWritten:
		return elementType(sig.Params().At(last).Type())
	case i <= last:
		return sig.Params().At(i).Type()
	default:
		return nil
	}
}

// keepsTypes reports whether a value stored as target keeps its type there:
// whether target is known and no type that the conversions to find are to.
func (c conversions) keepsTypes(target types.Type) bool {
	if target == nil {
		return false
	}
	if _, isParam := types.Unalias(target).(*types.TypeParam); isParam {
		return c.Targets == toInterfaces
	}
	return !types.IsInterface(target)
}

// keepsIn reports whether a value of t, or each part of a tuple t, keeps
// its type where targets take it, one for each part.
func (c conversions) keepsIn(t types.Type, targets ...types.Type) bool {
	parts := []types.Type{t}
	if tuple, ok := t.(*types.Tuple); ok {
		parts = nil
		for v := range tuple.Variables() {
			parts = append(parts, v.Type())
		}
	}
	if len(parts) != len(targets) {
		return false
	}
	for i, part := range parts {
		if !c.keepsTypes(targets[i]) && c.Holds(part) {
			return false
		}
	}
	return true
}

func (c conversions) assignKeeps(e ast.Expr, t types.Type, assign *ast.AssignStmt) bool {
	if slices.Contains(assign.Lhs, e) {
		return true
	}
	targets := make([]types.Type, 0, len(assign.Lhs))
	for _, left := range assign.Lhs {
		targets = append(targets, c.assignedType(left))
	}
	return c.keepsAt(slices.Index(assign.Rhs, e), len(assign.Rhs), t, targets)
}

// assignedType is the type of what left, which the code assigns to, holds,
// and for a blank one, which holds nothing, one that converts nothing.
func (c conversions) assignedType(left ast.Expr) types.Type {
	if id, ok := left.(*ast.Ident); ok && id.Name == "_" {
		return types.Typ[types.Invalid]
	}
	return c.Info.TypeOf(left)
}

// keepsAt reports whether a value of t, the one at i of count that are
// assigned in order to targets, or the only one, with a part for each,
// keeps its type there.
func (c conversions) keepsAt(i int, count int, t types.Type, targets []types.Type) bool {
	if i < 0 {
		return false
	}
	if count == 1 {
		return c.keepsIn(t, targets...)
	}
	return i < len(targets) && c.keepsIn(t, targets[i])
}

func (c conversions) declarationKeeps(e ast.Expr, t types.Type, spec *ast.ValueSpec) bool {
	targets := make([]types.Type, 0, len(spec.Names))
	for _, name := range spec.Names {
		obj := c.Info.Defs[name]
		if obj == nil {
			return false
		}
		targets = append(targets, obj.Type())
	}
	return c.keepsAt(slices.Index(spec.Values, e), len(spec.Values), t, targets)
}

func (c conversions) returnKeeps(e ast.Expr, t types.Type, ret *ast.ReturnStmt, stack []ast.Node) bool {
	sig := c.enclosing(stack)
	if sig == nil {
		return false
	}
	targets := make([]types.Type, 0, sig.Results().Len())
	for v := range sig.Results().Variables() {
		targets = append(targets, v.Type())
	}
	return c.keepsAt(slices.Index(ret.Results, e), len(ret.Results), t, targets)
}

// enclosing is the signature of the innermost function of stack, nil for
// none.
func (c conversions) enclosing(stack []ast.Node) *types.Signature {
	for _, n := range slices.Backward(stack) {
		switch fn := n.(type) {
		case *ast.FuncLit:
			sig, _ := c.Info.TypeOf(fn).(*types.Signature)
			return sig
		case *ast.FuncDecl:
			if obj, ok := c.Info.Defs[fn.Name].(*types.Func); ok {
				return obj.Signature()
			}
			return nil
		}
	}
	return nil
}

// elementKeeps is keepsType for e, an element with no key of literal.
func (c conversions) elementKeeps(e ast.Expr, t types.Type, literal *ast.CompositeLit) bool {
	built := literalType(c.Info.TypeOf(literal))
	if s, ok := built.(*types.Struct); ok {
		i := slices.Index(literal.Elts, e)
		return i >= 0 && i < s.NumFields() && c.keepsIn(t, s.Field(i).Type())
	}
	return c.keepsIn(t, elementType(built))
}

// pairKeeps is keepsType for e, the key or the value of pair, an element of
// literal.
func (c conversions) pairKeeps(e ast.Expr, t types.Type, pair *ast.KeyValueExpr, literal *ast.CompositeLit) bool {
	built := literalType(c.Info.TypeOf(literal))
	if _, ok := built.(*types.Struct); ok {
		name, isName := pair.Key.(*ast.Ident)
		if !isName || e == pair.Key {
			return isName
		}
		field := c.Info.ObjectOf(name)
		return field != nil && c.keepsIn(t, field.Type())
	}
	if e == pair.Key {
		return c.keepsIn(t, keyType(built))
	}
	return c.keepsIn(t, elementType(built))
}

// literalType is the struct, array, slice or map type that a composite
// literal of t builds a value of: what t points to, where an element of
// another literal leaves out its type.
func literalType(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	core := coreType(t)
	if p, ok := core.(*types.Pointer); ok {
		return coreType(p.Elem())
	}
	return core
}

// keyType is the type of an index of t: a map's key, and an int for any
// other that has one, or nil where the check can't tell. Every map that a
// type parameter allows has the same one, and none allows a map beside
// another type that has an index.
func keyType(t types.Type) types.Type {
	underlying, ok := underlyingTypes(t)
	if !ok {
		return nil
	}
	if m, isMap := underlying[0].(*types.Map); isMap {
		return m.Key()
	}
	return types.Typ[types.Int]
}

// elementType is the type of the elements of t, nil where it has none.
func elementType(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	switch u := coreType(t).(type) {
	case *types.Slice:
		return u.Elem()
	case *types.Array:
		return u.Elem()
	case *types.Pointer:
		return u.Elem()
	case *types.Map:
		return u.Elem()
	case *types.Chan:
		return u.Elem()
	default:
		return nil
	}
}

// conversionTargets is what conversions finds conversions to.
type conversionTargets int

const (
	// toInterfaces is to an interface.
	toInterfaces conversionTargets = iota
	// toInterfacesAndTypeParameters is to an interface or a type parameter,
	// and so is whatever an instance of a generic function or type is
	// passed, as its code can hold it as one.
	toInterfacesAndTypeParameters
)
