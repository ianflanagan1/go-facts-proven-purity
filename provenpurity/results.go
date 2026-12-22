package provenpurity

import (
	"go/ast"
	"go/types"
	"slices"

	"github.com/ianflanagan1/code-rulebook/gocatalog"
)

// claims is what the catalog says of the calls in code whose types Info
// holds.
type claims struct {
	Info    *types.Info
	Catalog gocatalog.Catalog
	// Sizes is how the build lays types out.
	Sizes types.Sizes
}

// operation gives the entry of the function that call calls, a declared one
// or one that the language builds in, with what the call passes it, and false
// where it has none.
func (c claims) operation(call *ast.CallExpr) (gocatalog.Operation, passed, bool) {
	callee := calleeOf(c.Info, call)
	if b, ok := callee.(*types.Builtin); ok {
		operation, passes, ok := c.builtinOperation(b, call)
		if !ok {
			return gocatalog.Operation{}, passed{}, false
		}
		return operation, passes, true
	}
	fn, ok := callee.(*types.Func)
	if !ok {
		return gocatalog.Operation{}, passed{}, false
	}
	operation, ok := c.Catalog.Function(fn)
	if !ok {
		return gocatalog.Operation{}, passed{}, false
	}
	recv, args := receiverOf(c.Info, call)
	return operation, passed{
		Operands: operandsOf(c.Info, fn.Signature(), recv, args), Declared: declaredTypes(fn.Signature()),
		Code: anywhere(codeInWhole), Spreads: call.Ellipsis.IsValid(),
	}, true
}

// builtinOperation is operation of call, a call of b, which the language
// builds in.
func (c claims) builtinOperation(b *types.Builtin, call *ast.CallExpr) (gocatalog.Operation, passed, bool) {
	name := gocatalog.BuiltinName(b)
	params, ok := gocatalog.BuiltinParameters()[name]
	if !ok {
		return gocatalog.Operation{}, passed{}, false
	}
	operation, ok := c.Catalog.Operations[name]
	if !ok {
		return gocatalog.Operation{}, passed{}, false
	}
	return operation, passed{
		Operands: operandsByName(c.Info, params, call.Args), Declared: builtinDeclared(c.Info, call, params),
		Code: anywhere(codeInWhole), Spreads: call.Ellipsis.IsValid(),
	}, true
}

// builtinDeclared maps each parameter of the function that call calls, one
// that the language builds in, named as params names them, to the type that
// the call gives it, where go/types records one.
func builtinDeclared(info *types.Info, call *ast.CallExpr, params []string) map[string]types.Type {
	sig, ok := info.TypeOf(call.Fun).(*types.Signature)
	if !ok {
		return nil
	}
	declared := map[string]types.Type{}
	for i := range min(sig.Params().Len(), len(params)) {
		declared[params[i]] = sig.Params().At(i).Type()
	}
	return declared
}

// gives reports whether the catalog guarantees is of the one value that call
// gives, whatever it is passed.
func (c claims) gives(call *ast.CallExpr, is gocatalog.Guarantee) bool {
	operation, _, ok := c.operation(call)
	return ok && slices.ContainsFunc(operation.ResultGuarantees, func(g gocatalog.ResultGuarantee) bool {
		return g.Is == is && g.Result == 0 && len(g.NullResults) == 0 && len(g.When) == 0
	})
}

// isNewCollection reports whether site is a call that gives a collection it
// made, whose own storage nothing else reaches. What its elements refer to
// can still be what the call was passed.
func (c claims) isNewCollection(site ast.Expr) bool {
	call, ok := site.(*ast.CallExpr)
	return ok && c.gives(call, gocatalog.GuaranteeNewCollection)
}

// unorderedArguments maps each parameter of the function that call calls to
// the call that its argument is, where that gives a sequence of what it was
// passed, in an order the runtime chooses, and where the catalog says that
// the order of that argument reaches nothing call does. The code can reach
// the sequence nowhere else, so nothing sees the order.
func (c claims) unorderedArguments(call *ast.CallExpr) map[string]*ast.CallExpr {
	operation, passes, ok := c.operation(call)
	if !ok {
		return nil
	}
	unordered := map[string]*ast.CallExpr{}
	for param, conditions := range operation.OrderIgnoringWhen {
		operands := passes.Operands[param]
		if len(operands) != 1 || !shownBy(c, passes)(conditions) {
			continue
		}
		sequence, isCall := ast.Unparen(operands[0]).(*ast.CallExpr)
		if isCall && c.gives(sequence, gocatalog.GuaranteeUnorderedSequence) {
			unordered[param] = sequence
		}
	}
	return unordered
}

// tiesInterchangeable reports whether t is a slice or an iterator of one
// value at a time whose elements are strings or integers, so that two that
// < puts neither before the other can't be told apart.
func tiesInterchangeable(t types.Type) bool {
	switch u := coreType(t).(type) {
	case *types.Slice:
		return isDiscrete(u.Elem())
	case *types.Signature:
		if u.Params().Len() != 1 {
			return false
		}
		yield, ok := coreType(u.Params().At(0).Type()).(*types.Signature)
		return ok && yield.Params().Len() == 1 && isDiscrete(yield.Params().At(0).Type())
	default:
		return false
	}
}

// isDiscrete reports whether every value of t, or of each type that a type
// parameter t can be, is a string or an integer.
func isDiscrete(t types.Type) bool {
	allowed, ok := allowedTypes(t)
	return ok && !slices.ContainsFunc(allowed, func(a types.Type) bool {
		basic, isBasic := a.Underlying().(*types.Basic)
		return !isBasic || basic.Info()&(types.IsString|types.IsInteger) == 0
	})
}
