package provenpurity

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// judge reads one function's code, or a package's global initialization
// code, and collects what fails it.
type judge struct {
	Pass    *analysis.Pass
	Catalog catalog
	Flows   *flows
	// Params names the function's own parameters, its receiver as "this".
	Params map[*types.Var]string
	// Lookup gives the verdict on a function the code reaches.
	Lookup func(fn *types.Func) (Verdict, bool)
	// Changeable reports whether reading a package-level variable reads
	// global state.
	Changeable func(v *types.Var) bool
	// Selected reports whether the build selects what a name denotes: a
	// declaration of the project's own that a build constraint chooses.
	Selected func(obj types.Object) bool
	// Init is set while judging global initialization code, where assigning
	// the package's own variables is initialization.
	Init bool

	Failures    []Failure
	Seen        map[string]bool
	CodeRunning map[string]bool
	Written     map[*types.Var]bool
	Built       map[*types.TypeName]bool
	Reached     map[*types.Func]bool
}

func newJudge(pass *analysis.Pass, catalog catalog, fl *flows, lookup func(*types.Func) (Verdict, bool), changeable func(*types.Var) bool, selected func(types.Object) bool) *judge {
	return &judge{
		Pass: pass, Catalog: catalog, Flows: fl, Params: map[*types.Var]string{},
		Lookup: lookup, Changeable: changeable, Selected: selected, Init: false,
		Failures: nil, Seen: map[string]bool{}, CodeRunning: map[string]bool{},
		Written: map[*types.Var]bool{}, Built: map[*types.TypeName]bool{}, Reached: map[*types.Func]bool{},
	}
}

// nameParams records the names of the function's own parameters.
func (j *judge) nameParams(recv *ast.FieldList, typ *ast.FuncType) {
	for _, name := range fieldNames(recv) {
		if v, ok := j.Pass.TypesInfo.Defs[name].(*types.Var); ok {
			j.Params[v] = receiverName
		}
	}
	for _, name := range fieldNames(typ.Params) {
		if v, ok := j.Pass.TypesInfo.Defs[name].(*types.Var); ok && name.Name != "_" {
			j.Params[v] = name.Name
		}
	}
}

// fieldNames lists the names a field list declares, in order.
func fieldNames(fields *ast.FieldList) []*ast.Ident {
	if fields == nil {
		return nil
	}
	var names []*ast.Ident
	for _, field := range fields.List {
		names = append(names, field.Names...)
	}
	return names
}

// verdict is what the judge has found.
func (j *judge) verdict() Verdict {
	failures := slices.Clone(j.Failures)
	sortFailures(failures)
	running := make([]string, 0, len(j.CodeRunning))
	for name := range j.CodeRunning {
		running = append(running, name)
	}
	sort.Strings(running)
	return Verdict{Failures: failures, CodeRunningParameters: running}
}

func sortFailures(failures []Failure) {
	sort.SliceStable(failures, func(a, b int) bool {
		fa, fb := failures[a], failures[b]
		if fa.Aspect != fb.Aspect {
			return aspectIndex(fa.Aspect) < aspectIndex(fb.Aspect)
		}
		if fa.Parameter != fb.Parameter {
			return fa.Parameter < fb.Parameter
		}
		if len(fa.Via) != len(fb.Via) {
			return len(fa.Via) < len(fb.Via)
		}
		if fa.Position != fb.Position {
			return fa.Position < fb.Position
		}
		return fa.Cause < fb.Cause
	})
}

func aspectIndex(a Aspect) int {
	return slices.Index(allAspects(), a)
}

func (j *judge) at(pos token.Pos) string {
	return j.Pass.Fset.Position(pos).String()
}

// add records a failure once under key.
func (j *judge) add(key string, f Failure) {
	if j.Seen[key] {
		return
	}
	j.Seen[key] = true
	j.Failures = append(j.Failures, f)
}

func (j *judge) own(aspect Aspect, param, cause string, pos token.Pos) {
	at := j.at(pos)
	j.add(strings.Join([]string{string(aspect), param, cause, at}, "|"),
		Failure{Aspect: aspect, Parameter: param, Cause: cause, Position: at, Via: nil})
}

// selectedUses judges each name under n that denotes a declaration the
// build selects: naming it reads the build's choice, wherever in a
// function's signature or code the name is, in a type or a constant
// expression too.
func (j *judge) selectedUses(n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		if obj := j.Pass.TypesInfo.Uses[id]; j.Selected(obj) {
			j.op(opBuildSelectedUse, id.Pos(), nil, " of "+nameOf(obj))
		}
		return true
	})
}

// op judges one operation of the syntax or a predeclared function by its
// catalog entry: operands maps each of the entry's parameters to the
// expressions the code passes it, and subject names what it acts on.
func (j *judge) op(name string, pos token.Pos, operands map[string][]ast.Expr, subject string) {
	o, ok := j.Catalog.Ops[name]
	if !ok {
		j.unsettled(pos, "an operation with no catalog entry, "+name, allOperands(operands))
		return
	}
	label := name + subject
	for _, effect := range o.Reads {
		j.own(AspectAmbientRead, "", fmt.Sprintf("%s reads %s", label, effect), pos)
	}
	for _, effect := range o.Writes {
		j.own(AspectAmbientWrite, "", fmt.Sprintf("%s writes %s", label, effect), pos)
	}
	for _, variance := range o.WithinRun {
		j.own(AspectWithinRunPlatformVariance, "", fmt.Sprintf("%s shows %s within one run", label, variance), pos)
	}
	j.opParams(o, label, pos, operands)
}

