package provenpurity

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/ianflanagan1/code-rulebook/gocatalog"
)

// judge reads one function's code, or one piece of a package's global
// initialization code, and collects what fails it.
type judge struct {
	Pass    *analysis.Pass
	Catalog gocatalog.Catalog
	Flows   *flows
	// Params names the function's own parameters, its receiver as "this".
	Params map[*types.Var]string
	// Lookup gives the verdict on a function the code reaches, other than by a
	// call that names it, and LookupCalled that on one it so calls.
	Lookup       func(fn *types.Func) (Verdict, bool)
	LookupCalled func(fn *types.Func) (Verdict, bool)
	// Variables is what it asks of package-level variables.
	Variables variables
	// Selected reports whether the build selects what a name denotes: a
	// declaration of the project's own that a build constraint chooses.
	Selected func(obj types.Object) bool
	// Phase is when the code being judged runs: in global initialization
	// code, assigning the package's own variables is initialization.
	Phase phase
	// Fillings holds what a function that names one of its package's own
	// variables fails, for how global initialization code fills it.
	Fillings map[*types.Var][]Failure

	Failures []Failure
	// Seen maps each failure's key to its place in Failures.
	Seen        map[string]int
	CodeRunning keySet[string]
	// ResultRunning names each parameter that the code runs code of what its
	// code gives back through.
	ResultRunning keySet[string]
	// Gives is what the verdict says by that name.
	Gives GivenCode
	// DeeplyChanged names each parameter that the code can change other
	// than in the storage that the parameter itself refers to.
	DeeplyChanged keySet[string]
	// FilledOtherwise names each parameter in whose storage the code can put
	// a value that can carry code and that none of the arguments holds.
	FilledOtherwise keySet[string]
	// Converting names the type parameters whose values the judge takes the
	// function's code to put in an interface, from where it can take a value
	// of another type that it holds as one of these.
	Converting keySet[string]
	// Steady holds each of the function's own parameters that its code
	// never assigns, but a part of itself, or takes the address of, so that
	// the parameter refers to what the argument does throughout, or to
	// storage that append made.
	Steady  keySet[*types.Var]
	Written places
	// Lets is what the code lets out of the package's own variables.
	Lets lets
	// Ran holds the key of each function the code has been judged to run
	// on a value with operands, so that each is taken in once.
	Ran keySet[runKey]
	// RanAll holds what running each set of functions takes in, by its key.
	RanAll  map[string]ran
	Reached keySet[*types.Func]
	// Judged holds the key of each change or identity read already
	// recorded, so that code that reaches one many ways judges it once.
	Judged    keySet[string]
	Positions map[token.Pos]string
	Types     *typeCache
	// StoredIn holds each piece of storage that storesIn has judged.
	StoredIn keySet[origin]
	// ConvertedParameters holds the name of each of the function's type
	// parameters whose values its code can put in an interface.
	ConvertedParameters keySet[string]
	// Shares lists each string that the code makes of bytes it has another
	// way, and SharedParameters holds the name of each of the function's
	// parameters that one can share the bytes of.
	Shares           []share
	SharedParameters keySet[string]
	// Changed lists, for each piece of storage, where the code changes it, and
	// Handed is what the code hands to code that the check doesn't read.
	Changed map[origin][]token.Pos
	Handed  originSet
	// Loop holds each statement that declares a loop's variables.
	Loop keySet[*ast.AssignStmt]
}

func newJudge(pass *analysis.Pass, catalog gocatalog.Catalog, fl *flows, lookup func(*types.Func) (Verdict, bool), variables variables, selected func(types.Object) bool, typeCache *typeCache) *judge {
	return &judge{
		Pass: pass, Catalog: catalog, Flows: fl, Params: map[*types.Var]string{},
		Lookup: unnamedLookup(lookup), LookupCalled: lookup, Variables: variables, Selected: selected, Phase: phaseRun, Fillings: nil,
		Failures: nil, Seen: map[string]int{}, CodeRunning: keySet[string]{}, ResultRunning: keySet[string]{}, Gives: GivesNoActingCode,
		DeeplyChanged: keySet[string]{}, FilledOtherwise: keySet[string]{}, Converting: keySet[string]{}, Steady: keySet[*types.Var]{},
		Written: places{}, Lets: newLets(), Ran: keySet[runKey]{}, RanAll: map[string]ran{}, Reached: keySet[*types.Func]{},
		Judged: keySet[string]{}, Positions: map[token.Pos]string{}, Types: typeCache,
		StoredIn: keySet[origin]{}, ConvertedParameters: keySet[string]{},
		Shares: nil, SharedParameters: keySet[string]{}, Changed: map[origin][]token.Pos{}, Handed: originSet{}, Loop: keySet[*ast.AssignStmt]{},
	}
}

// nameParams records the names of the function's own parameters.
func (j *judge) nameParams(recv *ast.FieldList, typ *ast.FuncType) {
	for _, name := range fieldNames(recv) {
		if v, ok := j.Pass.TypesInfo.Defs[name].(*types.Var); ok {
			j.Params[v] = gocatalog.Receiver
		}
	}
	for _, name := range fieldNames(typ.Params) {
		if v, ok := j.Pass.TypesInfo.Defs[name].(*types.Var); ok && name.Name != "_" {
			j.Params[v] = name.Name
		}
	}
}

// steadyParams records which of the function's own parameters body never
// assigns or takes the address of, other than to assign a slice a part of
// itself, or what append gives from that, which refers to the storage that
// the argument does, or to storage that append made.
func (j *judge) steadyParams(body ast.Node) {
	for v := range j.Params {
		j.Steady.add(v)
	}
	if body == nil {
		return
	}
	ast.Inspect(body, func(n ast.Node) bool {
		for i, e := range rebinds(n) {
			if v, ok := namedVariable(j.Pass.TypesInfo, e); ok && !j.reslices(n, i, v) {
				delete(j.Steady, v)
			}
		}
		return true
	})
}

// reslices reports whether n assigns its i'th operand, v, a part of v, or
// what append gives from one.
func (j *judge) reslices(n ast.Node, i int, v *types.Var) bool {
	s, ok := n.(*ast.AssignStmt)
	if !ok || s.Tok != token.ASSIGN || len(s.Lhs) != len(s.Rhs) {
		return false
	}
	rhs := ast.Unparen(s.Rhs[i])
	if call, ok := rhs.(*ast.CallExpr); ok {
		b, isBuiltin := calleeOf(j.Pass.TypesInfo, call).(*types.Builtin)
		if !isBuiltin || b.Name() != "append" || len(call.Args) == 0 {
			return false
		}
		rhs = call.Args[0]
	}
	part, ok := namedVariable(j.Pass.TypesInfo, j.whole(rhs))
	return ok && part == v
}

// whole is the slice that e is a part of, through any number of slicing
// expressions, or e itself.
func (j *judge) whole(e ast.Expr) ast.Expr {
	x, ok := ast.Unparen(e).(*ast.SliceExpr)
	if !ok {
		return e
	}
	if _, isSlice := coreType(j.Pass.TypesInfo.TypeOf(x.X)).(*types.Slice); !isSlice {
		return e
	}
	return j.whole(x.X)
}

// namedVariable gives the variable that e is a name of.
func namedVariable(info *types.Info, e ast.Expr) (*types.Var, bool) {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return nil, false
	}
	v, ok := info.Uses[id].(*types.Var)
	if !ok {
		return nil, false
	}
	return v, true
}

// rebinds lists what n can bind to another value: what it assigns, and
// what it takes the address of, through which code can assign it.
func rebinds(n ast.Node) []ast.Expr {
	switch n := n.(type) {
	case *ast.AssignStmt:
		return n.Lhs
	case *ast.RangeStmt:
		return []ast.Expr{n.Key, n.Value}
	case *ast.IncDecStmt:
		return []ast.Expr{n.X}
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			return []ast.Expr{n.X}
		}
	}
	return nil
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
	shallow := j.shallowChanged(failures)
	argumentFilled := slices.DeleteFunc(slices.Clone(shallow), func(param string) bool { return j.FilledOtherwise.has(param) })
	return Verdict{Failures: failures, CodeRunningParameters: sortedKeys(j.CodeRunning), ResultRunningParameters: sortedKeys(j.ResultRunning), ShallowChangedParameters: shallow, ArgumentFilledParameters: argumentFilled, Gives: j.Gives, ConvertedTypeParameters: sortedKeys(j.ConvertedParameters), SharedParameters: sortedKeys(j.SharedParameters)}
}

// shallowChanged lists the parameters that failures name as changed and
// that the code changes only in the storage that each refers to itself.
// Code with no Go body to read can change anything it is passed, so where
// the function reaches any, it lists none.
func (j *judge) shallowChanged(failures []Failure) []string {
	if slices.ContainsFunc(failures, func(f Failure) bool { return f.Aspect == AspectForeignCode }) {
		return nil
	}
	return slices.DeleteFunc(changedParameters(Verdict{Failures: failures, CodeRunningParameters: nil, ResultRunningParameters: nil, ShallowChangedParameters: nil, ArgumentFilledParameters: nil, Gives: GivesNoActingCode, ConvertedTypeParameters: nil, SharedParameters: nil}), func(param string) bool {
		return j.DeeplyChanged.has(param)
	})
}

