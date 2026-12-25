package provenpurity

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// Code that doesn't name a type can run a method of it only on a value in an
// interface: a variable of a concrete type holds a value of that type and no
// other, so a call through one names the method it runs, and the code that
// makes the call answers for it. So the function that puts a value in an
// interface answers for what its type's methods reach, whoever made the
// value, and one that only makes a value, or hands it over as its own type,
// doesn't. A generic function's code is one for every type argument, so its
// verdict names the type parameters whose values it puts in an interface, and
// whoever gives the type argument answers.

// leadsTo is what code that has a value in an interface can run the methods
// of without naming their types.
type leadsTo struct {
	Named      []*types.Named
	Parameters []*types.TypeParam
}

// leads lists the types that a value of t in an interface is or reaches, and
// those that the functions and the exported methods among them take and give
// back, since reflection can call one, and make what it takes.
func (j *judge) leads(t types.Type) leadsTo {
	if found, ok := j.Types.Leads[t]; ok {
		return found
	}
	found := leadsTo{Named: nil, Parameters: nil}
	seen := keySet[types.Type]{}
	for waiting := []types.Type{t}; len(waiting) > 0; {
		next := waiting[0]
		waiting = waiting[1:]
		if seen.has(next) {
			continue
		}
		seen.add(next)
		for _, sig := range j.addLeads(&found, next) {
			waiting = append(waiting, sig.Params(), sig.Results())
		}
	}
	j.Types.Leads[t] = found
	return found
}

// addLeads adds to found the types that a value of t is or reaches, and
// lists the signatures of the functions that it reaches, and of the exported
// methods of each type added.
func (j *judge) addLeads(found *leadsTo, t types.Type) []*types.Signature {
	reached := j.Types.reached(t)
	signatures := slices.Clone(reached.Signatures)
	for _, named := range j.concrete(t) {
		if !slices.Contains(found.Named, named) {
			found.Named = append(found.Named, named)
			signatures = append(signatures, exportedSignatures(j.methodsOf(named))...)
		}
	}
	for _, d := range reached.Dynamic {
		if param, ok := d.(*types.TypeParam); ok && !slices.Contains(found.Parameters, param) {
			found.Parameters = append(found.Parameters, param)
		}
	}
	return signatures
}

func exportedSignatures(methods []*types.Func) []*types.Signature {
	var signatures []*types.Signature
	for _, fn := range methods {
		if fn.Exported() {
			signatures = append(signatures, fn.Signature())
		}
	}
	return signatures
}

// converts takes in what the methods that each value the code in root puts
// in an interface leads to reach. targets is what root, where it is an
// expression, is stored as, as conversions.in takes it.
func (j *judge) converts(root ast.Node, targets []types.Type) {
	converted, found := j.Types.Interfaced[root]
	if !found {
		converted = conversions{Info: j.Pass.TypesInfo, Targets: toInterfaces, Holds: func(t types.Type) bool {
			led := j.leads(t)
			return len(led.Parameters) > 0 || slices.ContainsFunc(led.Named, func(named *types.Named) bool { return len(j.methodsOf(named)) > 0 })
		}}.in(root, targets)
		j.Types.Interfaced[root] = converted
	}
	for _, e := range converted {
		j.answersFor(j.Pass.TypesInfo.TypeOf(e), e.Pos())
	}
}

// answersFor takes in what the methods that a value of t leads to once it is
// in an interface reach, for code at pos that puts it in one or gives t for a
// type parameter whose values the callee does. What a method does to a value
// the code passes is charged where it is run or where the value is built.
func (j *judge) answersFor(t types.Type, pos token.Pos) {
	led := j.leads(t)
	for _, named := range led.Named {
		j.runs(j.groupOf(j.methodsOf(named)), pos, nil, nil, boundToReceiver)
	}
	for _, param := range led.Parameters {
		j.ConvertedParameters.add(param.Obj().Name())
	}
}

// instance takes in, for x, a name or a selector that names fn, what the
// code of fn can run of each type argument that x gives it: every method
// where fn puts a value of the type in an interface, and otherwise those
// that the type parameter's constraint names.
func (j *judge) instance(x ast.Expr, fn *types.Func) {
	if isInterfaceMethod(fn) {
		return
	}
	arguments := typeArguments(j.Pass.TypesInfo, x, fn)
	if len(arguments) == 0 {
		return
	}
	j.Reached.add(fn.Origin())
	v, ok := j.Lookup(fn)
	for _, argument := range arguments {
		if !ok || slices.Contains(v.ConvertedTypeParameters, argument.Param.Obj().Name()) {
			j.answersFor(argument.Type, x.Pos())
			continue
		}
		for method := range argument.Constraint.Methods() {
			code := supplied{In: codeInWhole, Method: method, Receiver: receiverAnyValue}
			j.runs(j.methodsOfAll(j.concrete(argument.Type), code), x.Pos(), nil, nil, boundToReceiver)
		}
	}
}

// typeParameterNames lists the names of fn's type parameters, those of its
// receiver among them.
func typeParameterNames(fn *types.Func) []string {
	var names []string
	for param := range fn.Signature().RecvTypeParams().TypeParams() {
		names = append(names, param.Obj().Name())
	}
	for param := range fn.Signature().TypeParams().TypeParams() {
		names = append(names, param.Obj().Name())
	}
	return names
}
