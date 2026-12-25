package provenpurity

import (
	"go/ast"
	"go/constant"
	"go/types"
	"slices"
	"strings"

	"github.com/ianflanagan1/code-rulebook/gocatalog"

	"github.com/ianflanagan1/go-facts-proven-purity/internal/printformat"
)

// passed is what a call-site passes an operation: the expressions it passes
// each parameter, by the parameter's name in the catalog, and each
// parameter's declared type, where the operation declares one. A variadic
// parameter's is the type of each value it takes. Code is which of the code
// an operand supplies the operation runs, where it runs any. Passing is how
// the call passes its last argument.
type passed struct {
	Operands map[string][]ast.Expr
	Declared map[string]types.Type
	Code     supplied
	Passing  argumentPassing
}

// declaredTypes maps each parameter of sig, named as the catalog names
// them, to its declared type.
func declaredTypes(sig *types.Signature) map[string]types.Type {
	declared := map[string]types.Type{}
	if recv := sig.Recv(); recv != nil {
		declared[gocatalog.Receiver] = recv.Type()
	}
	for i := range sig.Params().Len() {
		t := sig.Params().At(i).Type()
		if slice, ok := t.(*types.Slice); ok && sig.Variadic() && i == sig.Params().Len()-1 {
			t = slice.Elem()
		}
		declared[gocatalog.ParameterName(sig, i)] = t
	}
	return declared
}

// shown gives whether what call passes is shown to meet every one of the
// conditions that an entry gives for an ambient effect or a parameter, of
// which there must be one. Showing less is always sound.
func (j *judge) shown(call passed) func(conditions []gocatalog.Condition) bool {
	return shownBy(j.Flows.Claims, call)
}

// shownBy is judge.shown of code whose calls claims says the catalog's claims
// of.
func shownBy(calls claims, call passed) func(conditions []gocatalog.Condition) bool {
	return func(conditions []gocatalog.Condition) bool {
		return len(conditions) > 0 && !slices.ContainsFunc(conditions, func(c gocatalog.Condition) bool { return !meets(calls, c, call) })
	}
}

// meets reports whether what the call passes is shown, from its static
// types, the constants it passes and the calls that are its arguments, to
// meet c.
func meets(calls claims, c gocatalog.Condition, call passed) bool {
	info := calls.Info
	switch c := c.(type) {
	case gocatalog.OnParameter:
		return meetsOnParameter(info, c, call)
	case gocatalog.OnFormat:
		return formatsNoIdentity(info, c, call)
	case gocatalog.AtMostLengthFromStart:
		_, within := calls.startWithin(c, call)
		return within
	case gocatalog.IndexOf, gocatalog.AtMostLengthOf, gocatalog.AtMostCapacityOf, gocatalog.NotNullAt,
		gocatalog.ElementsNotNull, gocatalog.CountsWithinBuffers, gocatalog.MadeBy,
		gocatalog.DynamicTypeKind, gocatalog.InRange, gocatalog.OneOf, gocatalog.OneOfText, gocatalog.NotGreater:
		return false
	}
	return false
}

func meetsOnParameter(info *types.Info, c gocatalog.OnParameter, call passed) bool {
	operands := call.Operands[c.Parameter]
	every := func(shown func(types.Type) bool) bool {
		return !slices.ContainsFunc(operands, func(e ast.Expr) bool {
			t := info.TypeOf(e)
			return t == nil || !shown(t)
		})
	}
	switch c.Kind {
	case gocatalog.KindNotNull:
		declared := call.Declared[c.Parameter]
		return len(operands) > 0 && every(func(t types.Type) bool { return neverNil(t, declared) })
	case gocatalog.KindHoldsNoIdentity:
		return every(holdsNoIdentity)
	case gocatalog.KindSuppliesNoCode:
		return every(func(t types.Type) bool { return suppliesNoCode(t, keySet[types.Type]{}) })
	case gocatalog.KindPrintsNoIdentity:
		return call.Passing == passesAsWritten && every(func(t types.Type) bool { return isError(t) || printsByContents(t, keySet[types.Type]{}) })
	case gocatalog.KindTiesInterchangeable:
		return len(operands) > 0 && every(tiesInterchangeable)
	case gocatalog.KindNotZero, gocatalog.KindNonNegative, gocatalog.KindFinite, gocatalog.KindNull, gocatalog.KindHoldsNonNull,
		gocatalog.KindComparableDynamicTypes, gocatalog.KindOpenChannel, gocatalog.KindNonEmpty:
		return false
	}
	return false
}

