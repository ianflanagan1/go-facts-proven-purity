package provenpurity

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// A type argument's caller answers for the methods that the type parameter's
// constraint names, and for those of every value it passes. Any other
// method of a type argument, which code reaches by converting a value it
// made, such as a zero value, to an interface that the constraint doesn't
// name, is the function's own code, and no check of the function can tell
// what it does.

// runsUnnamed records the code that a call-site runs of a type that a type
// parameter stands for, on a value that the function made, where the
// constraint doesn't name the method it runs. origins are those of the value
// it runs code on, and holder is that value's type.
func (j *judge) runsUnnamed(origins []origin, holder types.Type, code supplied, pos token.Pos, what string, args []ast.Expr) {
	if code.Receiver == receiverAsPassed {
		return
	}
	var params []*types.TypeParam
	if code.In == codeInWhole {
		params = j.Types.typeParams(holder)
	}
	for _, o := range origins {
		if o.Kind == originTyped {
			params = append(params, j.runnableParams(o.Type, code)...)
		}
	}
	for _, param := range params {
		if isUnnamed(param, code.Method) && !j.isPassed(origins, param) {
			j.unsettled(pos, fmt.Sprintf("%s, from a value of the type parameter %s that the function made, whose methods the check can't tell", what, param.Obj().Name()), args)
			return
		}
	}
}

// runsUnnamedOf is runsUnnamed of a value of t, a type argument of a call at
// pos, that the callee can make and run any method of, where operands are
// what the call passes it.
func (j *judge) runsUnnamedOf(t types.Type, pos token.Pos, operands []ast.Expr) {
	var origins []origin
	for _, e := range operands {
		origins = append(origins, j.Flows.origins(e)...)
	}
	j.runsUnnamed(origins, t, anywhere(codeInWhole), pos, "a call of a generic function can run any method of its type argument", operands)
}

// runnableParams lists the type parameters that stand for a type whose
// methods code can run on a value that the code has as a t: as runOf says
// for a named type.
func (j *judge) runnableParams(t types.Type, code supplied) []*types.TypeParam {
	if code.Method == nil {
		return j.Types.typeParams(t)
	}
	var params []*types.TypeParam
	for _, given := range puttable(t) {
		if param, ok := given.(*types.TypeParam); ok {
			params = append(params, param)
		}
	}
	return params
}

// isPassed reports whether one of origins is a parameter of the function
// that gives values of param, so that each caller, which the parameter is
// code-running for, answers for their methods.
func (j *judge) isPassed(origins []origin, param *types.TypeParam) bool {
	return slices.ContainsFunc(origins, func(o origin) bool {
		if !fromVariable(o) {
			return false
		}
		_, isOwn := j.Params[o.Var]
		return isOwn && givesType(o.Var.Type(), param)
	})
}

// typeParams lists the type parameters that a value of t is or reaches.
func (c *typeCache) typeParams(t types.Type) []*types.TypeParam {
	var params []*types.TypeParam
	for _, d := range c.reached(t).Dynamic {
		if param, ok := types.Unalias(d).(*types.TypeParam); ok {
			params = append(params, param)
		}
	}
	return params
}

// isUnnamed reports whether a type that param stands for can have a method
// that no constraint names: method, or any where that is nil.
func isUnnamed(param *types.TypeParam, method *types.Func) bool {
	constraint, ok := param.Constraint().Underlying().(*types.Interface)
	if !ok {
		return true
	}
	return !hasOnlyBasic(constraint) && (method == nil || !isNamed(param, constraint, method))
}

// isNamed reports whether constraint, which is param's, names method, or the
// constraint of another type parameter declared with param does, where that
// one can stand only for param's type or a pointer to it, as P does for S in
// [S any, P interface { *S; Setter }]. Whoever gives the type argument
// answers for such a method, whichever of the two the code has the value as.
func isNamed(param *types.TypeParam, constraint *types.Interface, method *types.Func) bool {
	if names(constraint, method) {
		return true
	}
	scope := param.Obj().Parent()
	if scope == nil {
		return false
	}
	return slices.ContainsFunc(scope.Names(), func(name string) bool {
		other, ok := scope.Lookup(name).Type().(*types.TypeParam)
		if !ok {
			return false
		}
		asked, ok := other.Constraint().Underlying().(*types.Interface)
		return ok && names(asked, method) && standsOnlyFor(other, param)
	})
}

// standsOnlyFor reports whether every type that other stands for is param's
// or a pointer to it.
func standsOnlyFor(other *types.TypeParam, param *types.TypeParam) bool {
	allowed, ok := allowedTypes(other)
	return ok && !slices.ContainsFunc(allowed, func(a types.Type) bool {
		if pointer, isPointer := types.Unalias(a).(*types.Pointer); isPointer {
			return !types.Identical(pointer.Elem(), param)
		}
		return !types.Identical(a, param)
	})
}

// names reports whether constraint has a method of method's name.
func names(constraint *types.Interface, method *types.Func) bool {
	return slices.ContainsFunc(slices.Collect(constraint.Methods()), func(named *types.Func) bool { return named.Id() == method.Id() })
}

// hasOnlyBasic reports whether every type that constraint allows is a
// predeclared one, which has no methods.
func hasOnlyBasic(constraint *types.Interface) bool {
	return slices.ContainsFunc(slices.Collect(constraint.EmbeddedTypes()), func(embedded types.Type) bool {
		switch u := types.Unalias(embedded).(type) {
		case *types.Union:
			return !slices.ContainsFunc(slices.Collect(u.Terms()), func(term *types.Term) bool {
				return term.Tilde() || !isOnlyBasic(term.Type())
			})
		default:
			return isOnlyBasic(u)
		}
	})
}

func isOnlyBasic(t types.Type) bool {
	if iface, ok := t.Underlying().(*types.Interface); ok {
		return hasOnlyBasic(iface)
	}
	_, ok := types.Unalias(t).(*types.Basic)
	return ok
}

// givesType reports whether a value of t is, holds, leads to or returns
// values of wanted.
func givesType(t types.Type, wanted types.Type) bool {
	return givesUnseen(t, wanted, keySet[types.Type]{})
}

// givesUnseen is givesType of t, other than through a type in seen.
func givesUnseen(t types.Type, wanted types.Type, seen keySet[types.Type]) bool {
	if t == nil || seen.has(t) {
		return false
	}
	seen.add(t)
	if types.Identical(t, wanted) {
		return true
	}
	return slices.ContainsFunc(typesGiven(types.Unalias(t)), func(given types.Type) bool { return givesUnseen(given, wanted, seen) })
}

// typesGiven lists the types that a value of t holds, leads to or returns
// values of: for a type parameter, those that its constraint's types do.
func typesGiven(t types.Type) []types.Type {
	var given []types.Type
	switch u := t.(type) {
	case *types.Named:
		return append(slices.Collect(u.TypeArgs().Types()), u.Underlying())
	case *types.TypeParam:
		if allowed, ok := allowedTypes(u); ok {
			return allowed
		}
		return nil
	case *types.Struct:
		return partTypes(u)
	case *types.Signature:
		return []types.Type{u.Results()}
	case *types.Interface:
		for method := range u.Methods() {
			given = append(given, method.Signature())
		}
		return given
	default:
		return heldTypes(t)
	}
}