// opParams judges what an operation does with each operand: changes it,
// reads its identity or runs code it supplies.
func (j *judge) opParams(o operation, label string, pos token.Pos, operands map[string][]ast.Expr) {
	for _, param := range o.Changing {
		for _, e := range operands[param] {
			j.changes(e, fmt.Sprintf("%s changes what its %s is bound to", label, param), pos, nil)
		}
	}
	for _, param := range o.Identity {
		for _, e := range operands[param] {
			j.identity(e, fmt.Sprintf("%s reads the identity of its %s", label, param), pos, nil)
		}
	}
	for _, param := range o.RunsCode {
		for _, e := range operands[param] {
			j.runsCode(e, pos, fmt.Sprintf("%s through its %s", label, param), operandsExcept(operands, param))
		}
	}
}

func allOperands(operands map[string][]ast.Expr) []ast.Expr {
	var all []ast.Expr
	for _, name := range sortedKeys(operands) {
		all = append(all, operands[name]...)
	}
	return all
}

func operandsExcept(operands map[string][]ast.Expr, except string) []ast.Expr {
	var rest []ast.Expr
	for _, name := range sortedKeys(operands) {
		if name != except {
			rest = append(rest, operands[name]...)
		}
	}
	return rest
}

// changes records that the code at pos can change what e is bound to: a
// failure of each of the function's parameters e can come from, and a
// write of global state for each package-level variable. via is the chain
// when the change is in a function the code calls.
func (j *judge) changes(e ast.Expr, cause string, pos token.Pos, via []string) {
	for _, o := range sortedOrigins(j.Flows.of(e)) {
		switch o.Kind {
		case originParam:
			if name, ok := j.Params[o.Var]; ok {
				j.reached(AspectArgumentChanging, name, cause, pos, via)
			}
		case originGlobal:
			if j.Init && o.Var.Pkg() == j.Pass.Pkg {
				continue
			}
			j.Written[o.Var] = true
			j.reached(AspectAmbientWrite, "", fmt.Sprintf("%s, which holds what %s.%s holds: global-state", cause, o.Var.Pkg().Path(), o.Var.Name()), pos, via)
		case originUnknown:
			j.reached(AspectAmbientWrite, "", cause+", which may hold anything", pos, via)
		case originLiteral, originFunc, originFresh:
		}
	}
}

func (j *judge) identity(e ast.Expr, cause string, pos token.Pos, via []string) {
	for _, o := range sortedOrigins(j.Flows.of(e)) {
		if o.Kind != originParam {
			continue
		}
		if name, ok := j.Params[o.Var]; ok {
			j.reached(AspectIdentityReading, name, cause, pos, via)
		}
	}
}

// reached records a failure the code at pos reaches: its own when via is
// empty; otherwise each of the first function of via's own failures, and
// one for each aspect and parameter of those it reaches through others, by
// the shortest chain, which bounds what each function's verdict holds.
func (j *judge) reached(aspect Aspect, param, cause string, pos token.Pos, via []string) {
	if len(via) == 0 {
		j.own(aspect, param, cause, pos)
		return
	}
	at := j.at(pos)
	key := []string{string(aspect), param, "via", via[0]}
	if len(via) == 1 {
		key = append(key, cause)
	}
	j.add(strings.Join(key, "|"),
		Failure{Aspect: aspect, Parameter: param, Cause: cause, Position: at, Via: slices.Clone(via)})
}

// runsCode judges a call-site that runs code e supplies. Code a parameter
// supplies is the caller's: the parameter is code-running, and the check
// asks nothing more of it. Code a function literal, a declared function
// or a value the code builds supplies is code the check reads. Code that
// any other value supplies the check can't settle. args are what the
// call-site passes that code.
func (j *judge) runsCode(e ast.Expr, pos token.Pos, what string, args []ast.Expr) {
	settledByCaller := true
	for _, o := range sortedOrigins(j.Flows.of(e)) {
		switch o.Kind {
		case originParam:
			if name, ok := j.Params[o.Var]; ok && maySupplyCode(o.Var.Type()) {
				j.CodeRunning[name] = true
			}
		case originGlobal, originUnknown:
			j.unsettled(pos, what+" runs code from a value the check can't trace", args)
			return
		case originFresh:
			settledByCaller = false
		case originLiteral, originFunc:
		}
	}
	if settledByCaller {
		return
	}
	for _, a := range args {
		j.changes(a, what+" may change what it is passed", pos, nil)
		j.identity(a, what+" may read the identity of what it is passed", pos, nil)
	}
}