// formatsNoIdentity reports whether each operand of a printing function is
// shown to print no identity under its verb. fmt prints the operands that no
// verb names by v. Where the check can't tell which verb prints which, any
// of them can print any operand. A call that spreads a slice prints its
// elements, whose types the check doesn't know.
func formatsNoIdentity(info *types.Info, c gocatalog.OnFormat, call passed) bool {
	if call.Passing == passesSpread {
		return false
	}
	verbs, inOrder := operandVerbs(info, call.Operands[c.Format])
	for i, e := range call.Operands[c.Operands] {
		t := info.TypeOf(e)
		if t == nil {
			return false
		}
		if inOrder && !printsNoIdentityUnder(verbOf(verbs, i), c, t) || !inOrder && !printsNoIdentityUnderAnyVerb(t) {
			return false
		}
	}
	return true
}

// printsNoIdentityUnder reports whether every value of t is shown to print
// no identity under verb, one that OperandVerbs gives: whether verb prints
// only the name of its type, or prints it by its Error method, or else
// whether what it holds shows none.
func printsNoIdentityUnder(verb string, c gocatalog.OnFormat, t types.Type) bool {
	switch {
	case strings.Contains(c.TypeVerbs, verb), isError(t) && strings.Contains(c.ErrorVerbs, verb):
		return true
	case strings.Contains(c.IdentityVerbs, strings.TrimPrefix(verb, "#")):
		return printsNoIdentityUnderAnyVerb(t)
	default:
		return printsByContents(t, keySet[types.Type]{})
	}
}

// printsNoIdentityUnderAnyVerb reports whether every value of t is shown to
// print no identity whatever the verb, so also under one that prints the
// address of a slice.
func printsNoIdentityUnderAnyVerb(t types.Type) bool {
	return holdsNoIdentity(t) && printsByContents(t, keySet[types.Type]{})
}

// verbOf gives the verb that prints operand i, where verbs are those the
// format names.
func verbOf(verbs []string, i int) string {
	if i < len(verbs) {
		return verbs[i]
	}
	return "v"
}

// operandVerbs gives the verb of each operand of the format that a call
// passes as format, and whether it is a constant that takes its operands in
// turn.
func operandVerbs(info *types.Info, format []ast.Expr) ([]string, bool) {
	if len(format) != 1 {
		return nil, false
	}
	value := info.Types[format[0]].Value
	if value == nil || value.Kind() != constant.String {
		return nil, false
	}
	verbs, inOrder := printformat.OperandVerbs(constant.StringVal(value))
	if !inOrder {
		return nil, false
	}
	return verbs, true
}

func holdsNoIdentity(t types.Type) bool {
	return !mayReach(t, keySet[types.Type]{})
}

// printsByContents reports whether fmt prints every value of t by what it
// holds, down to strings, numbers and booleans, and shows no identity in
// doing so, under every verb but one that prints an address: t is built only
// from basic types, arrays, slices and structs, and no named type among them
// has a method that fmt runs. seen holds the types it is in the middle of.
func printsByContents(t types.Type, seen keySet[types.Type]) bool {
	if seen.has(t) {
		return true
	}
	seen.add(t)
	switch u := types.Unalias(t).(type) {
	case *types.Named:
		return !hasPrintingMethod(u) && printsByContents(u.Underlying(), seen)
	case *types.Basic:
		return u.Kind() != types.UnsafePointer
	case *types.Array:
		return printsByContents(u.Elem(), seen)
	case *types.Slice:
		return printsByContents(u.Elem(), seen)
	case *types.Struct:
		return !slices.ContainsFunc(structFields(u), func(v *types.Var) bool { return !printsByContents(v.Type(), seen) })
	case *types.Tuple:
		return !slices.ContainsFunc(slices.Collect(u.Variables()), func(v *types.Var) bool { return !printsByContents(v.Type(), seen) })
	default:
		return false
	}
}