func sortFailures(failures []Failure) {
	slices.SortStableFunc(failures, compareFailures)
}

// compareFailures orders failures by aspect, then parameter, then the
// length of their chain, shortest first, then position, cause and chain, so
// that of two failures only identical ones tie.
func compareFailures(a Failure, b Failure) int {
	return cmp.Or(
		cmp.Compare(aspectIndex(a.Aspect), aspectIndex(b.Aspect)),
		strings.Compare(a.Parameter, b.Parameter),
		cmp.Compare(len(a.Via), len(b.Via)),
		strings.Compare(a.Position, b.Position),
		strings.Compare(a.Cause, b.Cause),
		slices.Compare(a.Via, b.Via),
	)
}

func aspectIndex(a Aspect) int {
	return slices.Index(allAspects(), a)
}

func (j *judge) at(pos token.Pos) string {
	at, ok := j.Positions[pos]
	if !ok {
		at = j.Pass.Fset.Position(pos).String()
		j.Positions[pos] = at
	}
	return at
}

// first reports whether the change or identity read that kind, e, cause,
// pos and through give hasn't been judged yet, and marks it judged.
func (j *judge) first(kind string, e ast.Expr, cause string, pos token.Pos, through route) bool {
	key := strings.Join([]string{kind, exprKey(e), cause, strconv.Itoa(int(pos)), strings.Join(through.Via, ">"), strings.Join(through.Uncataloged.Named, ","), strings.Join(through.Uncataloged.Held, ",")}, "|")
	if j.Judged.has(key) {
		return false
	}
	j.Judged.add(key)
	return true
}

// add records a failure once under key. Of the failures met under one key,
// the one that sorts first stands, which is one with the shortest chain:
// keeping the first one met instead lets a chain around a cycle of calls
// grow each round, so the fixed point is never reached. The one that stands
// gets the functions outside the catalog that every one met goes through.
func (j *judge) add(key string, f Failure) {
	i, seen := j.Seen[key]
	if !seen {
		j.Seen[key] = len(j.Failures)
		j.Failures = append(j.Failures, f)
		return
	}
	kept := j.Failures[i]
	stands := kept
	if compareFailures(f, kept) < 0 {
		stands = f
	}
	j.Failures[i] = Failure{
		Aspect: stands.Aspect, Parameter: stands.Parameter, Cause: stands.Cause,
		Position: stands.Position, Via: stands.Via,
		Uncataloged: kept.Uncataloged.with(f.Uncataloged),
	}
}

// union lists, in order and each once, the names in a and in b.
func union(a []string, b []string) []string {
	names := slices.Concat(a, b)
	slices.Sort(names)
	return slices.Compact(names)
}

// route is how the code at a position reaches a failure in a function it
// calls, takes or builds: the functions it goes through, outermost first,
// and the functions of the standard library with no catalog entry through
// which it, or a failure it stands for, goes.
type route struct {
	Via         []string
	Uncataloged Uncataloged
}

// direct is the route to a failure of the code's own.
func direct() route {
	return route{Via: nil, Uncataloged: noUncataloged()}
}

func (j *judge) own(aspect Aspect, param string, cause string, pos token.Pos) {
	j.ownThrough(aspect, param, cause, pos, noUncataloged())
}

// ownThrough records a failure at the code's own call of the one function
// uncataloged names, a function of the standard library with no catalog
// entry, or of the code's own operation where uncataloged is empty.
func (j *judge) ownThrough(aspect Aspect, param string, cause string, pos token.Pos, uncataloged Uncataloged) {
	at := j.at(pos)
	j.add(strings.Join([]string{string(aspect), param, cause, at}, "|"),
		Failure{Aspect: aspect, Parameter: param, Cause: cause, Position: at, Via: nil, Uncataloged: uncataloged})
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
	j.opDeclared(name, pos, passed{Operands: operands, Declared: nil, Code: anywhere(codeInWhole), Passing: passesAsWritten}, subject, "")
}

// opDeclared is op for an operation whose parameters have declared types,
// as a predeclared function's do. why ends the cause of a failure on an
// ambient effect.
func (j *judge) opDeclared(name string, pos token.Pos, call passed, subject string, why string) {
	o, ok := j.Catalog.Operations[name]
	if !ok {
		j.unsettled(pos, "an operation with no catalog entry, "+name, allOperands(call.Operands))
		return
	}
	j.opEntry(o, name+subject, pos, call, why)
}

// opEntry is opDeclared of an operation that the catalog says o of, which the
// causes of its failures call label.
func (j *judge) opEntry(o gocatalog.Operation, label string, pos token.Pos, call passed, why string) {
	shown := j.shown(call)
	for _, effect := range o.AmbientReads {
		if !shown(o.EffectFreeWhen[effect]) {
			j.own(AspectMutableAmbientRead, "", fmt.Sprintf("%s reads %s%s", label, effect, why), pos)
		}
	}
	for _, effect := range o.AmbientWrites {
		if !shown(o.EffectFreeWhen[effect]) {
			j.own(AspectAmbientWrite, "", fmt.Sprintf("%s writes %s%s", label, effect, why), pos)
		}
	}
	for _, variance := range o.WithinRunPlatformVariances {
		j.own(AspectWithinRunPlatformVariance, "", fmt.Sprintf("%s shows %s within one run", label, variance), pos)
	}
	j.opParams(o, label, pos, call)
}

// opParams judges what an operation does with each operand: changes it,
// reads its identity or runs code it supplies.
func (j *judge) opParams(o gocatalog.Operation, label string, pos token.Pos, call passed) {
	operands := call.Operands
	// An operation of the syntax or a predeclared function changes only what
	// its operand is, never what that reaches further, and reads the identity
	// only of what comparedIn lists.
	for _, param := range o.ArgumentChanging {
		for _, e := range operands[param] {
			j.changesDirectly(e, fmt.Sprintf("%s changes what its %s is bound to", label, param), pos, direct())
			j.storesByOperation(o.Name, e, pos, operandsExcept(operands, param))
		}
	}
	for _, param := range identityRead(o, j.shown(call)) {
		for _, e := range operands[param] {
			j.identityIn(j.comparedIn(o.Name, e), e, fmt.Sprintf("%s reads the identity of its %s%s", label, param, j.sentinelAdvice(operands)), pos, direct())
		}
	}
	// A call of a func value runs the declared functions it can be with its
	// arguments in place, which funcValueCall judges.
	with := runsWithAnyOperand
	if o.Name == opFuncValueCall {
		with = runsWithArgumentsInPlace
	}
	for _, param := range o.CodeRunning {
		for _, e := range operands[param] {
			j.runsCode(e, pos, fmt.Sprintf("%s runs code through its %s", label, param), with, call.Code, operandsExcept(operands, param))
		}
	}
}

// comparedIn lists, in order, every place that what operation, one of the
// syntax or a predeclared function, compares by identity in its operand e can
// come from. That is only what e is, never what it reaches further, unless e
// is a map: no operation compares a map itself, so one that reads a map's
// identity compares the keys it holds. The flows don't tell a map's keys from
// its elements, so those count too. A reread of addresses as numbers reads
// the identity of what the storage that e points to holds.
func (j *judge) comparedIn(operation string, e ast.Expr) []origin {
	if operation == opIdentityReread || mayBeMap(j.Pass.TypesInfo.TypeOf(e)) {
		return j.Flows.origins(e)
	}
	return j.Flows.referred(e)
}