// maySupplyCode reports whether a value of t can carry code a call through
// it could run: whether it is or reaches a func, an interface or a value of
// a type parameter.
func maySupplyCode(t types.Type) bool {
	return supplies(t, map[types.Type]bool{})
}

func supplies(t types.Type, seen map[types.Type]bool) bool {
	if seen[t] {
		return false
	}
	seen[t] = true
	switch u := types.Unalias(t).(type) {
	case *types.Named:
		return supplies(u.Underlying(), seen)
	case *types.Basic:
		return false
	case *types.Pointer:
		return supplies(u.Elem(), seen)
	case *types.Slice:
		return supplies(u.Elem(), seen)
	case *types.Array:
		return supplies(u.Elem(), seen)
	case *types.Chan:
		return supplies(u.Elem(), seen)
	case *types.Map:
		return supplies(u.Key(), seen) || supplies(u.Elem(), seen)
	case *types.Struct:
		return slices.ContainsFunc(structFields(u), func(v *types.Var) bool { return supplies(v.Type(), seen) })
	default:
		return true
	}
}

func structFields(s *types.Struct) []*types.Var {
	fields := make([]*types.Var, 0, s.NumFields())
	for field := range s.Fields() {
		fields = append(fields, field)
	}
	return fields
}

// unsettled records code the check can't settle: it might read or write
// anything, show any platform-variance, and change or compare by identity
// anything passed to it.
func (j *judge) unsettled(pos token.Pos, what string, args []ast.Expr) {
	cause := what
	j.own(AspectAmbientRead, "", cause, pos)
	j.own(AspectAmbientWrite, "", cause, pos)
	j.own(AspectWithinRunPlatformVariance, "", cause, pos)
	for _, a := range args {
		j.changes(a, cause, pos, nil)
		j.identity(a, cause, pos, nil)
	}
}

// inherit takes in the failures of a function the code at pos calls,
// whose verdict is v: each failure of items (1), (2), (4) and (5) once per
// aspect, and each failure of item (3) for each of the function's own
// parameters an operand of the failing parameter can come from. operands
// maps the callee's parameters to what the call passes them.
func (j *judge) inherit(callee string, pos token.Pos, v Verdict, operands map[string][]ast.Expr, called bool) {
	failures := slices.Clone(v.Failures)
	sortFailures(failures)
	for _, f := range failures {
		via := append([]string{callee}, f.Via...)
		switch f.Aspect {
		case AspectArgumentChanging:
			if called {
				j.eachOperand(operands[f.Parameter], func(e ast.Expr) { j.changes(e, f.Cause, pos, via) })
			}
		case AspectIdentityReading:
			if called {
				j.eachOperand(operands[f.Parameter], func(e ast.Expr) { j.identity(e, f.Cause, pos, via) })
			}
		case AspectAmbientRead, AspectAmbientWrite, AspectWithinRunPlatformVariance, AspectForeignCode:
			j.reached(f.Aspect, "", f.Cause, pos, via)
		}
	}
	if called {
		j.inheritCodeRunning(callee, pos, v, operands)
	}
}

func (j *judge) eachOperand(operands []ast.Expr, judgeOne func(ast.Expr)) {
	for _, e := range operands {
		judgeOne(e)
	}
}

// inheritCodeRunning judges what a call passes to each parameter through
// which the callee runs code.
func (j *judge) inheritCodeRunning(callee string, pos token.Pos, v Verdict, operands map[string][]ast.Expr) {
	for _, param := range v.CodeRunningParameters {
		for _, e := range operands[param] {
			j.runsCode(e, pos, fmt.Sprintf("%s runs code through its %s", callee, param), operandsExcept(operands, param))
		}
	}
}

// reach takes in the verdict on fn, a function the code at pos calls or
// takes as a value; operands is nil for a value taken.
func (j *judge) reach(fn *types.Func, pos token.Pos, operands map[string][]ast.Expr, called bool) {
	if recv := fn.Signature().Recv(); recv != nil && isDynamicReceiver(recv.Type()) {
		return
	}
	j.Reached[fn] = true
	v, ok := j.Lookup(fn)
	if !ok {
		j.own(AspectForeignCode, "", fn.FullName()+" has no Go body the check can read", pos)
		return
	}
	j.inherit(fn.FullName(), pos, v, operands, called)
}

func sortedOrigins(set originSet) []origin {
	origins := make([]origin, 0, len(set))
	for o := range set {
		origins = append(origins, o)
	}
	sort.Slice(origins, func(a, b int) bool {
		return originKey(origins[a]) < originKey(origins[b])
	})
	return origins
}

func originKey(o origin) string {
	key := string(o.Kind)
	switch {
	case o.Var != nil:
		key += fmt.Sprintf("|%d|%s", o.Var.Pos(), o.Var.Name())
	case o.Lit != nil:
		key += fmt.Sprintf("|%d", o.Lit.Pos())
	case o.Func != nil:
		key += "|" + o.Func.FullName()
	}
	return key
}

// unreadable records syntax the check doesn't classify.
func (j *judge) unreadable(n ast.Node) {
	j.unsettled(n.Pos(), fmt.Sprintf("syntax the check doesn't classify (%T)", n), nil)
}