// hasPrintingMethod reports whether named, or a pointer to it, has a method
// of a name that fmt looks for in a value it prints, whatever its signature.
func hasPrintingMethod(named *types.Named) bool {
	methods := types.NewMethodSet(types.NewPointer(named))
	return slices.ContainsFunc([]string{"Error", "Format", "GoString", "String"}, func(name string) bool {
		return methods.Lookup(named.Obj().Pkg(), name) != nil
	})
}

// isError reports whether every value of t other than nil has an Error
// method, which fmt prints it by. A String method alone isn't enough: fmt
// passes over that of a reflect.Value, which a fmt.Stringer can hold, and
// prints what the reflect.Value holds.
func isError(t types.Type) bool {
	errorType, ok := types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
	return ok && types.Implements(t, errorType)
}

// neverNil reports whether a value of static type t, passed to a parameter
// declared as declared, is never nil there: t has no nil value, or t isn't
// an interface type and declared is one, so that the value converts to an
// interface value that holds it, which isn't nil even where it holds a nil
// pointer. declared is nil where the operation declares no type.
func neverNil(t types.Type, declared types.Type) bool {
	if basic, ok := t.(*types.Basic); ok && basic.Kind() == types.UntypedNil {
		return false
	}
	switch u := t.Underlying().(type) {
	case *types.Interface:
		return false
	case *types.Pointer, *types.Slice, *types.Map, *types.Chan, *types.Signature:
		return convertsToInterface(declared)
	case *types.Basic:
		return u.Kind() != types.UnsafePointer || convertsToInterface(declared)
	case *types.Tuple:
		return false
	default:
		return true
	}
}

// convertsToInterface reports whether declared is an interface type that
// isn't a type parameter, which takes its argument as it is.
func convertsToInterface(declared types.Type) bool {
	if declared == nil {
		return false
	}
	if _, isParam := types.Unalias(declared).(*types.TypeParam); isParam {
		return false
	}
	return types.IsInterface(declared)
}

// suppliesNoCode reports whether no value of t is, holds or reaches a
// function or a value of a type with a method: t is built only from basic
// types, arrays and structs, and no named type among them has a method, its
// pointer's among them.
func suppliesNoCode(t types.Type, seen keySet[types.Type]) bool {
	if seen.has(t) {
		return true
	}
	seen.add(t)
	switch u := types.Unalias(t).(type) {
	case *types.Named:
		return types.NewMethodSet(types.NewPointer(u)).Len() == 0 && suppliesNoCode(u.Underlying(), seen)
	case *types.Basic:
		return u.Kind() != types.UnsafePointer
	case *types.Array:
		return suppliesNoCode(u.Elem(), seen)
	case *types.Struct:
		return !slices.ContainsFunc(structFields(u), func(v *types.Var) bool { return !suppliesNoCode(v.Type(), seen) })
	case *types.Tuple:
		return !slices.ContainsFunc(slices.Collect(u.Variables()), func(v *types.Var) bool { return !suppliesNoCode(v.Type(), seen) })
	default:
		return false
	}
}

// argumentPassing is how a call passes its last argument.
type argumentPassing int

const (
	// passesAsWritten is as the call writes it: to a variadic parameter, as
	// one of the values that the parameter takes.
	passesAsWritten argumentPassing = iota
	// passesSpread is as a slice whose elements the call passes to the
	// variadic parameter, as in f(xs...).
	passesSpread
)

// passingOf is how c passes its last argument.
func passingOf(c *ast.CallExpr) argumentPassing {
	if c.Ellipsis.IsValid() {
		return passesSpread
	}
	return passesAsWritten
}

// passingBy is how code that reaches a function as by says passes its last
// argument.
func passingBy(by reachedBy) argumentPassing {
	switch by {
	case bySpreadingCall:
		return passesSpread
	case byValue, byCall:
		return passesAsWritten
	}
	return passesAsWritten
}
