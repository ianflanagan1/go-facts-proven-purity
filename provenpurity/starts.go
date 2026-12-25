package provenpurity

import (
	"go/ast"
	"go/types"
	"slices"

	"github.com/ianflanagan1/code-rulebook/gocatalog"
)

// A call such as unsafe.SliceData(b) gives a pointer to where the storage of
// what it is passed starts. For a slice with room for no element that is
// wherever the runtime chose, so the pointer alone can be to anything. A call
// that takes it straight, with a count that is the length of the same slice,
// as unsafe.String(unsafe.SliceData(b), len(b)) does, takes the slice's own
// elements and nothing else, whatever the pointer is where the slice has none.

// startWithin gives the call that is the argument of the parameter that within
// names as the start, where that call gives the start of the storage of the
// one value it is passed and call passes, as the count, the length of that
// same value: so call takes no more from the start than the storage holds.
func (c claims) startWithin(within gocatalog.AtMostLengthFromStart, call passed) (*ast.CallExpr, bool) {
	starts, counts := call.Operands[within.Start], call.Operands[within.Count]
	if call.Passing == passesSpread || len(starts) != 1 || len(counts) != 1 {
		return nil, false
	}
	start, ok := ast.Unparen(starts[0]).(*ast.CallExpr)
	if !ok || len(start.Args) != 1 || start.Ellipsis.IsValid() || !c.gives(start, gocatalog.GuaranteeStorageStart) {
		return nil, false
	}
	count, ok := ast.Unparen(counts[0]).(*ast.CallExpr)
	if !ok || !c.isLength(count) || !c.isSameValue(count.Args[0], start.Args[0]) {
		return nil, false
	}
	return start, true
}

// startsWithin lists each argument of call, a call of a function that the
// language builds in, that startWithin gives for a condition with which the
// catalog frees call of an ambient effect. The catalog says that call then
// takes each such argument as free of its own ambient effects too.
func (c claims) startsWithin(call *ast.CallExpr) []*ast.CallExpr {
	b, ok := calleeOf(c.Info, call).(*types.Builtin)
	if !ok {
		return nil
	}
	operation, passes, ok := c.builtinOperation(b, call)
	if !ok {
		return nil
	}
	var starts []*ast.CallExpr
	for _, within := range lengthsFromStarts(operation) {
		if start, ok := c.startWithin(within, passes); ok && !slices.Contains(starts, start) {
			starts = append(starts, start)
		}
	}
	return starts
}

// lengthsFromStarts lists, in order, each condition on a count from a start
// with which the catalog frees operation of an ambient effect.
func lengthsFromStarts(operation gocatalog.Operation) []gocatalog.AtMostLengthFromStart {
	var found []gocatalog.AtMostLengthFromStart
	for _, effect := range sortedKeys(operation.EffectFreeWhen) {
		for _, condition := range operation.EffectFreeWhen[effect] {
			switch within := condition.(type) {
			case gocatalog.AtMostLengthFromStart:
				found = append(found, within)
			case gocatalog.OnParameter, gocatalog.OnFormat, gocatalog.IndexOf, gocatalog.AtMostLengthOf, gocatalog.AtMostCapacityOf,
				gocatalog.NotNullAt, gocatalog.ElementsNotNull, gocatalog.CountsWithinBuffers, gocatalog.MadeBy,
				gocatalog.DynamicTypeKind, gocatalog.InRange, gocatalog.OneOf, gocatalog.OneOfText, gocatalog.NotGreater:
			}
		}
	}
	return found
}

// isLength reports whether call is a call of the predeclared len with one
// argument.
func (c claims) isLength(call *ast.CallExpr) bool {
	return len(call.Args) == 1 && calleeOf(c.Info, call) == types.Universe.Lookup("len")
}