// mayBeMap reports whether an operand of type t that an operation compares
// by identity can be a map. One whose types the check can't list can't be:
// all that an operation that takes it does is compare it, or find it as a
// key, which Go lets no code do with a map.
func mayBeMap(t types.Type) bool {
	underlying, ok := underlyingTypes(t)
	return ok && slices.ContainsFunc(underlying, func(u types.Type) bool {
		_, isMap := u.(*types.Map)
		return isMap
	})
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

// changes records that the code at pos can change what e is bound to, or
// what a function literal that e gives gives when it is called: a
// failure of each of the function's parameters e can come from, and a
// write of global state for each package-level variable. through is the
// route when the change is in a function the code calls.
func (j *judge) changes(e ast.Expr, cause string, pos token.Pos, through route) {
	origins := j.Flows.yielded(e)
	j.changesIn(origins, e, cause, pos, through)
	j.storesIn(origins, e, pos)
}

// changesDirectly is changes of only the storage that what e gives refers
// to itself, not of what that refers to in turn.
func (j *judge) changesDirectly(e ast.Expr, cause string, pos token.Pos, through route) {
	origins := j.Flows.referred(e)
	param, isSteady := j.steadyParam(e)
	for _, o := range origins {
		if name, ok := j.Params[o.Var]; ok && o.Kind == originParam && (!isSteady || o.Var != param) {
			j.DeeplyChanged.add(name)
		}
	}
	j.changesOnly(origins, e, cause, pos, through)
}

// steadyParam gives the parameter that e names, or that e is a part of
// through slicing, where the function never binds it to another value but
// a part of itself, so that e refers to what its argument does, or to
// storage that the function made.
func (j *judge) steadyParam(e ast.Expr) (*types.Var, bool) {
	v, ok := namedVariable(j.Pass.TypesInfo, j.whole(e))
	if !ok || !j.Steady.has(v) {
		return nil, false
	}
	return v, true
}

// changesIn is changes of e where what it changes can come from origins,
// and what those refer to in turn.
func (j *judge) changesIn(origins []origin, e ast.Expr, cause string, pos token.Pos, through route) {
	for _, o := range origins {
		if name, ok := j.Params[o.Var]; ok && o.Kind == originParam {
			j.DeeplyChanged.add(name)
		}
	}
	j.changesOnly(origins, e, cause, pos, through)
}

// changesOnly is changes of e where what it changes can come from origins,
// whichever of the parameters' storage that is.
func (j *judge) changesOnly(origins []origin, e ast.Expr, cause string, pos token.Pos, through route) {
	if !j.first("changes", e, cause, pos, through) {
		return
	}
	j.changesStorage(origins, pos)
	for _, o := range origins {
		switch o.Kind {
		case originParam:
			if name, ok := j.Params[o.Var]; ok {
				j.reached(AspectArgumentChanging, name, cause, pos, through)
			}
		case originGlobal:
			j.changesGlobal(o.Var, cause, pos, through)
		case originUnknown:
			j.reached(AspectAmbientWrite, "", cause+", which may hold anything", pos, through)
		case originLiteral, originFunc, originFresh, originLocal, originCopy, originTyped, originUntold, originGiven:
		}
	}
}

// changesGlobal records that the code at pos can change what the
// package-level variable v holds, other than in its package's global
// initialization code.
func (j *judge) changesGlobal(v *types.Var, cause string, pos token.Pos, through route) {
	if j.Phase == phaseInitialization && v.Pkg() == j.Pass.Pkg {
		return
	}
	j.Written.add(j.Pass.Fset, v, pos)
	j.reached(AspectAmbientWrite, "", fmt.Sprintf("%s, which holds what %s.%s holds: global-state", cause, v.Pkg().Path(), v.Name()), pos, through)
}

func (j *judge) identity(e ast.Expr, cause string, pos token.Pos, through route) {
	j.identityIn(j.Flows.yielded(e), e, cause, pos, through)
}

// identityIn is identity of e where what its identity is of can come from
// origins.
func (j *judge) identityIn(origins []origin, e ast.Expr, cause string, pos token.Pos, through route) {
	if !j.first("identity", e, cause, pos, through) {
		return
	}
	for _, o := range origins {
		if o.Kind != originParam {
			continue
		}
		if name, ok := j.Params[o.Var]; ok {
			j.reached(AspectIdentityReading, name, cause, pos, through)
		}
	}
}

// reached records a failure the code at pos reaches: its own when through
// goes through no function; otherwise each of the first function's own
// failures, and one for each aspect and parameter of those it reaches
// through others, by the shortest chain, which bounds what each function's
// verdict holds.
func (j *judge) reached(aspect Aspect, param string, cause string, pos token.Pos, through route) {
	via := through.Via
	if len(via) == 0 {
		j.ownThrough(aspect, param, cause, pos, through.Uncataloged)
		return
	}
	at := j.at(pos)
	key := []string{string(aspect), param, "via", via[0], "cataloged"}
	if !through.Uncataloged.None() {
		key[len(key)-1] = "uncataloged"
	}
	if len(via) == 1 {
		key = append(key, cause)
	}
	j.add(strings.Join(key, "|"), Failure{
		Aspect: aspect, Parameter: param, Cause: cause, Position: at,
		Via: slices.Clone(via), Uncataloged: through.Uncataloged.with(noUncataloged()),
	})
}

// runsCode judges a call-site that runs code e supplies. Only code that a
// parameter supplies through a part of it declared as an interface, a func
// or a type parameter is the caller's: the parameter is code-running, and
// the check asks nothing more of that code. Every other code e can supply
// is the function's own, run on e with any of the call's operands: the
// methods of each type e's value is or reaches, where code.In is
// codeInWhole; those of each type that the code has a value there as, and of
// each that the declared type of a variable it can come from reaches, that
// an interface there can hold, unless code.Receiver == receiverAsPassed; of those methods, only
// the ones code.Method can run, where it is set; and each declared function
// e can be, where with is runsWithAnyOperand. What a method of a value the
// code builds does to the value alone is taken in where it is built, and what a function literal e can be does to its
// parameters the flows bind to the call's operands. Code of a value that a
// callee built, of a type the check can't tell, may do anything to args.
// Code that any other value supplies the check can't settle. what names the call-site, for a
// cause, and args are what it passes that code.
func (j *judge) runsCode(e ast.Expr, pos token.Pos, what string, with runsWith, code supplied, args []ast.Expr) {
	operands := distinct(append([]ast.Expr{e}, args...))
	// The first cause met stands for the others, as add keeps one failure
	// for each key.
	if !j.firstRun("code|"+with.key()+code.key(), pos, e, operands) {
		return
	}
	j.runsCodeFrom(j.Flows.origins(e), j.Pass.TypesInfo.TypeOf(e), e, pos, what, with, code, args)
}

// runsCodeFrom is runsCode of e where what supplies the code comes from
// origins, and holder is the type of the value that holds it.
func (j *judge) runsCodeFrom(origins []origin, holder types.Type, e ast.Expr, pos token.Pos, what string, with runsWith, code supplied, args []ast.Expr) {
	operands := distinct(append([]ast.Expr{e}, args...))
	if code.In == codeInWhole {
		j.runsMethods(j.concrete(holder), code, pos, e, operands)
	}
	j.letOutToCodeOf(e, origins, operands, pos)
	through := j.convertibleThrough(origins, j.Types.reached(holder), code)
	if code.Receiver == receiverAnyValue {
		j.runsTyped(origins, through, code, pos, e, operands)
	}
	for _, o := range origins {
		switch o.Kind {
		case originParam, originCopy:
			j.supplies(o.Var)
			j.runsConverted(o.Var.Type(), through, code, pos, e, operands)
		case originGlobal:
			j.unsettledWith(pos, fmt.Sprintf("%s, from what %s.%s holds, which the check can't trace", what, o.Var.Pkg().Path(), o.Var.Name()), j.Variables.DeclareConstant(o.Var), args)
			return
		case originUnknown:
			j.unsettled(pos, what+", from a value the check can't trace", args)
			return
		case originLocal:
			j.runsConverted(o.Var.Type(), through, code, pos, e, operands)
		case originFunc:
			if with == runsWithAnyOperand {
				j.runs(j.groupOf([]*types.Func{o.Func}), pos, e, operands, boundToEvery)
			}
		case originGiven:
			j.suppliesGiven(o.Var)
		case originLiteral, originFresh, originTyped, originUntold:
		}
	}
	j.runsUnnamed(origins, holder, code, pos, what, args)
	if slices.ContainsFunc(origins, func(o origin) bool { return o.Kind == originUntold }) {
		j.mayChangeAll(args, what, pos)
	}
}

// convertibleThrough lists the interfaces and type parameters through which
// the code can have converted what a variable holds to where a call-site
// runs code: those of reached, what the type of the value it runs code on
// reaches, and those that each type that the variables of origins can hold
// there reaches in turn, since such a value can call what it holds. It lists
// none where code.Receiver == receiverAsPassed.
func (j *judge) convertibleThrough(origins []origin, reached reachedTypes, code supplied) []types.Type {
	if code.Receiver == receiverAsPassed || len(reached.Dynamic) == 0 {
		return nil
	}
	var held []*types.Named
	for _, o := range origins {
		if fromVariable(o) || o.Kind == originLocal {
			held = append(held, j.concrete(o.Var.Type())...)
		}
		if o.Kind == originTyped {
			held = append(held, j.concrete(o.Type)...)
		}
	}
	return j.heldThrough(reached.Dynamic, held)
}

// heldThrough lists first and every interface and type parameter that a
// type of held reaches, where one of those listed can hold a value of that
// type, found once for each pair of lists.
func (j *judge) heldThrough(first []types.Type, held []*types.Named) []types.Type {
	key := j.Types.listKey(first, held)
	if dynamic, ok := j.Types.Through[key]; ok {
		return dynamic
	}
	dynamic := slices.Clone(first)
	taken := keySet[*types.Named]{}
	for i := 0; i < len(dynamic); i++ {
		for _, named := range held {
			if !taken.has(named) && j.Types.mayHold(dynamic[i], named) {
				taken.add(named)
				dynamic = append(dynamic, j.Types.reached(named).Dynamic...)
			}
		}
	}
	// Clipped, so that a caller that appends to the list copies it rather
	// than writing into the one kept here.
	dynamic = slices.Clip(dynamic)
	j.Types.Through[key] = dynamic
	return dynamic
}

// fromVariable reports whether a value from o comes from what a parameter
// or a package-level variable holds.
func fromVariable(o origin) bool {
	return o.Kind == originParam || o.Kind == originCopy
}

// supplies records that code run where a value of v can be, or be what
// it reaches, is code v's value supplies: where v is one of the function's
// own parameters, and its declared type reaches code its caller supplies,
// that parameter is code-running.
func (j *judge) supplies(v *types.Var) {
	if name, ok := j.Params[v]; ok && maySupplyCode(v.Type()) {
		j.CodeRunning.add(name)
	}
}

// mayChangeAll records that code the check can't name, which it reads
// elsewhere, may change or read the identity of each of args.
func (j *judge) mayChangeAll(args []ast.Expr, what string, pos token.Pos) {
	for _, a := range args {
		j.changes(a, what+", which may change what it is passed", pos, direct())
		j.identity(a, what+", which may read the identity of what it is passed", pos, direct())
	}
}

// runsConverted takes in, as code run on e, the methods of each type that
// declared, a parameter's declared type, reaches and that a call through
// one of dynamic, as convertibleThrough lists them, can run: the code
// converted a value of it there, so its methods are the ones its declared
// type writes. It takes in only those that code calls.
func (j *judge) runsConverted(declared types.Type, dynamic []types.Type, code supplied, pos token.Pos, e ast.Expr, operands []ast.Expr) {
	if len(dynamic) == 0 {
		return
	}
	for _, named := range j.concrete(declared) {
		if slices.ContainsFunc(dynamic, func(d types.Type) bool { return j.Types.mayHold(d, named) }) {
			j.runsMethods(j.concrete(named), code, pos, e, operands)
		}
	}
}

// mayHold is holdsValueOf(d, named), found once for each pair.
func (c *typeCache) mayHold(d types.Type, named *types.Named) bool {
	key := holdKey{Dynamic: d, Named: named}
	held, ok := c.Holds[key]
	if !ok {
		held = holdsValueOf(d, named)
		c.Holds[key] = held
	}
	return held
}

// holdKey is a pair that mayHold is asked of.
type holdKey struct {
	Dynamic types.Type
	Named   *types.Named
}

// holdsValueOf reports whether a value of d, an interface or a type
// parameter, can hold a value of named or of a pointer to it.
func holdsValueOf(d types.Type, named *types.Named) bool {
	iface, ok := types.Unalias(d).Underlying().(*types.Interface)
	if _, isParam := types.Unalias(d).(*types.TypeParam); isParam || !ok || iface.NumMethods() == 0 {
		return true
	}
	return types.Implements(named, iface) || types.Implements(types.NewPointer(named), iface)
}

// runsMethods takes in each method of each of named as code run on e, with
// any of operands as its arguments, of those that code calls.
func (j *judge) runsMethods(named []*types.Named, code supplied, pos token.Pos, e ast.Expr, operands []ast.Expr) {
	j.runs(j.methodsOfAll(named, code), pos, e, operands, boundToEvery)
}

// funcGroup is functions that code at one call-site can run, and a name for
// the group that no other has.
type funcGroup struct {
	Name  string
	Funcs []*types.Func
}

// groupOf is the group of fns.
func (j *judge) groupOf(fns []*types.Func) funcGroup {
	names := make([]string, 0, len(fns))
	for _, fn := range fns {
		names = append(names, j.Types.name(fn.Origin()))
	}
	return funcGroup{Name: strings.Join(names, ","), Funcs: fns}
}

// methodsOfAll is the group of the methods of each of named that code calls.
func (j *judge) methodsOfAll(named []*types.Named, code supplied) funcGroup {
	var name strings.Builder
	name.WriteString(code.methodKey())
	name.WriteByte('|')
	for _, n := range named {
		name.WriteString(j.Types.numberOf(n))
		name.WriteByte(',')
	}
	group, ok := j.Types.Groups[name.String()]
	if ok {
		return group
	}
	group = funcGroup{Name: name.String(), Funcs: nil}
	for _, n := range named {
		for _, fn := range j.methodsOf(n) {
			if code.calls(fn) {
				group.Funcs = append(group.Funcs, fn)
			}
		}
	}
	j.Types.Groups[group.Name] = group
	return group
}

// methodsOf lists the methods of named and of a pointer to it, its
// promoted ones among them, other than those of an interface it embeds,
// which the value it holds supplies, and those that isUncallable reports.
func (j *judge) methodsOf(named *types.Named) []*types.Func {
	if methods, ok := j.Types.Methods[named]; ok {
		return methods
	}
	methods := j.listMethods(named)
	j.Types.Methods[named] = methods
	return methods
}

// embeddedMethods lists the methods that named, or a pointer to it, has from
// interfaces it embeds, which what it holds there supplies.
func embeddedMethods(named *types.Named) []*types.Func {
	var methods []*types.Func
	for selection := range types.NewMethodSet(types.NewPointer(named)).Methods() {
		if fn, ok := selection.Obj().(*types.Func); ok && isInterfaceMethod(fn) {
			methods = append(methods, fn)
		}
	}
	return methods
}

func (j *judge) listMethods(named *types.Named) []*types.Func {
	var methods []*types.Func
	for selection := range types.NewMethodSet(types.NewPointer(named)).Methods() {
		fn, ok := selection.Obj().(*types.Func)
		if !ok || isDynamicReceiver(fn.Signature().Recv().Type()) {
			continue
		}
		if j.isUncallable(fn) {
			continue
		}
		methods = append(methods, fn)
	}
	return methods
}

// runs takes in the functions of group as code that the code at pos runs, or can run, on
// the value e, nil for none, with any of operands as each of their
// parameters, their receivers among them; once for each position, e and
// operands, and for no value once. It takes in one failure for each aspect
// that stands for all of theirs: the one that sorts first, by the route
// through its function, with the uncataloged names of every one. Since
// each of their parameters takes every operand, a change or an identity
// read by any of them is one of every operand, and code any of them runs
// through a parameter runs on every operand. bound says which of their
// parameters the operands are.
func (j *judge) runs(group funcGroup, pos token.Pos, e ast.Expr, all []ast.Expr, bound boundTo) {
	if len(group.Funcs) == 0 {
		return
	}
	operands := distinct(all)
	if len(group.Funcs) == 1 && isInterfaceMethod(group.Funcs[0]) {
		j.runsInterfaceMethod(group.Funcs[0], pos, operands)
		return
	}
	keyPos := pos
	if e == nil {
		keyPos = token.NoPos
	}
	if !j.firstRun(group.Name+"|"+bound.key(), keyPos, e, operands) {
		return
	}
	taken := j.ranAll(group, bound)
	j.takeIn(taken, pos, operands)
	if bound == boundToEvery && (taken.Runs == runsParameterCode || j.anyKeeps(group.Funcs)) {
		j.letOut(operands, pos)
	}
	if taken.Runs == runsParameterCode {
		j.runsCodeOfEach(operands, pos, taken.What, anywhere(taken.In))
	}
	if taken.RunsGiven == runsResultCode {
		j.runsGivenOfEach(operands, pos, taken.What, taken.In)
	}
}

// carries takes in what the functions of group, the methods of the type of
// value, do to it as their receiver, and the code they run through it, for
// code at pos that builds it. What else they reach, whoever runs one by name
// or puts the value in an interface answers for.
func (j *judge) carries(group funcGroup, pos token.Pos, value ast.Expr) {
	operands := []ast.Expr{value}
	if len(group.Funcs) == 0 || !j.firstRun(group.Name+"|carried", pos, value, operands) {
		return
	}
	taken := j.ranAll(group, boundToReceiver)
	toValue := map[Aspect]Failure{}
	for _, aspect := range []Aspect{AspectArgumentChanging, AspectIdentityReading} {
		if f, ok := taken.Stands[aspect]; ok {
			toValue[aspect] = f
		}
	}
	j.takeStanding(toValue, pos, operands)
	if taken.Runs == runsParameterCode {
		j.runsCodeOfEach(operands, pos, taken.What, anywhere(taken.In))
	}
	if taken.RunsGiven == runsResultCode {
		j.runsGivenOfEach(operands, pos, taken.What, taken.In)
	}
}

// runsCodeOfEach is runsCode of each of operands, with any of them.
func (j *judge) runsCodeOfEach(operands []ast.Expr, pos token.Pos, what string, code supplied) {
	for _, op := range operands {
		j.runsCode(op, pos, what, runsWithAnyOperand, code, operands)
	}
}

// runsInterfaceMethod takes in fn, a method of an interface that a method
// expression gave as a value, as code run with any of operands as the value
// it is called on, which supplies its code.
func (j *judge) runsInterfaceMethod(fn *types.Func, pos token.Pos, operands []ast.Expr) {
	code := supplied{In: codeInWhole, Method: fn, Receiver: receiverAnyValue}
	j.runsCodeOfEach(operands, pos, "a call of "+j.Types.name(fn)+" runs code through an interface value", code)
}

// isInterfaceMethod reports whether fn is a method of an interface, whose
// code the value it is called on supplies.
func isInterfaceMethod(fn *types.Func) bool {
	recv := fn.Signature().Recv()
	return recv != nil && isDynamicReceiver(recv.Type())
}

// anyKeeps reports whether any of fns can keep what it is passed.
func (j *judge) anyKeeps(fns []*types.Func) bool {
	return slices.ContainsFunc(fns, func(fn *types.Func) bool {
		v, ok := j.Lookup(fn.Origin())
		return !ok || keeps(v)
	})
}

// ran is what running a set of functions as code of one call-site takes in,
// wherever the call-site is.
type ran struct {
	// Stands holds, for each aspect, the failure that stands for all of
	// theirs.
	Stands map[Aspect]Failure
	// Runs is whether any of them runs code through its parameters, What
	// names the first that does, for a cause, and In is where that code can
	// be.
	Runs parameterRunning
	What string
	In   codeIn
	// RunsGiven is whether any of them runs code of what that code gives
	// back.
	RunsGiven resultRunning
	// Unread lists those with no verdict, and Selected those the build
	// selects, which fail the code at the call-site's position.
	Unread   []*types.Func
	Selected []*types.Func
}

// ranAll is what running the functions of group takes in: found once, since
// no verdict changes while the code is judged.
func (j *judge) ranAll(group funcGroup, bound boundTo) ran {
	key := group.Name + "|" + bound.key()
	if all, ok := j.RanAll[key]; ok {
		return all
	}
	all := newRan()
	for _, fn := range group.Funcs {
		all.take(j.ranOne(fn.Origin(), bound))
	}
	j.RanAll[key] = all
	return all
}

func newRan() ran {
	return ran{Stands: map[Aspect]Failure{}, Runs: runsNoParameterCode, What: "", In: codeInParts, RunsGiven: runsNoResultCode, Unread: nil, Selected: nil}
}

// take folds one into all.
func (all *ran) take(one ran) {
	for aspect, f := range one.Stands {
		foldStanding(all.Stands, aspect, f)
	}
	if one.Runs == runsParameterCode && all.Runs == runsNoParameterCode {
		all.Runs = runsParameterCode
		all.What = one.What
	}
	if one.In == codeInWhole {
		all.In = codeInWhole
	}
	if one.RunsGiven == runsResultCode {
		all.RunsGiven = runsResultCode
	}
	all.Unread = append(all.Unread, one.Unread...)
	all.Selected = append(all.Selected, one.Selected...)
}

// ranKey is a function run with its parameters bound as Bound says.
type ranKey struct {
	Func  *types.Func
	Bound boundTo
}

// ranOne is what running fn takes in, found once for each verdict on it.
func (j *judge) ranOne(fn *types.Func, bound boundTo) ran {
	j.Reached.add(fn)
	key := ranKey{Func: fn, Bound: bound}
	if one, ok := j.Types.Ran[key]; ok {
		return one
	}
	one := newRan()
	j.ranThrough(fn, &one, bound)
	j.Types.Ran[key] = one
	return one
}

// takeIn records each failure of taken that the code at pos reaches: one of
// argument-changing or identity-reading of each of operands.
func (j *judge) takeIn(taken ran, pos token.Pos, operands []ast.Expr) {
	for _, fn := range taken.Selected {
		j.op(opBuildSelectedUse, pos, nil, " of "+nameOf(fn))
	}
	for _, fn := range taken.Unread {
		j.ownThrough(AspectForeignCode, "", j.Types.name(fn)+" has no Go body the check can read", pos, j.heldUncataloged(fn))
	}
	j.takeStanding(taken.Stands, pos, operands)
}

// takeStanding is takeIn of the failures that stand for each aspect.
func (j *judge) takeStanding(stands map[Aspect]Failure, pos token.Pos, operands []ast.Expr) {
	for _, aspect := range allAspects() {
		f, ok := stands[aspect]
		if !ok {
			continue
		}
		through := route{Via: f.Via, Uncataloged: f.Uncataloged}
		switch aspect {
		case AspectArgumentChanging:
			j.eachOperand(operands, func(op ast.Expr) { j.changes(op, f.Cause, pos, through) })
		case AspectIdentityReading:
			j.eachOperand(operands, func(op ast.Expr) { j.identity(op, f.Cause, pos, through) })
		case AspectMutableAmbientRead, AspectAmbientWrite, AspectWithinRunPlatformVariance, AspectForeignCode:
			j.reached(aspect, "", f.Cause, pos, through)
		}
	}
}

// ranThrough folds fn into all: for each aspect, the failure of fn's verdict
// that sorts first, by the route through fn, with the uncataloged names of
// every one, and whether fn runs code through its parameters. Of the
// failures and the code-running parameters that belong to one parameter, it
// takes only those of a parameter bound names.
func (j *judge) ranThrough(fn *types.Func, all *ran, bound boundTo) {
	if j.Selected(fn) {
		all.Selected = append(all.Selected, fn)
	}
	uncataloged := j.heldUncataloged(fn)
	name := j.Types.name(fn)
	v, ok := j.Lookup(fn)
	if !ok {
		all.Unread = append(all.Unread, fn)
		return
	}
	for _, f := range v.Failures {
		if f.Parameter == "" || bound.takes(f.Parameter) {
			fold(all.Stands, throughCallee(name, f, uncataloged), f)
		}
	}
	running := slices.DeleteFunc(slices.Clone(v.CodeRunningParameters), func(param string) bool { return !bound.takes(param) })
	if len(running) == 0 {
		return
	}
	if all.Runs == runsNoParameterCode {
		all.Runs = runsParameterCode
		all.What = fmt.Sprintf("%s runs code through its %s", name, running[0])
	}
	if slices.ContainsFunc(v.ResultRunningParameters, bound.takes) {
		all.RunsGiven = runsResultCode
	}
	declared := declaredTypes(fn.Signature())
	if slices.ContainsFunc(running, func(param string) bool { return j.runsOnWhole(declared[param]) }) {
		all.In = codeInWhole
	}
}

// boundTo is which parameters of a function the code runs the operands of
// a call-site are.
type boundTo int

const (
	// boundToEvery is each parameter, the receiver among them: the code
	// can pass any operand as any argument.
	boundToEvery boundTo = iota
	// boundToReceiver is the receiver alone: the code builds the value
	// that a method of its type runs on, and whoever calls the method
	// passes its other arguments, at a call judged where it is made.
	boundToReceiver
)

// takes reports whether a parameter named param is one bound names.
func (b boundTo) takes(param string) bool {
	switch b {
	case boundToEvery:
		return true
	case boundToReceiver:
		return param == gocatalog.Receiver
	}
	return false
}

// key names bound in the key of a call-site.
func (b boundTo) key() string {
	switch b {
	case boundToEvery:
		return "every"
	case boundToReceiver:
		return "receiver"
	}
	return ""
}

// fold folds f, reached by the route through, into stands: the failure that
// sorts first stands for its aspect, with the uncataloged names of both.
func fold(stands map[Aspect]Failure, through route, f Failure) {
	foldStanding(stands, f.Aspect, Failure{Aspect: f.Aspect, Parameter: "", Cause: f.Cause, Position: "", Via: through.Via, Uncataloged: through.Uncataloged})
}

// foldStanding folds candidate, a failure of aspect with no parameter and
// no position, into stands.
func foldStanding(stands map[Aspect]Failure, aspect Aspect, candidate Failure) {
	kept, seen := stands[aspect]
	if !seen {
		stands[aspect] = candidate
		return
	}
	first := kept
	if compareFailures(candidate, kept) < 0 {
		first = candidate
	}
	first.Uncataloged = kept.Uncataloged.with(candidate.Uncataloged)
	stands[aspect] = first
}

// runsWith is how a call-site runs a declared function that a value it
// runs code on can be.
type runsWith int

const (
	// runsWithAnyOperand runs it with any of the call's operands as each of
	// its arguments.
	runsWithAnyOperand runsWith = iota
	// runsWithArgumentsInPlace runs it with the call's arguments in place,
	// as a call of a func value does, which funcValueCall judges.
	runsWithArgumentsInPlace
)

// key names with in the key of a call-site.
func (with runsWith) key() string {
	switch with {
	case runsWithAnyOperand:
		return "any"
	case runsWithArgumentsInPlace:
		return "in-place"
	}
	return ""
}

// codeIn is where the code a call-site runs on a value can be.
type codeIn int

const (
	// codeInWhole is anywhere in the value, a method of its own type among
	// them, since runsOnWhole holds of the declared type of the parameter
	// that takes it.
	codeInWhole codeIn = iota
	// codeInParts is only what an interface, a func or a type parameter
	// inside the value supplies.
	codeInParts
)

// key names in in the key of a call-site.
func (in codeIn) key() string {
	switch in {
	case codeInWhole:
		return "whole"
	case codeInParts:
		return "parts"
	}
	return ""
}

// supplied is which of the code a value supplies a call-site runs.
type supplied struct {
	// In is where in the value the code can be.
	In codeIn
	// Method is the one method the call-site calls, an interface's, which
	// runs the method that the value has for it, and is nil where the
	// call-site can call any.
	Method *types.Func
	// Receiver is where the interface value that the call-site calls the
	// method of comes from.
	Receiver receiverSource
}

// anywhere is any code that in, of a value, can supply.
func anywhere(in codeIn) supplied {
	return supplied{In: in, Method: nil, Receiver: receiverAnyValue}
}

// key names s in the key of a call-site.
func (s supplied) key() string {
	return fmt.Sprintf("%s %s %d", s.In.key(), s.methodKey(), s.Receiver)
}

// methodKey names the methods that s calls in the key of a group of them.
func (s supplied) methodKey() string {
	if s.Method == nil {
		return ""
	}
	return s.Method.Id()
}

// calls reports whether the call-site can call fn, a method of the value.
func (s supplied) calls(fn *types.Func) bool {
	return s.Method == nil || s.Method.Id() == fn.Id()
}

// runsOnWhole reports whether code run through a parameter of declared,
// nil for none, can be a method of the type of the value passed: the value
// is converted to declared, which is an interface or a type parameter, or
// reaches a type parameter, or has no declared type. A parameter declared
// as another type takes the value as it is, so a method of its type is the
// callee's own code, which its verdict holds.
func (j *judge) runsOnWhole(declared types.Type) bool {
	if declared == nil || isDynamicReceiver(declared) {
		return true
	}
	return slices.ContainsFunc(j.Types.reached(declared).Dynamic, func(d types.Type) bool {
		_, isParam := types.Unalias(d).(*types.TypeParam)
		return isParam
	})
}

// distinct lists each of exprs once, in the order first met, so that what
// a call passes on to the code it runs never grows.
func distinct(exprs []ast.Expr) []ast.Expr {
	var once []ast.Expr
	for _, e := range exprs {
		if !slices.Contains(once, e) {
			once = append(once, e)
		}
	}
	return once
}

// firstRun reports whether what names hasn't yet been run at pos on e with
// operands, in any order, and marks it run.
func (j *judge) firstRun(what string, pos token.Pos, e ast.Expr, operands []ast.Expr) bool {
	starts := make([]int, 0, len(operands))
	for _, a := range operands {
		starts = append(starts, int(a.Pos()))
	}
	slices.Sort(starts)
	var b strings.Builder
	for _, start := range starts {
		b.WriteString(strconv.Itoa(start))
		b.WriteByte(',')
	}
	key := runKey{What: what, Pos: pos, Value: e, Operands: b.String()}
	if j.Ran.has(key) {
		return false
	}
	j.Ran.add(key)
	return true
}

// runKey is what firstRun tells one run by. Operands lists where each
// operand starts, in order; two operands that start at one position give
// the same values.
type runKey struct {
	What     string
	Pos      token.Pos
	Value    ast.Expr
	Operands string
}

func exprKey(e ast.Expr) string {
	if e == nil {
		return "-"
	}
	return strconv.Itoa(int(e.Pos())) + "-" + strconv.Itoa(int(e.End()))
}

// typeCache holds, for one package, what the judges have found of each
// type: its methods, and the types a value of it reaches.
type typeCache struct {
	Methods map[*types.Named][]*types.Func
	Reached map[types.Type]reachedTypes
	// Concrete holds what judge.concrete lists of each type.
	Concrete map[types.Type][]*types.Named
	// Converted holds what conversions.in lists of each function and piece
	// of global initialization code.
	Converted map[ast.Node][]ast.Expr
	// Interfaced is Converted for conversions of any type to an interface.
	Interfaced map[ast.Node][]ast.Expr
	// Leads holds what judge.leads finds of each type.
	Leads map[types.Type]leadsTo
	Names map[*types.Func]string
	// Ran holds what running each function takes in, until its verdict
	// changes.
	Ran map[ranKey]ran
	// Groups holds the methods of each list of types, by its name, which
	// Numbers' numbers of the types make up.
	Groups  map[string]funcGroup
	Numbers map[types.Type]string
	// Holds holds what mayHold finds of each pair it is asked of.
	Holds map[holdKey]bool
	// Through holds what judge.heldThrough lists of each pair of lists, by
	// the key listKey gives them.
	Through map[string][]types.Type
}

// numberOf is a number for t that no other type has.
func (c *typeCache) numberOf(t types.Type) string {
	number, ok := c.Numbers[t]
	if !ok {
		number = strconv.Itoa(len(c.Numbers))
		c.Numbers[t] = number
	}
	return number
}

// listKey names the pair of lists first and held, in their order, by the
// numbers of their types.
func (c *typeCache) listKey(first []types.Type, held []*types.Named) string {
	var key strings.Builder
	for _, t := range first {
		key.WriteString(c.numberOf(t))
		key.WriteByte(',')
	}
	key.WriteByte('|')
	for _, named := range held {
		key.WriteString(c.numberOf(named))
		key.WriteByte(',')
	}
	return key.String()
}

// forget drops what was found of running fn, whose verdict has changed.
func (c *typeCache) forget(fn *types.Func) {
	for _, bound := range []boundTo{boundToEvery, boundToReceiver} {
		delete(c.Ran, ranKey{Func: fn, Bound: bound})
	}
}

func newTypeCache() *typeCache {
	return &typeCache{Concrete: map[types.Type][]*types.Named{}, Converted: map[ast.Node][]ast.Expr{}, Interfaced: map[ast.Node][]ast.Expr{}, Leads: map[types.Type]leadsTo{}, Methods: map[*types.Named][]*types.Func{}, Reached: map[types.Type]reachedTypes{}, Names: map[*types.Func]string{}, Ran: map[ranKey]ran{}, Groups: map[string]funcGroup{}, Numbers: map[types.Type]string{}, Holds: map[holdKey]bool{}, Through: map[string][]types.Type{}}
}

// name is fn.FullName(), found once.
func (c *typeCache) name(fn *types.Func) string {
	name, ok := c.Names[fn]
	if !ok {
		name = fn.FullName()
		c.Names[fn] = name
	}
	return name
}

// reached is typesReached(t), found once.
func (c *typeCache) reached(t types.Type) reachedTypes {
	if t == nil {
		return reachedTypes{Concrete: nil, Held: nil, Dynamic: nil, Signatures: nil}
	}
	r, ok := c.Reached[t]
	if !ok {
		r = typesReached(t)
		c.Reached[t] = r
	}
	return r
}

// reachedTypes is what typesReached finds of a type.
type reachedTypes struct {
	// Concrete lists each named type that isn't an interface, other than
	// those of Held.
	Concrete []*types.Named
	// Held lists each internal type, as isInternal reports it, that a value
	// reaches only through a field that isHiding reports.
	Held []*types.Named
	// Dynamic lists each interface and type parameter.
	Dynamic []types.Type
	// Signatures lists that of each func, other than one it reaches only
	// through a field that isHiding reports.
	Signatures []*types.Signature
}

// typesReached lists the types a value of t is or reaches, through
// pointers, elements, keys, fields, underlying types and type arguments,
// whose code a call can run on it: each named type that isn't an interface,
// whose methods its type writes, and each interface and type parameter,
// whose code the value held supplies.
func typesReached(t types.Type) reachedTypes {
	w := &reachWalk{Reached: reachedTypes{Concrete: nil, Held: nil, Dynamic: nil, Signatures: nil}, Seen: keySet[reachedPart]{}}
	w.walk(reachedPart{Type: t, Way: reachedOpenly})
	w.Reached.Held = slices.DeleteFunc(w.Reached.Held, func(named *types.Named) bool {
		return w.Seen.has(reachedPart{Type: named, Way: reachedOpenly})
	})
	return w.Reached
}

// reachedPart is a type that a value reaches, and the way it does.
type reachedPart struct {
	Type types.Type
	Way  reachWay
}

// reachWay is whether a value reaches a type through a field that isHiding
// reports.
type reachWay int

const (
	// reachedOpenly is through no such field.
	reachedOpenly reachWay = iota
	// reachedHidden is through one.
	reachedHidden
)

// otherWay is the way that isn't way.
func otherWay(way reachWay) reachWay {
	switch way {
	case reachedOpenly:
		return reachedHidden
	case reachedHidden:
		return reachedOpenly
	}
	return reachedOpenly
}

type reachWalk struct {
	Reached reachedTypes
	Seen    keySet[reachedPart]
}

func (w *reachWalk) walk(part reachedPart) {
	if part.Type == nil {
		return
	}
	part.Type = types.Unalias(part.Type)
	if w.Seen.has(part) {
		return
	}
	// A type reached both ways is listed the first time only.
	again := w.Seen.has(reachedPart{Type: part.Type, Way: otherWay(part.Way)})
	w.Seen.add(part)
	switch u := part.Type.(type) {
	case *types.Named:
		w.named(u, part.Way)
	case *types.TypeParam, *types.Interface:
		if !again {
			w.Reached.Dynamic = append(w.Reached.Dynamic, u)
		}
	case *types.Signature:
		if part.Way == reachedOpenly {
			w.Reached.Signatures = append(w.Reached.Signatures, u)
		}
	case *types.Struct:
		w.fields(u, part.Way)
	}
	for _, t := range heldTypes(part.Type) {
		w.walk(reachedPart{Type: t, Way: part.Way})
	}
}

// fields walks the types of the fields of s, which a value reaches the way
// way says.
func (w *reachWalk) fields(s *types.Struct, way reachWay) {
	for _, field := range structFields(s) {
		fieldWay := way
		if isHiding(field) {
			fieldWay = reachedHidden
		}
		w.walk(reachedPart{Type: field.Type(), Way: fieldWay})
	}
}

// heldTypes lists the types that a value of t, other than a struct, holds
// or leads to: for a named type its type arguments and its underlying type,
// and none for an interface, whose value supplies them.
func heldTypes(t types.Type) []types.Type {
	switch u := t.(type) {
	case *types.Named:
		if types.IsInterface(u) {
			return nil
		}
		return append(slices.Collect(u.TypeArgs().Types()), u.Underlying())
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
		for result := range u.Variables() {
			results = append(results, result.Type())
		}
		return results
	default:
		return nil
	}
}

// named lists named, reached the way way says, unless it was reached the
// other way before and needn't be listed again.
func (w *reachWalk) named(named *types.Named, way reachWay) {
	again := w.Seen.has(reachedPart{Type: named, Way: otherWay(way)})
	switch {
	case types.IsInterface(named):
		if !again {
			w.Reached.Dynamic = append(w.Reached.Dynamic, named)
		}
	case isInternal(named) && way == reachedHidden:
		w.Reached.Held = append(w.Reached.Held, named)
	case isInternal(named) || !again:
		w.Reached.Concrete = append(w.Reached.Concrete, named)
	}
}

// maySupplyCode reports whether a value of t can carry code a call through
// it could run: whether it is or reaches a func, an interface or a value of
// a type parameter.
func maySupplyCode(t types.Type) bool {
	return supplies(t, keySet[types.Type]{})
}

func supplies(t types.Type, seen keySet[types.Type]) bool {
	if seen.has(t) {
		return false
	}
	seen.add(t)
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
	j.unsettledWith(pos, what, "", args)
}

// unsettledWith is unsettled where advice, which ends the causes of the
// code's own failures, says how to write it so that the check can settle
// it.
func (j *judge) unsettledWith(pos token.Pos, what string, advice string, args []ast.Expr) {
	cause := what + advice
	j.own(AspectMutableAmbientRead, "", cause, pos)
	j.own(AspectAmbientWrite, "", cause, pos)
	j.own(AspectWithinRunPlatformVariance, "", cause, pos)
	j.letOut(args, pos)
	for _, a := range args {
		j.changes(a, what+", so it may change what it is passed", pos, direct())
		j.identity(a, what+", so it may compare what it is passed by identity", pos, direct())
	}
}

// inherit takes in the failures of a function the code at pos calls or
// takes as a value, c, whose verdict is v: each failure of items (1), (2),
// (4) and (5) once per aspect, and each failure of item (3) for each of the
// function's own parameters an operand of the failing parameter can come from. operands
// maps the callee's parameters to what the code passes them. Every failure
// through a callee that [judge.isUncataloged] holds of goes through that one,
// whatever it goes through inside it.
func (j *judge) inherit(c callee, pos token.Pos, v Verdict, operands map[string][]ast.Expr) {
	j.letOutTo(v, operands, pos)
	j.sharesOperands(v, operands, pos)
	uncataloged := c.Uncataloged
	failures := slices.Clone(v.Failures)
	sortFailures(failures)
	for _, f := range failures {
		through := throughCallee(c.Name, f, uncataloged)
		switch f.Aspect {
		case AspectArgumentChanging:
			change := changeOf(v, f.Parameter)
			j.eachOperand(operands[f.Parameter], func(e ast.Expr) {
				if change != changesShallowlyWithArguments {
					j.fillsOtherwise(j.Flows.yielded(e))
				}
				j.changesPassed(e, change, f.Cause, pos, through)
			})
		case AspectIdentityReading:
			cause := f.Cause + j.sentinelAdvice(operands)
			j.eachOperand(operands[f.Parameter], func(e ast.Expr) { j.identity(e, cause, pos, through) })
		case AspectMutableAmbientRead, AspectAmbientWrite, AspectWithinRunPlatformVariance, AspectForeignCode:
			j.reached(f.Aspect, "", f.Cause, pos, through)
		}
	}
	j.inheritCodeRunning(c, pos, v, operands)
}

// changesPassed is changes of e, passed to a parameter that a callee
// changes as change says. Where the callee can put a value there that the
// code didn't pass, and that can carry code, running it later can change
// whatever e reaches, so then the change is taken to reach that too.
func (j *judge) changesPassed(e ast.Expr, change parameterChange, cause string, pos token.Pos, through route) {
	if change == changesDeeply || (change == changesShallowly && j.mayPutCode(j.Pass.TypesInfo.TypeOf(e), keySet[types.Type]{})) {
		j.changes(e, cause, pos, through)
		return
	}
	origins := j.Flows.yielded(e)
	referred := j.Flows.referred(e)
	param, isSteady := j.steadyParam(e)
	changed := slices.DeleteFunc(slices.Clone(origins), func(o origin) bool {
		return o.Kind == originParam && !slices.Contains(referred, o)
	})
	for _, o := range changed {
		if name, ok := j.Params[o.Var]; ok && o.Kind == originParam && (!isSteady || o.Var != param) {
			j.DeeplyChanged.add(name)
		}
	}
	j.changesOnly(changed, e, cause, pos, through)
	j.storesIn(origins, e, pos)
}

// mayPutCode reports whether code given a value of t can put, in the storage
// that it refers to, a value that carries code it wasn't passed: where t is
// or reaches a func or an interface, or a type parameter whose values the
// function's code puts in an interface or whose constraint names methods,
// which can give a value of it. A value of any other type parameter that the
// code holds is one it was passed, or a zero value, which carries no code.
func (j *judge) mayPutCode(t types.Type, seen keySet[types.Type]) bool {
	if seen.has(t) {
		return false
	}
	seen.add(t)
	switch u := types.Unalias(t).(type) {
	case *types.Named:
		return j.mayPutCode(u.Underlying(), seen)
	case *types.Basic:
		return false
	case *types.Pointer:
		return j.mayPutCode(u.Elem(), seen)
	case *types.Slice:
		return j.mayPutCode(u.Elem(), seen)
	case *types.Array:
		return j.mayPutCode(u.Elem(), seen)
	case *types.Chan:
		return j.mayPutCode(u.Elem(), seen)
	case *types.Map:
		return j.mayPutCode(u.Key(), seen) || j.mayPutCode(u.Elem(), seen)
	case *types.Struct:
		return slices.ContainsFunc(structFields(u), func(v *types.Var) bool { return j.mayPutCode(v.Type(), seen) })
	case *types.TypeParam:
		return j.mayGiveCode(u, seen)
	default:
		return true
	}
}

// mayGiveCode is mayPutCode of a value of the type parameter param.
func (j *judge) mayGiveCode(param *types.TypeParam, seen keySet[types.Type]) bool {
	constraint, ok := param.Constraint().Underlying().(*types.Interface)
	if !ok || j.Converting.has(param.Obj().Name()) || constraint.NumMethods() > 0 {
		return true
	}
	underlying, ok := underlyingTypes(param)
	return ok && slices.ContainsFunc(underlying, func(u types.Type) bool { return j.mayPutCode(u, seen) })
}

// callee is a function the code reaches: its name, the declared type of
// each of its parameters, its receiver among them, and itself where the
// catalog lacks it.
type callee struct {
	Name        string
	Declared    map[string]types.Type
	Uncataloged Uncataloged
}

// throughCallee is the route to f, a failure of callee's, from the code
// that reaches callee: through the function uncataloged names where it
// names callee, and otherwise through those f goes through.
func throughCallee(callee string, f Failure, uncataloged Uncataloged) route {
	names := uncataloged
	if names.None() {
		names = f.Uncataloged
	}
	return route{Via: append([]string{callee}, f.Via...), Uncataloged: names}
}

func (j *judge) eachOperand(operands []ast.Expr, judgeOne func(ast.Expr)) {
	for _, e := range operands {
		judgeOne(e)
	}
}

// inheritCodeRunning judges what a call passes to each parameter through
// which the callee runs code.
func (j *judge) inheritCodeRunning(c callee, pos token.Pos, v Verdict, operands map[string][]ast.Expr) {
	for _, param := range v.CodeRunningParameters {
		in := codeInParts
		if j.runsOnWhole(c.Declared[param]) {
			in = codeInWhole
		}
		for _, e := range operands[param] {
			what := fmt.Sprintf("%s runs code through its %s", c.Name, param)
			j.runsCode(e, pos, what, runsWithAnyOperand, anywhere(in), operandsExcept(operands, param))
			if slices.Contains(v.ResultRunningParameters, param) {
				j.runsGiven(e, pos, what, in, allOperands(operands))
			}
		}
	}
}

// reachedBy is how code reaches a function it names.
type reachedBy int

const (
	// byValue is by taking it as a value, so that nothing says what a call
	// of it passes.
	byValue reachedBy = iota
	// byCall is by a call that passes each argument as it is written.
	byCall
	// bySpreadingCall is by a call whose last argument is a slice that gives
	// the values the variadic parameter takes, as in f(xs...).
	bySpreadingCall
)

// calledBy is how c reaches the function it calls.
func calledBy(c *ast.CallExpr) reachedBy {
	if c.Ellipsis.IsValid() {
		return bySpreadingCall
	}
	return byCall
}

// reach takes in the verdict on fn, a function the code at pos calls or
// takes as a value. operands is what it passes: for a value taken, the
// receiver of a method bound to one, and nil for any other, so the
// conditions an entry of the catalog gives on arguments aren't known to
// hold.
func (j *judge) reach(fn *types.Func, pos token.Pos, operands map[string][]ast.Expr, by reachedBy) {
	if isInterfaceMethod(fn) {
		return
	}
	j.Reached.add(fn)
	if o, ok := j.Catalog.Function(fn); ok && by != byValue {
		j.reachCataloged(fn, o, pos, operands, by)
		return
	}
	uncataloged := j.namedUncataloged(fn)
	lookup := j.LookupCalled
	if by == byValue {
		lookup = j.Lookup
	}
	v, ok := lookup(fn)
	if !ok {
		j.letOut(allOperands(operands), pos)
		j.mayRunGiven(allOperands(operands))
		j.ownThrough(AspectForeignCode, "", j.Types.name(fn)+" has no Go body the check can read", pos, uncataloged)
		return
	}
	j.inherit(callee{Name: j.Types.name(fn), Declared: declaredTypes(fn.Signature()), Uncataloged: uncataloged}, pos, v, operands)
}

// reachCataloged is reach of fn by a call, where o is what the catalog says
// of that call.
func (j *judge) reachCataloged(fn *types.Func, o gocatalog.Operation, pos token.Pos, operands map[string][]ast.Expr, by reachedBy) {
	j.Reached.add(fn)
	call := passed{Operands: operands, Declared: declaredTypes(fn.Signature()), Code: anywhere(codeInWhole), Passing: passingBy(by)}
	v := verdictOf(o, j.shown(call))
	if known, ok := j.Lookup(fn); ok {
		v.ResultRunningParameters, v.ShallowChangedParameters, v.Gives = known.ResultRunningParameters, known.ShallowChangedParameters, known.Gives
		v.ArgumentFilledParameters = known.ArgumentFilledParameters
	}
	j.inherit(callee{Name: j.Types.name(fn), Declared: call.Declared, Uncataloged: noUncataloged()}, pos, v, operands)
}

// isUncataloged reports whether fn is a function of the standard library that
// the catalog has no entry for and the code being judged is outside the
// standard library, so that each failure the code reaches through it can
// say that an entry for it would replace what the check read of its body.
func (j *judge) isUncataloged(fn *types.Func) bool {
	pkg := fn.Pkg()
	if pkg == nil || !isStandardPath(pkg.Path()) || isStandard(j.Pass) || j.Catalog.IsComplete(pkg.Path()) {
		return false
	}
	_, ok := j.Catalog.Function(fn)
	return !ok
}

// namedUncataloged names fn, which the code names, where the catalog lacks
// it, and otherwise none.
func (j *judge) namedUncataloged(fn *types.Func) Uncataloged {
	if !j.isUncataloged(fn) {
		return noUncataloged()
	}
	return Uncataloged{Named: []string{j.Types.name(fn)}, Held: nil}
}

// heldUncataloged names fn, which code that runs on a value can run, where
// the catalog lacks it, and otherwise none: held by the value's type where
// it is a method, and named where it is none, since only code that names
// such a function can give it as a value.
func (j *judge) heldUncataloged(fn *types.Func) Uncataloged {
	if fn.Signature().Recv() == nil {
		return j.namedUncataloged(fn)
	}
	if !j.isUncataloged(fn) {
		return noUncataloged()
	}
	return Uncataloged{Named: nil, Held: []string{j.Types.name(fn)}}
}

// sortedOrigins lists set in an order that is the same in every run.
func sortedOrigins(set originSet) []origin {
	origins := make([]origin, 0, len(set))
	for o := range set {
		origins = append(origins, o)
	}
	slices.SortFunc(origins, compareOrigins)
	return origins
}

// compareOrigins orders package-level variables and functions by their full
// names. It orders local variables, literals and the expressions that build
// values, which are all one function's, by their positions: the positions of
// two files are in the order the files were parsed in, which can differ
// between runs.
func compareOrigins(a origin, b origin) int {
	return cmp.Or(
		strings.Compare(string(a.Kind), string(b.Kind)),
		cmp.Compare(a.fullName(), b.fullName()),
		cmp.Compare(a.localPos(), b.localPos()),
		cmp.Compare(a.siteEnd(), b.siteEnd()),
	)
}

// fullName names what o is, across packages, and is empty where only its
// position tells it from another.
func (o origin) fullName() string {
	switch {
	case o.Var != nil && isPackageLevel(o.Var):
		return o.Var.Pkg().Path() + "." + o.Var.Name()
	case o.Func != nil:
		return o.Func.FullName()
	case o.Type != nil:
		return types.TypeString(o.Type, nil)
	default:
		return ""
	}
}

// localPos is where the function declares what o is, and token.NoPos for
// what fullName names.
func (o origin) localPos() token.Pos {
	switch {
	case o.Var != nil && !isPackageLevel(o.Var):
		return o.Var.Pos()
	case o.Lit != nil:
		return o.Lit.Pos()
	case o.Site != nil:
		return o.Site.Pos()
	default:
		return token.NoPos
	}
}

// siteEnd tells two expressions that build values and start at one place
// apart, as a call and a call of what it gives do.
func (o origin) siteEnd() token.Pos {
	if o.Site == nil {
		return token.NoPos
	}
	return o.Site.End()
}

// unreadable records syntax the check doesn't classify.
func (j *judge) unreadable(n ast.Node) {
	j.unsettled(n.Pos(), fmt.Sprintf("syntax the check doesn't classify (%T)", n), nil)
}

// phase is when code that a judge reads runs.
type phase int

const (
	// phaseRun is when a function is called.
	phaseRun phase = iota
	// phaseInitialization is while its package loads, as global
	// initialization code.
	phaseInitialization
)

// parameterRunning is whether functions run code through their parameters.
type parameterRunning int

const (
	// runsNoParameterCode is that none of them does.
	runsNoParameterCode parameterRunning = iota
	// runsParameterCode is that one of them does.
	runsParameterCode
)

// resultRunning is whether functions run code of what code that their
// parameters supply gives back.
type resultRunning int

const (
	// runsNoResultCode is that none of them does.
	runsNoResultCode resultRunning = iota
	// runsResultCode is that one of them does.
	runsResultCode
)

// receiverSource is where the interface value that a call-site calls a
// method of comes from.
type receiverSource int

const (
	// receiverAnyValue is anywhere, so that it can hold what the function
	// converted.
	receiverAnyValue receiverSource = iota
	// receiverAsPassed is the function's caller, as the caller passed it, so
	// that nothing the function converted can be in it.
	receiverAsPassed
)

// parameterChange is how a callee changes what a parameter refers to.
type parameterChange int

const (
	// changesDeeply is anywhere that the parameter reaches.
	changesDeeply parameterChange = iota
	// changesShallowly is only in the storage that the parameter refers to
	// itself, where it can put a value that its caller didn't pass.
	changesShallowly
	// changesShallowlyWithArguments is only in that storage, and only with
	// what the arguments hold.
	changesShallowlyWithArguments
)

// changeOf is how the function that v is the verdict on changes param, one
// of the parameters that it changes.
func changeOf(v Verdict, param string) parameterChange {
	switch {
	case !slices.Contains(v.ShallowChangedParameters, param):
		return changesDeeply
	case slices.Contains(v.ArgumentFilledParameters, param):
		return changesShallowlyWithArguments
	default:
		return changesShallowly
	}
}