// isSameValue reports whether a and b, two expressions that one call's
// arguments hold, give the same value whenever the call runs: they are written
// alike, of variables, constants, fields, elements and parts of slices alone,
// so that no code runs between the two that could change what either reads.
func (c claims) isSameValue(a ast.Expr, b ast.Expr) bool {
	switch x := ast.Unparen(a).(type) {
	case *ast.Ident:
		y, ok := ast.Unparen(b).(*ast.Ident)
		return ok && c.isSameObject(x, y)
	case *ast.BasicLit:
		y, ok := ast.Unparen(b).(*ast.BasicLit)
		return ok && x.Kind == y.Kind && x.Value == y.Value
	case *ast.SelectorExpr:
		y, ok := ast.Unparen(b).(*ast.SelectorExpr)
		return ok && c.isSameSelection(x, y)
	case *ast.StarExpr:
		y, ok := ast.Unparen(b).(*ast.StarExpr)
		return ok && c.isSameValue(x.X, y.X)
	case *ast.IndexExpr:
		y, ok := ast.Unparen(b).(*ast.IndexExpr)
		return ok && c.isSameValue(x.X, y.X) && c.isSameValue(x.Index, y.Index)
	case *ast.SliceExpr:
		y, ok := ast.Unparen(b).(*ast.SliceExpr)
		return ok && x.Slice3 == y.Slice3 && c.isSameValue(x.X, y.X) &&
			c.isSameBound(x.Low, y.Low) && c.isSameBound(x.High, y.High) && c.isSameBound(x.Max, y.Max)
	default:
		return false
	}
}

// isSameObject reports whether x and y name one variable or one constant.
func (c claims) isSameObject(x *ast.Ident, y *ast.Ident) bool {
	switch object := c.Info.Uses[x].(type) {
	case *types.Var:
		return c.Info.Uses[y] == types.Object(object)
	case *types.Const:
		return c.Info.Uses[y] == types.Object(object)
	default:
		return false
	}
}

// isSameSelection reports whether x and y select one field of the same value,
// or name one variable or constant of another package.
func (c claims) isSameSelection(x *ast.SelectorExpr, y *ast.SelectorExpr) bool {
	selected, isSelection := c.Info.Selections[x]
	other, isOtherSelection := c.Info.Selections[y]
	if !isSelection || !isOtherSelection {
		return !isSelection && !isOtherSelection && c.isSameObject(x.Sel, y.Sel)
	}
	return selected.Kind() == types.FieldVal && other.Kind() == types.FieldVal && selected.Obj() == other.Obj() && c.isSameValue(x.X, y.X)
}

// isSameBound reports whether a and b, the same bound of two slice
// expressions, are both left out or are the same value.
func (c claims) isSameBound(a ast.Expr, b ast.Expr) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return c.isSameValue(a, b)
}

// givesUntracedStart reports whether call, a call of b, which the language
// builds in, can give a pointer or a slice that reaches storage that nothing
// it is passed leads to: b is one of package unsafe's functions, and the
// catalog gives it an ambient effect that call isn't shown to be free of.
func (c claims) givesUntracedStart(b *types.Builtin, call *ast.CallExpr) bool {
	if b.Pkg() != types.Unsafe || !isReference(c.Info.TypeOf(call)) {
		return false
	}
	operation, passes, ok := c.builtinOperation(b, call)
	if !ok {
		return false
	}
	shown := shownBy(c, passes)
	return slices.ContainsFunc(operation.AmbientReads, func(effect string) bool { return !shown(operation.EffectFreeWhen[effect]) })
}

// pointsIntoString reports whether call gives a pointer to the bytes of a
// string, which no code may change: the catalog says that it gives the start
// of the storage of what it is passed, and that can be a string.
func (c claims) pointsIntoString(call *ast.CallExpr) bool {
	return len(call.Args) == 1 && c.gives(call, gocatalog.GuaranteeStorageStart) &&
		mayBe(c.Info.TypeOf(call.Args[0]), func(allowed types.Type) bool { return isString(allowed.Underlying()) })
}
