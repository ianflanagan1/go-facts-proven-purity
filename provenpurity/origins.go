package provenpurity

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

// originKind is where a value an expression gives can come from.
type originKind string

const (
	// originParam is what a parameter is bound to: one of the function's
	// own, its receiver among them, or one of a function literal's in it.
	originParam originKind = "param"
	// originGlobal is what a package-level variable holds.
	originGlobal originKind = "global"
	// originLiteral is the func value a function literal in the function
	// makes.
	originLiteral originKind = "literal"
	// originFunc is the func value of a declared function or method.
	originFunc originKind = "func"
	// originFresh is a value code the check reads builds at Site: a
	// composite literal, a make, a new, or a result of a call to a function
	// the check judges, whose built values that judgment covers.
	originFresh originKind = "fresh"
	// originLocal is the storage of a local variable, a parameter's own
	// among them, as its address gives it. What it holds is what Vars says
	// the variable does.
	originLocal originKind = "local"
	// originUnknown is a value the check can't trace, such as what recover
	// returns, or a pointer made from a number.
	originUnknown originKind = "unknown"
	// originCopy is a copy of what a parameter or a package-level variable
	// holds, Var, of a type that reaches no other storage but has methods:
	// no change to it reaches the variable, but code can still run its
	// methods, as when it is converted to an interface.
	originCopy originKind = "copy"
	// originTyped is a value of the type Type, or one it holds, that the
	// code has as that type, and so can have put in an interface: the
	// methods that a call through the interface can run are that type's.
	originTyped originKind = "typed"
	// originUntold is a value that a function the code calls can have
	// built, of a type that the check can't tell: Func, where the code names
	// the function.
	originUntold originKind = "untold"
	// originGiven is what code that Var, a parameter, supplies gave back
	// when the function called it. The parameter's own origin stands beside
	// it, since the value can reach anything the parameter does.
	originGiven originKind = "given"
)

// origin is one place a value can come from. Var is set for a parameter, a
// global, a local, a copy or a given value, Lit for a literal, Func for a func and for an untold value, and Site for
// a fresh value, and Type for a typed one. A parameter, a global, a local, a fresh value and an
// unknown one are also the storage the value refers to, which
// [flows.content] says what the code stores in.
type origin struct {
	Kind originKind
	Var  *types.Var
	Lit  *ast.FuncLit
	Func *types.Func
	Site ast.Expr
	Type types.Type
}

func newOrigin(kind originKind) origin {
	return origin{Kind: kind, Var: nil, Lit: nil, Func: nil, Site: nil, Type: nil}
}

// varOrigin is the origin of kind that v is.
func varOrigin(kind originKind, v *types.Var) origin {
	return origin{Kind: kind, Var: v, Lit: nil, Func: nil, Site: nil, Type: nil}
}

// literalOrigin is the func value that lit makes.
func literalOrigin(lit *ast.FuncLit) origin {
	return origin{Kind: originLiteral, Var: nil, Lit: lit, Func: nil, Site: nil, Type: nil}
}

// funcOrigin is the func value of fn.
func funcOrigin(fn *types.Func) origin {
	return origin{Kind: originFunc, Var: nil, Lit: nil, Func: fn.Origin(), Site: nil, Type: nil}
}

// untoldOrigin is a value that fn built, or a function that the code doesn't
// name where fn is nil.
func untoldOrigin(fn *types.Func) origin {
	return origin{Kind: originUntold, Var: nil, Lit: nil, Func: fn, Site: nil, Type: nil}
}

// siteOrigin is the value that the code at site builds.
func siteOrigin(site ast.Expr) origin {
	return origin{Kind: originFresh, Var: nil, Lit: nil, Func: nil, Site: site, Type: nil}
}

// typedOrigin is a value that the code has as a t.
func typedOrigin(t types.Type) origin {
	return origin{Kind: originTyped, Var: nil, Lit: nil, Func: nil, Site: nil, Type: t}
}

// originSet is every place a value can come from.
type originSet map[origin]bool

// addAll adds every origin of from, and reports whether set grew.
func (set originSet) addAll(from originSet) bool {
	grew := false
	for o := range from {
		if !set[o] {
			set[o] = true
			grew = true
		}
	}
	return grew
}

// flowEdge says that whatever src can give, the local variable dst, or a
// call of the literal lit, can give.
type flowEdge struct {
	Dst types.Object
	Lit *ast.FuncLit
	Src ast.Expr
	// Holds is what of src the edge gives.
	Holds holdKind
}

// holdKind is what of a value an assignment assigns.
type holdKind int

const (
	// holdWhole is the value itself.
	holdWhole holdKind = iota
	// holdElement is an element of it.
	holdElement
)

// storeEdge says that whatever src can give, the code stores in a piece of
// storage: what dst refers to where into is storeReferred, and otherwise
// what dst is, or is a part of.
type storeEdge struct {
	Dst  ast.Expr
	Into storeKind
	Src  ast.Expr
}

// elementEdge says that what the code builds at Site, a composite literal or
// the address of one, holds whatever Src gives in its own storage.
type elementEdge struct {
	Site ast.Expr
	Src  ast.Expr
}

// storeKind is which storage an assignment stores in.
type storeKind int

const (
	// storePlace is the storage that holds the place assigned, a variable,
	// a field, an element or what a pointer points to.
	storePlace storeKind = iota
	// storeReferred is the storage a value refers to: a channel's, or the
	// array of a slice.
	storeReferred
)

// flows is a flow-insensitive account of where each variable's value in
// one function can come from: a variable holds anything any assignment to
// it, or to any part of it, gives, and reaches anything the code stores,
// under whatever name, in storage it reaches. Only values whose type can
// reach other storage (a pointer, slice, map, chan, func, interface or a
// type parameter, or an array or struct of one) are traced; a value of any
// other type is a copy no change to can reach a caller's.
type flows struct {
	Info *types.Info
	// Claims is what the catalog says of the calls.
	Claims claims
	Vars   map[types.Object]originSet
	// Held is what the code stores in each piece of storage but a local
	// variable's, beyond what it held when the code came by it.
	Held     map[origin]originSet
	Results  map[*ast.FuncLit]originSet
	Literals map[*types.Var]*ast.FuncLit
	Edges    []flowEdge
	Stores   []storeEdge
	Calls    []*ast.CallExpr
	// Changed lists, for each call, the operands that the callee can store
	// what the call passes in, as changedBy last found, and Settled is
	// whether the sets have been taken to a fixed point with any.
	Changed map[*ast.CallExpr][]ast.Expr
	Settled bool
	// Lookup gives the verdict on a function the code can call, as it
	// stands, and Built is the storage that builtInto last found for each
	// call.
	Lookup func(fn *types.Func) (Verdict, bool)
	Built  map[*ast.CallExpr]originSet
	// Loops lists each range over a function, whose body is the function
	// that one calls.
	Loops []*ast.RangeStmt
	// Rereads lists each conversion that may give a pointer to some type from
	// an unsafe.Pointer, and Misfits caches misfitOf of each.
	Rereads []*ast.CallExpr
	Misfits map[*ast.CallExpr]misfitSet
	// Loads is which of Rereads the code only loads a value through, as soon
	// as it has the pointer.
	Loads map[*ast.CallExpr]bool
	// Elements lists each value that isn't a reference, such as a struct, and
	// that a composite literal holds, whose storage is the literal's.
	Elements []elementEdge
	// Is holds, for each local variable, what assignments of the whole
	// variable give: the values it can be, where Vars holds the values it
	// can be or reach, since a callee given the variable can link what it
	// reaches to other operands, but can't change which value it is.
	Is map[types.Object]originSet
	// Addressed is each variable the code takes the address of, which code
	// can assign through a pointer.
	Addressed map[types.Object]bool
	// Assigned is each variable that the code assigns, or assigns a part of.
	Assigned map[types.Object]bool
	// AddressTaken is each expression the code takes the address of without
	// writing &: what it calls a method with a pointer receiver on.
	AddressTaken map[ast.Expr]bool
	// Methods caches whether a value of each type is or holds a value of a
	// type with methods.
	Methods map[types.Type]bool
	// Supplies caches whether a value of each type can carry code that its
	// type doesn't write.
	Supplies map[types.Type]bool
	// Refers caches refersOn of each type, and Own the methods that each
	// type, and each that it reaches, writes.
	Refers map[types.Type]bool
	Own    map[types.Type][]*types.Func
	// Reached, Yielded and Referred cache origins, yielded and referred, once
	// the sets stand.
	Reached  map[ast.Expr][]origin
	Yielded  map[ast.Expr][]origin
	Referred map[ast.Expr][]origin
}

func emptyFlows(calls claims) *flows {
	return &flows{
		Info:    calls.Info,
		Claims:  calls,
		Changed: map[*ast.CallExpr][]ast.Expr{},
		Settled: false,
		Lookup: func(*types.Func) (Verdict, bool) {
			return Verdict{Failures: nil, CodeRunningParameters: nil, ResultRunningParameters: nil, ShallowChangedParameters: nil, ArgumentFilledParameters: nil, GivesActingCode: false, ConvertedTypeParameters: nil, SharedParameters: nil}, false
		},
		Built:        map[*ast.CallExpr]originSet{},
		Vars:         map[types.Object]originSet{},
		Held:         map[origin]originSet{},
		Results:      map[*ast.FuncLit]originSet{},
		Literals:     map[*types.Var]*ast.FuncLit{},
		Edges:        nil,
		Stores:       nil,
		Calls:        nil,
		Loops:        nil,
		Rereads:      nil,
		Misfits:      map[*ast.CallExpr]misfitSet{},
		Loads:        map[*ast.CallExpr]bool{},
		Elements:     nil,
		Is:           map[types.Object]originSet{},
		Addressed:    map[types.Object]bool{},
		Assigned:     map[types.Object]bool{},
		AddressTaken: map[ast.Expr]bool{},
		Methods:      map[types.Type]bool{},
		Supplies:     map[types.Type]bool{},
		Refers:       map[types.Type]bool{},
		Own:          map[types.Type][]*types.Func{},
		Reached:      map[ast.Expr][]origin{},
		Yielded:      map[ast.Expr][]origin{},
		Referred:     map[ast.Expr][]origin{},
	}
}

// origins lists, in order, every place the value e gives can come from or
// reach, once the sets stand.
func (f *flows) origins(e ast.Expr) []origin {
	origins, ok := f.Reached[e]
	if !ok {
		origins = sortedOrigins(f.within(e))
		f.Reached[e] = origins
	}
	return origins
}

// yielded lists, in order, origins of e and what each function literal among
// them gives when it is called, which code given e can call, once the sets
// stand.
func (f *flows) yielded(e ast.Expr) []origin {
	origins, ok := f.Yielded[e]
	if !ok {
		set := f.of(e)
		f.addResults(set)
		origins = sortedOrigins(set)
		f.Yielded[e] = origins
	}
	return origins
}

// referred lists, in order, every place what the value e gives refers to
// can be, once the sets stand.
func (f *flows) referred(e ast.Expr) []origin {
	origins, ok := f.Referred[e]
	if !ok {
		origins = sortedOrigins(f.isOf(e))
		f.Referred[e] = origins
	}
	return origins
}

// newFlows collects the flows of the function whose type and body are given,
// with its receiver if it has one, for settle to trace.
func newFlows(calls claims, recv *ast.FieldList, typ *ast.FuncType, body ast.Node) *flows {
	f := emptyFlows(calls)
	f.seedParams(recv, nil)
	f.seedParams(typ.Params, nil)
	if body != nil {
		f.collectIn(body)
		f.collectNamedResults(typ, body)
	}
	return f
}

// newInitFlows collects the flows of nodes, package-level initializers or
// init functions' bodies, together, as one body, for settle to trace.
func newInitFlows(calls claims, nodes []ast.Node) *flows {
	f := emptyFlows(calls)
	for _, n := range nodes {
		f.collectIn(n)
	}
	return f
}

// collectIn records the edges of every node in code.
func (f *flows) collectIn(code ast.Node) {
	ast.Inspect(code, f.collect)
	for _, lit := range literalsIn(code) {
		f.collectNamedResults(lit.Type, lit.Body)
	}
	f.collectLoads(code)
}

func (f *flows) seedParams(fields *ast.FieldList, lit *ast.FuncLit) {
	if fields == nil {
		return
	}
	for _, field := range fields.List {
		for _, name := range field.Names {
			v, ok := f.Info.Defs[name].(*types.Var)
			if !ok {
				continue
			}
			f.Vars[v] = originSet{varOrigin(originParam, v): true}
			f.Is[v] = originSet{varOrigin(originParam, v): true}
			if lit != nil {
				f.Literals[v] = lit
			}
		}
	}
}

// collect records the edges of one node.
func (f *flows) collect(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.FuncLit:
		f.seedParams(n.Type.Params, n)
		f.Results[n] = originSet{}
		f.collectReturns(n)
	case *ast.AssignStmt:
		f.collectAssign(n)
	case *ast.ValueSpec:
		for i, name := range n.Names {
			if i < len(n.Values) {
				f.edge(f.Info.Defs[name], n.Values[i], holdWhole)
			} else if len(n.Values) == 1 {
				f.edge(f.Info.Defs[name], n.Values[0], holdWhole)
			}
		}
	case *ast.IncDecStmt:
		f.collectMapKey(n.X)
	case *ast.RangeStmt:
		f.collectRange(n)
	case *ast.TypeSwitchStmt:
		f.collectTypeSwitch(n)
	case *ast.SendStmt:
		f.Stores = append(f.Stores, storeEdge{Dst: n.Chan, Into: storeReferred, Src: n.Value})
	case *ast.CompositeLit:
		f.collectElements(n, n)
	case *ast.UnaryExpr:
		f.collectAddress(n)
	case *ast.SelectorExpr:
		f.collectImplicitAddress(n)
	case *ast.CallExpr:
		f.collectCall(n)
	}
	return true
}

// collectAddress records the address that n takes, where it takes one.
func (f *flows) collectAddress(n *ast.UnaryExpr) {
	if n.Op != token.AND {
		return
	}
	if root := rootIdent(n.X); root != nil {
		f.Addressed[f.objectOf(root)] = true
	}
	if lit, ok := ast.Unparen(n.X).(*ast.CompositeLit); ok {
		f.collectElements(n, lit)
	}
}

// collectElements records the values that lit holds in its own storage,
// which is what the code builds at site.
func (f *flows) collectElements(site ast.Expr, lit *ast.CompositeLit) {
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			elt = kv.Value
		}
		t := f.Info.TypeOf(elt)
		if t != nil && !isReference(t) && mayReach(t, map[types.Type]bool{}) {
			f.Elements = append(f.Elements, elementEdge{Site: site, Src: elt})
		}
	}
}

// collectRange records that a range gives its variables elements of what it
// ranges over, or what the function it ranges over passes its body.
func (f *flows) collectRange(n *ast.RangeStmt) {
	f.edgeTo(n.Key, n.X, holdElement)
	f.edgeTo(n.Value, n.X, holdElement)
	if _, overFunc := coreType(f.Info.TypeOf(n.X)).(*types.Signature); overFunc {
		f.Loops = append(f.Loops, n)
	}
}

// collectCall records a call, other than a conversion that rereads no
// storage.
func (f *flows) collectCall(n *ast.CallExpr) {
	if tv, ok := f.Info.Types[n.Fun]; ok && tv.IsType() {
		if f.isReread(n) {
			f.Rereads = append(f.Rereads, n)
		}
		return
	}
	if b, ok := calleeOf(f.Info, n).(*types.Builtin); ok {
		f.collectBuiltin(b, n)
		return
	}
	f.Calls = append(f.Calls, n)
}

// collectBuiltin records the elements that a call of append or copy stores
// in the array of its first operand. No other predeclared function links
// its operands.
func (f *flows) collectBuiltin(b *types.Builtin, n *ast.CallExpr) {
	if b.Name() != "append" && b.Name() != "copy" {
		return
	}
	spreads := n.Ellipsis.IsValid() || b.Name() == "copy"
	for _, a := range n.Args[min(1, len(n.Args)):] {
		if !spreads || f.elementsReach(a) {
			f.Stores = append(f.Stores, storeEdge{Dst: n.Args[0], Into: storeReferred, Src: a})
		}
	}
}

// collectImplicitAddress records that selecting a method with a pointer
// receiver on a variable that isn't a pointer takes the variable's
// address, so the method can assign it.
func (f *flows) collectImplicitAddress(n *ast.SelectorExpr) {
	selection, ok := f.Info.Selections[n]
	if !ok || selection.Kind() != types.MethodVal {
		return
	}
	if _, isPointer := types.Unalias(selection.Recv()).Underlying().(*types.Pointer); isPointer {
		return
	}
	fn, ok := selection.Obj().(*types.Func)
	if !ok {
		return
	}
	if _, pointerRecv := types.Unalias(fn.Signature().Recv().Type()).(*types.Pointer); !pointerRecv {
		return
	}
	f.AddressTaken[n.X] = true
	if root := rootIdent(n.X); root != nil {
		f.Addressed[f.objectOf(root)] = true
	}
}

func (f *flows) collectAssign(n *ast.AssignStmt) {
	if len(n.Lhs) == len(n.Rhs) {
		for i, lhs := range n.Lhs {
			f.edgeTo(lhs, n.Rhs[i], holdWhole)
		}
		return
	}
	for _, lhs := range n.Lhs {
		for _, rhs := range n.Rhs {
			f.edgeTo(lhs, rhs, holdWhole)
		}
	}
}

func (f *flows) collectTypeSwitch(n *ast.TypeSwitchStmt) {
	var x ast.Expr
	switch a := n.Assign.(type) {
	case *ast.AssignStmt:
		if len(a.Rhs) == 1 {
			x = a.Rhs[0]
		}
	case *ast.ExprStmt:
		x = a.X
	}
	if x == nil {
		return
	}
	for _, stmt := range n.Body.List {
		if clause, ok := stmt.(*ast.CaseClause); ok {
			f.edge(f.Info.Implicits[clause], x, holdWhole)
		}
	}
}

// collectReturns records that what each return statement directly in lit
// gives, and each of its named results, is what a call to it gives.
func (f *flows) collectReturns(lit *ast.FuncLit) {
	if lit.Type.Results != nil {
		for _, name := range fieldNames(lit.Type.Results) {
			f.Edges = append(f.Edges, flowEdge{Dst: nil, Lit: lit, Src: name, Holds: holdWhole})
		}
	}
	for _, ret := range returnsIn(lit.Body) {
		for _, r := range ret.Results {
			f.Edges = append(f.Edges, flowEdge{Dst: nil, Lit: lit, Src: r, Holds: holdWhole})
		}
	}
}

// returnsIn lists the return statements of the function whose body is given,
// and none of a function literal's in it.
func returnsIn(body ast.Node) []*ast.ReturnStmt {
	var returns []*ast.ReturnStmt
	ast.Inspect(body, func(n ast.Node) bool {
		if ret, ok := n.(*ast.ReturnStmt); ok {
			returns = append(returns, ret)
		}
		_, nested := n.(*ast.FuncLit)
		return !nested
	})
	return returns
}

// literalsIn lists the function literals in code, at any depth.
func literalsIn(code ast.Node) []*ast.FuncLit {
	var literals []*ast.FuncLit
	ast.Inspect(code, func(n ast.Node) bool {
		if lit, ok := n.(*ast.FuncLit); ok {
			literals = append(literals, lit)
		}
		return true
	})
	return literals
}

// collectNamedResults records that each return statement of the function of
// type typ whose body is given assigns what it gives to the named results.
// Only code that runs after the return reads them then, so it leaves out a
// result that no function literal in the body names and whose address the code
// doesn't take.
func (f *flows) collectNamedResults(typ *ast.FuncType, body ast.Node) {
	named := fieldNames(typ.Results)
	if len(named) == 0 {
		return
	}
	captured := f.namedInLiterals(body)
	for i, name := range named {
		result := f.Info.Defs[name]
		if !captured[result] && !f.Addressed[result] {
			continue
		}
		for _, ret := range returnsIn(body) {
			switch len(ret.Results) {
			case 0:
			case len(named):
				f.edge(result, ret.Results[i], holdWhole)
			default:
				f.edge(result, ret.Results[0], holdWhole)
			}
		}
	}
}

// namedInLiterals is every object that a function literal in body names.
func (f *flows) namedInLiterals(body ast.Node) map[types.Object]bool {
	named := map[types.Object]bool{}
	for _, lit := range literalsIn(body) {
		ast.Inspect(lit.Body, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				named[f.Info.Uses[id]] = true
			}
			return true
		})
	}
	return named
}

// edgeTo records that the code assigns what src gives, or an element of it,
// as holds says, to dst: to a local variable, or to the storage dst is in.
func (f *flows) edgeTo(dst ast.Expr, src ast.Expr, holds holdKind) {
	if dst == nil {
		return
	}
	if v, ok := f.localVar(dst); ok {
		f.edge(v, src, holds)
		return
	}
	if root := rootIdent(dst); root != nil {
		f.Assigned[f.objectOf(root)] = true
	}
	f.Stores = append(f.Stores, storeEdge{Dst: dst, Into: storePlace, Src: src})
	f.collectMapKey(dst)
}

// localVar is the local variable that e is, where it is one.
func (f *flows) localVar(e ast.Expr) (*types.Var, bool) {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return nil, false
	}
	v, ok := f.objectOf(id).(*types.Var)
	if !ok || isPackageLevel(v) {
		return nil, false
	}
	return v, true
}

// collectMapKey records that assigning dst, where it is an element of a
// map, stores its key in the map.
func (f *flows) collectMapKey(dst ast.Expr) {
	x, ok := ast.Unparen(dst).(*ast.IndexExpr)
	if !ok {
		return
	}
	if _, isMap := coreType(f.Info.TypeOf(x.X)).(*types.Map); isMap {
		f.Stores = append(f.Stores, storeEdge{Dst: x.X, Into: storeReferred, Src: x.Index})
	}
}

func (f *flows) edge(dst types.Object, src ast.Expr, holds holdKind) {
	v, ok := dst.(*types.Var)
	if !ok || isPackageLevel(v) {
		return
	}
	f.Assigned[v] = true
	f.Edges = append(f.Edges, flowEdge{Dst: v, Lit: nil, Src: src, Holds: holds})
}

func (f *flows) objectOf(id *ast.Ident) types.Object {
	if obj := f.Info.Defs[id]; obj != nil {
		return obj
	}
	return f.Info.Uses[id]
}

// rootIdent is the variable an assignment to e assigns or reaches into, or
// nil when e has none, such as a call's result.
func rootIdent(e ast.Expr) *ast.Ident {
	switch x := e.(type) {
	case *ast.Ident:
		return x
	case *ast.ParenExpr:
		return rootIdent(x.X)
	case *ast.SelectorExpr:
		return rootIdent(x.X)
	case *ast.TypeAssertExpr:
		return rootIdent(x.X)
	case *ast.IndexExpr:
		return rootIdent(x.X)
	case *ast.StarExpr:
		return rootIdent(x.X)
	default:
		return nil
	}
}

// step applies every edge and store once, and every call's flow between its
// arguments and into the parameters of each literal it can call, and
// reports whether any set grew.
func (f *flows) step() bool {
	grew := false
	for _, e := range f.Edges {
		grew = f.stepEdge(e) || grew
	}
	for _, s := range f.Stores {
		grew = f.stepStore(s) || grew
	}
	for _, loop := range f.Loops {
		grew = f.stepLoop(loop) || grew
	}
	grew = f.stepCalls() || grew
	grew = f.stepRereads() || grew
	grew = f.stepElements() || grew
	return f.stepValues() || grew
}

// stepCalls applies the flow of each call once, and reports whether any set
// grew.
func (f *flows) stepCalls() bool {
	grew := false
	for _, call := range f.Calls {
		grew = f.stepCall(call) || grew
	}
	return grew
}

// stepElements lets what each composite literal builds hold the elements
// its own storage holds, and reports whether any set grew.
func (f *flows) stepElements() bool {
	grew := false
	for _, e := range f.Elements {
		grew = f.content(siteOrigin(e.Site)).addAll(f.of(e.Src)) || grew
	}
	return grew
}

// stepStore applies s once, and reports whether any set grew.
func (f *flows) stepStore(s storeEdge) bool {
	into := f.storing(s.Dst)
	if s.Into == storeReferred {
		into = f.isOf(s.Dst)
	}
	return f.store(into, f.into(f.placeType(s), s.Src))
}

// store lets each piece of storage that into names hold what held names,
// and reports whether any set grew.
func (f *flows) store(into originSet, held originSet) bool {
	grew := false
	for o := range into {
		if isStorage(o) {
			grew = f.content(o).addAll(held) || grew
		}
	}
	return grew
}

// isStorage reports whether o names storage that code can store in.
func isStorage(o origin) bool {
	switch o.Kind {
	case originParam, originGlobal, originLocal, originFresh, originUnknown:
		return true
	case originLiteral, originFunc, originCopy, originTyped, originUntold, originGiven:
		return false
	}
	return true
}

// content is what the code stores in the storage o names.
func (f *flows) content(o origin) originSet {
	if o.Kind == originLocal {
		return f.holder(o.Var)
	}
	set, ok := f.Held[o]
	if !ok {
		set = originSet{}
		f.Held[o] = set
	}
	return set
}

// stepValues lets each value the code builds that isn't a reference, such
// as a struct, hold what any storage that holds it does, since the code
// fills it there, and reports whether any set grew.
func (f *flows) stepValues() bool {
	grew := false
	for _, set := range f.Vars {
		grew = f.fillValues(set) || grew
	}
	for _, set := range slices.Collect(maps.Values(f.Held)) {
		grew = f.fillValues(set) || grew
	}
	return grew
}

// fillValues lets each value in held that isn't a reference hold what held
// names.
func (f *flows) fillValues(held originSet) bool {
	grew := false
	for o := range maps.Clone(held) {
		if o.Kind == originFresh && o.Site != nil && holdsInline(f.Info.TypeOf(o.Site)) {
			grew = f.content(o).addAll(held) || grew
		}
	}
	return grew
}

// holdsInline reports whether a value of t, or one of the several results
// that t is the types of, holds references in itself, as a struct can,
// rather than being one.
func holdsInline(t types.Type) bool {
	if results, ok := t.(*types.Tuple); ok {
		return slices.ContainsFunc(slices.Collect(results.Variables()), func(v *types.Var) bool { return holdsInline(v.Type()) })
	}
	return !isReference(t) && (t == nil || mayReach(t, map[types.Type]bool{}))
}

// stepLoop lets the variables of a range over a function hold what a
// function literal it ranges over can pass the loop's body: what any call
// in the literal passes, since the literal can give the body to what it
// calls.
func (f *flows) stepLoop(loop *ast.RangeStmt) bool {
	passed := originSet{}
	for o := range f.of(loop.X) {
		if o.Kind == originLiteral {
			passed.addAll(f.passedIn(o.Lit))
		}
	}
	grew := false
	for _, dst := range []ast.Expr{loop.Key, loop.Value} {
		if dst != nil {
			grew = f.assign(dst, passed) || grew
		}
	}
	return grew
}

// passedIn is what every call in lit passes.
func (f *flows) passedIn(lit *ast.FuncLit) originSet {
	passed := originSet{}
	for _, call := range f.Calls {
		if lit.Pos() <= call.Pos() && call.End() <= lit.End() {
			passed.addAll(f.passedBy(call))
		}
	}
	return passed
}

// assign lets dst, a local variable or the storage dst is in, hold what
// given names, and reports whether any set grew.
func (f *flows) assign(dst ast.Expr, given originSet) bool {
	v, ok := f.localVar(dst)
	if !ok {
		return f.store(f.storing(dst), given)
	}
	grew := f.holder(v).addAll(given)
	return f.isHolder(v).addAll(given) || grew
}

// stepEdge applies e once, and reports whether any set grew.
func (f *flows) stepEdge(e flowEdge) bool {
	if e.Lit != nil {
		return f.result(e.Lit).addAll(f.of(e.Src))
	}
	from := f.into(e.Dst.Type(), e.Src)
	f.narrowResults(from, e.Dst.Type(), e.Src)
	grew := f.holder(e.Dst).addAll(from)
	switch e.Holds {
	case holdWhole:
		grew = f.isHolder(e.Dst).addAll(f.isOf(e.Src)) || grew
	case holdElement:
		grew = f.isHolder(e.Dst).addAll(from) || grew
	}
	return grew
}

// result is what a call of lit can give, as the sets stand.
func (f *flows) result(lit *ast.FuncLit) originSet {
	set, ok := f.Results[lit]
	if !ok {
		set = originSet{}
		f.Results[lit] = set
	}
	return set
}

func (f *flows) isHolder(obj types.Object) originSet {
	set, ok := f.Is[obj]
	if !ok {
		set = originSet{}
		f.Is[obj] = set
	}
	return set
}

// isOf is every place the value e gives can be, where of is every place it
// can be or reach: for a pointer, slice, map or channel, the storage it
// refers to, whatever the code stores there. They differ for a local
// variable of an interface, pointer, slice, map or channel type or a type
// parameter, which no code takes the address of, and which isn't a
// parameter of a literal: a callee can change what such a variable reaches,
// but only an assignment of it can change which value it is. A slice of a
// slice or a pointer refers to what it does, and what append gives refers
// to what its slice does or to a new array.
func (f *flows) isOf(e ast.Expr) originSet {
	switch x := ast.Unparen(e).(type) {
	case *ast.SliceExpr:
		switch t := f.Info.TypeOf(x.X); {
		case isReference(t):
			return f.isOf(x.X)
		case isArray(t):
			return f.storing(x.X)
		default:
			return f.of(e)
		}
	case *ast.CallExpr:
		return f.isOfCall(x)
	case *ast.Ident:
		return f.isOfIdent(x)
	case *ast.TypeAssertExpr:
		return f.isOf(x.X)
	case *ast.UnaryExpr:
		return f.isOfUnary(x)
	case *ast.CompositeLit:
		if isReference(f.Info.TypeOf(x)) {
			return originSet{siteOrigin(x): true}
		}
		return f.of(e)
	default:
		return f.of(e)
	}
}

// isOfUnary is isOf of x: of an address, the storage it is of, and
// otherwise of.
func (f *flows) isOfUnary(x *ast.UnaryExpr) originSet {
	if x.Op != token.AND {
		return f.of(x)
	}
	if _, ok := ast.Unparen(x.X).(*ast.CompositeLit); ok {
		return originSet{siteOrigin(x): true}
	}
	return f.storing(x.X)
}

// isOfCall is isOf of a call: of what append gives, its slice's or a new
// array, of what a conversion gives, what it converts, or anything too
// where givesUntraced reports so, of a collection that the catalog says
// the call makes, that one, and otherwise what the call gives, which the code
// can have stored more in since.
func (f *flows) isOfCall(call *ast.CallExpr) originSet {
	if tv, ok := f.Info.Types[call.Fun]; ok && tv.IsType() && len(call.Args) == 1 && isReference(tv.Type) {
		set := maps.Clone(f.isOf(call.Args[0]))
		if f.copiesString(call, tv.Type) {
			set[siteOrigin(call)] = true
		}
		if f.givesUntraced(call, tv.Type) {
			set[newOrigin(originUnknown)] = true
		}
		return set
	}
	if f.Claims.isNewCollection(call) {
		return originSet{siteOrigin(call): true}
	}
	b, ok := calleeOf(f.Info, call).(*types.Builtin)
	if !ok || b.Name() != "append" || len(call.Args) == 0 {
		return f.given(call)
	}
	set := maps.Clone(f.isOf(call.Args[0]))
	set[siteOrigin(call)] = true
	return set
}

// given is every place the value e gives can come from, or reach when the
// code came by it.
func (f *flows) given(e ast.Expr) originSet {
	set := f.ofValue(e)
	set.addAll(f.ofAddress(e))
	return set
}

// isReference reports whether a value of t refers to other storage as a
// whole, which only assigning the value can change: an interface, a
// pointer, an unsafe.Pointer, a slice, a map, a channel or a type parameter
// that allows no array, whose elements code can assign.
func isReference(t types.Type) bool {
	if t == nil {
		return false
	}
	if types.IsInterface(t) {
		return !mayBeArray(t)
	}
	switch u := types.Unalias(t).Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Chan:
		return true
	case *types.Basic:
		return u.Kind() == types.UnsafePointer
	default:
		return false
	}
}

func (f *flows) isOfIdent(id *ast.Ident) originSet {
	v, ok := f.objectOf(id).(*types.Var)
	if !ok || isPackageLevel(v) || f.Addressed[v] || !isReference(v.Type()) {
		return f.of(id)
	}
	if _, isLiteralParam := f.Literals[v]; isLiteralParam {
		return f.of(id)
	}
	set := originSet{}
	if is, ok := f.Is[v]; ok {
		set.addAll(is)
	}
	return set
}

// isAsPassed reports whether e is a parameter of the function, or a field
// of one that the code reaches through no pointer, that still holds what
// the function's caller passed: no code assigns any of the parameter or
// takes its address.
func (f *flows) isAsPassed(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.SelectorExpr:
		selection, ok := f.Info.Selections[x]
		return ok && selection.Kind() == types.FieldVal && !selection.Indirect() && f.isAsPassed(x.X)
	case *ast.Ident:
		v, ok := f.objectOf(x).(*types.Var)
		if !ok || f.Assigned[v] || f.Addressed[v] {
			return false
		}
		_, isLiteralParam := f.Literals[v]
		is, ok := f.Is[v]
		return ok && !isLiteralParam && is[varOrigin(originParam, v)]
	default:
		return false
	}
}

func (f *flows) holder(obj types.Object) originSet {
	set, ok := f.Vars[obj]
	if !ok {
		set = originSet{}
		f.Vars[obj] = set
	}
	return set
}

// stepCall lets the storage that each operand the callee can change reaches,
// its receiver and the func value it calls among them, hold what every
// operand reaches, since the callee can link them, and lets each parameter of a literal the
// call can run hold what the call passes: a literal it calls the argument
// in its place, and a literal an operand can give, which the callee can run
// with any operand, every operand.
func (f *flows) stepCall(call *ast.CallExpr) bool {
	all := f.passedBy(call)
	grew := f.linkOperands(call, all)
	for o := range f.of(call.Fun) {
		if o.Kind == originLiteral {
			grew = f.bindLiteral(o.Lit, call.Args) || grew
		}
	}
	return f.bindPassed(callOperands(call), all) || grew
}

// passedBy is everything the callee of call can reach through what the call
// passes it: what each operand reaches, what the func value it calls holds,
// and what each function literal among them gives when it is called.
func (f *flows) passedBy(call *ast.CallExpr) originSet {
	all := originSet{}
	for _, a := range callOperands(call) {
		all.addAll(f.passing(call, a))
	}
	if calleeOf(f.Info, call) == nil {
		for o := range f.of(call.Fun) {
			if isStorage(o) {
				all[o] = true
			}
		}
	}
	f.addResults(all)
	return all
}

// addResults adds to set what each function literal it holds, or that one
// gives, gives when it is called.
func (f *flows) addResults(set originSet) {
	seen := map[*ast.FuncLit]bool{}
	for more := true; more; {
		more = false
		for o := range maps.Clone(set) {
			if o.Kind == originLiteral && !seen[o.Lit] {
				seen[o.Lit] = true
				more = true
				set.addAll(f.result(o.Lit))
			}
		}
	}
}

// bindPassed lets each parameter of a literal that one of operands can give,
// or that such a literal gives when it is called, hold all, what the call
// passes.
func (f *flows) bindPassed(operands []ast.Expr, all originSet) bool {
	grew := false
	for _, a := range operands {
		given := f.of(a)
		f.addResults(given)
		for o := range given {
			if o.Kind != originLiteral {
				continue
			}
			for _, p := range literalParams(f.Info, o.Lit) {
				grew = f.holder(p).addAll(all) || grew
			}
		}
	}
	return grew
}

// literalParams lists the parameters a function literal declares.
func literalParams(info *types.Info, lit *ast.FuncLit) []*types.Var {
	var params []*types.Var
	for _, name := range fieldNames(lit.Type.Params) {
		if v, ok := info.Defs[name].(*types.Var); ok {
			params = append(params, v)
		}
	}
	return params
}

// callOperands lists a call's arguments and, for a method call, the value
// it calls the method on.
func callOperands(call *ast.CallExpr) []ast.Expr {
	operands := append([]ast.Expr{}, call.Args...)
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		operands = append(operands, sel.X)
	}
	return operands
}

// bindLiteral lets each parameter of a literal hold what a call of it with
// args passes in its place, or, where the one argument is a call with
// several results, what any of them can be.
func (f *flows) bindLiteral(lit *ast.FuncLit, args []ast.Expr) bool {
	grew := false
	params := literalParams(f.Info, lit)
	if several, ok := severalResults(f.Info, args); ok {
		for _, p := range params {
			grew = f.holder(p).addAll(f.of(several)) || grew
		}
		return grew
	}
	for i, arg := range args {
		if len(params) == 0 {
			break
		}
		p := params[min(i, len(params)-1)]
		grew = f.holder(p).addAll(f.into(p.Type(), arg)) || grew
	}
	return grew
}

// isTraced reports whether e's value can reach other storage, so where it
// comes from matters.
func (f *flows) isTraced(e ast.Expr) bool {
	t := f.Info.TypeOf(e)
	return t == nil || mayReach(t, map[types.Type]bool{})
}

// mayReach reports whether a value of t can reach storage other than its
// own: whether it is or holds a pointer, slice, map, chan, func, interface,
// unsafe.Pointer or a value of a type parameter.
func mayReach(t types.Type, seen map[types.Type]bool) bool {
	if seen[t] {
		return false
	}
	seen[t] = true
	switch u := types.Unalias(t).(type) {
	case *types.Named:
		return mayReach(u.Underlying(), seen)
	case *types.Basic:
		return u.Kind() == types.UnsafePointer
	case *types.Array:
		return mayReach(u.Elem(), seen)
	case *types.Struct:
		return slices.ContainsFunc(structFields(u), func(v *types.Var) bool { return mayReach(v.Type(), seen) })
	case *types.Tuple:
		return slices.ContainsFunc(slices.Collect(u.Variables()), func(v *types.Var) bool { return mayReach(v.Type(), seen) })
	default:
		return true
	}
}

// refersOn reports whether what a value of t refers to can reach other
// storage in its turn, so code given the value can store a reference there,
// or follow one: not so of a pointer to a number.
func refersOn(t types.Type) bool {
	if t == nil || types.IsInterface(t) {
		return true
	}
	reaches := func(held types.Type) bool { return mayReach(held, map[types.Type]bool{}) }
	switch u := types.Unalias(t).Underlying().(type) {
	case *types.Pointer:
		return reaches(u.Elem())
	case *types.Slice:
		return reaches(u.Elem())
	case *types.Chan:
		return reaches(u.Elem())
	case *types.Map:
		return reaches(u.Key()) || reaches(u.Elem())
	default:
		return reaches(t)
	}
}

// of is every place the value e gives can come from, or reach, as the sets
// stand. A value that reaches no other storage comes from nowhere that
// matters, unless it has methods: then it is a copy of each parameter and
// package-level variable it can come from. An address reaches where the
// storage it is of can be, whatever the type of what that holds. The value
// is typed too, where its type has methods or holds a type that does, for
// wherever the code puts it to have as another type.
func (f *flows) of(e ast.Expr) originSet {
	set := f.within(e)
	f.addType(set, e)
	return set
}

// within is of where the code takes the value only as the type that e has.
func (f *flows) within(e ast.Expr) originSet {
	set := f.given(e)
	t := f.Info.TypeOf(e)
	if f.refersOn(t) {
		f.follow(set)
	}
	if !f.suppliesCode(t) {
		deleteTypes(set)
	}
	return set
}

// into is of where the code puts the value in a place of type t, nil where
// nothing says: only an interface, or a value of a type parameter, takes a
// value of another type than its own.
func (f *flows) into(t types.Type, e ast.Expr) originSet {
	if t == nil || isDynamicReceiver(t) {
		return f.of(e)
	}
	return f.within(e)
}

// stored lists, in order, everything the code stores in the storage o
// names, and in the storage that reaches, once the sets stand.
func (f *flows) stored(o origin) []origin {
	set := maps.Clone(f.held(o))
	f.follow(set)
	return sortedOrigins(set)
}

// follow adds to set everything the code stores in the storage it names,
// and in the storage that reaches.
func (f *flows) follow(set originSet) {
	pending := make([]origin, 0, len(set))
	for o := range set {
		pending = append(pending, o)
	}
	for len(pending) > 0 {
		o := pending[len(pending)-1]
		pending = append(pending[:len(pending)-1], f.newlyHeld(o, set)...)
	}
}

// newlyHeld adds to set what the code stores in the storage o names, and
// lists what of that set didn't have.
func (f *flows) newlyHeld(o origin, set originSet) []origin {
	if !isStorage(o) {
		return nil
	}
	var added []origin
	for held := range f.held(o) {
		if !set[held] {
			set[held] = true
			added = append(added, held)
		}
	}
	return added
}

// held is what the code stores in the storage o names, which is nothing
// where it stores nothing there.
func (f *flows) held(o origin) originSet {
	if o.Kind == originLocal {
		if set, ok := f.Vars[o.Var]; ok {
			return set
		}
		return originSet{}
	}
	if set, ok := f.Held[o]; ok {
		return set
	}
	return originSet{}
}

// ofAddress is every place the storage that e takes the address of can be
// in, where e takes one: by &, by slicing an array, or by calling a method
// with a pointer receiver on a value that isn't a pointer.
func (f *flows) ofAddress(e ast.Expr) originSet {
	if f.AddressTaken[e] {
		return f.storing(e)
	}
	switch x := e.(type) {
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return f.storing(x.X)
		}
	case *ast.SliceExpr:
		if isArray(f.Info.TypeOf(x.X)) {
			return f.storing(x.X)
		}
	}
	return originSet{}
}

// storing is every place the storage that holds e can be: the variable that
// e is or is a part of, or, where the code reaches e through a pointer, a
// slice or a map, each place that can refer to.
func (f *flows) storing(e ast.Expr) originSet {
	switch x := e.(type) {
	case *ast.Ident:
		if v, ok := f.objectOf(x).(*types.Var); ok {
			if isPackageLevel(v) {
				return originSet{varOrigin(originGlobal, v): true}
			}
			return originSet{varOrigin(originLocal, v): true}
		}
	case *ast.ParenExpr:
		return f.storing(x.X)
	case *ast.SelectorExpr:
		return f.storingField(x)
	case *ast.IndexExpr:
		return f.storingElement(x)
	case *ast.StarExpr:
		return f.isOf(x.X)
	}
	return originSet{}
}

// storingElement is storing of x, an element: what holds the array it is of,
// or each place that what it indexes refers to, or both where what it
// indexes has a type parameter's type that allows an array and others.
func (f *flows) storingElement(x *ast.IndexExpr) originSet {
	t := f.Info.TypeOf(x.X)
	if isArray(t) {
		return f.storing(x.X)
	}
	if !mayBeArray(t) {
		return f.isOf(x.X)
	}
	set := maps.Clone(f.isOf(x.X))
	set.addAll(f.storing(x.X))
	return set
}

// storingField is storing of x: a field, or another package's variable. The
// code can reach a field that a struct has from one it embeds through a
// pointer the struct holds, which x doesn't show.
func (f *flows) storingField(x *ast.SelectorExpr) originSet {
	sel, ok := f.Info.Selections[x]
	switch {
	case !ok:
		return f.storing(x.Sel)
	case sel.Indirect() && len(sel.Index()) == 1:
		return f.isOf(x.X)
	case sel.Indirect():
		return f.of(x.X)
	default:
		return f.storing(x.X)
	}
}

// isArray reports whether every value of t is an array.
func isArray(t types.Type) bool {
	underlying, ok := underlyingTypes(t)
	return ok && !slices.ContainsFunc(underlying, func(u types.Type) bool { return !isArrayType(u) })
}

// mayBeArray reports whether some value of t is an array whose elements code
// can select, which it can't where the check can't list the types of t.
func mayBeArray(t types.Type) bool {
	underlying, ok := underlyingTypes(t)
	return ok && slices.ContainsFunc(underlying, isArrayType)
}

func isArrayType(underlying types.Type) bool {
	_, ok := underlying.(*types.Array)
	return ok
}

// ofValue is of for what the value e gives is or holds, whatever e takes
// the address of.
func (f *flows) ofValue(e ast.Expr) originSet {
	if e == nil {
		return originSet{}
	}
	if tv, ok := f.Info.Types[e]; ok && (tv.IsType() || tv.Value != nil || tv.IsNil()) {
		return originSet{}
	}
	if f.isTraced(e) {
		return f.ofExpr(e)
	}
	if !f.hasMethods(f.Info.TypeOf(e)) {
		return originSet{}
	}
	copies := originSet{}
	for o := range f.ofExpr(e) {
		switch o.Kind {
		case originParam, originGlobal, originCopy:
			copies[varOrigin(originCopy, o.Var)] = true
		case originGiven:
			copies[o] = true
		case originLiteral, originFunc, originFresh, originLocal, originUnknown, originTyped, originUntold:
		}
	}
	return copies
}

// hasMethods reports whether a value of t is or holds a value of a type
// with methods, or of a type parameter, which can stand for one.
func (f *flows) hasMethods(t types.Type) bool {
	has, ok := f.Methods[t]
	if !ok {
		reached := typesReached(t)
		has = slices.ContainsFunc(slices.Concat(reached.Concrete, reached.Held), func(n *types.Named) bool {
			return types.NewMethodSet(types.NewPointer(n)).Len() > 0
		})
		has = has || slices.ContainsFunc(reached.Dynamic, func(d types.Type) bool { return !isPlainInterface(d) })
		f.Methods[t] = has
	}
	return has
}

func (f *flows) ofExpr(e ast.Expr) originSet {
	switch x := e.(type) {
	case *ast.Ident:
		return f.ofName(x)
	case *ast.ParenExpr:
		return f.within(x.X)
	case *ast.SelectorExpr:
		return f.ofSelector(x)
	case *ast.IndexExpr:
		return f.within(x.X)
	case *ast.IndexListExpr:
		return f.within(x.X)
	case *ast.SliceExpr:
		return f.within(x.X)
	case *ast.StarExpr:
		return f.within(x.X)
	case *ast.TypeAssertExpr:
		return f.within(x.X)
	case *ast.UnaryExpr:
		return f.ofUnary(x)
	case *ast.CallExpr:
		return f.ofCall(x)
	case *ast.CompositeLit:
		return f.ofComposite(x)
	case *ast.FuncLit:
		return originSet{literalOrigin(x): true}
	default:
		return originSet{newOrigin(originUnknown): true}
	}
}

// ofName is ofObject of what id names, which can be an instance of a
// generic function.
func (f *flows) ofName(id *ast.Ident) originSet {
	set := f.ofObject(f.objectOf(id))
	if fn, ok := f.Info.Uses[id].(*types.Func); ok {
		f.addInstance(set, id, fn)
	}
	return set
}

func (f *flows) ofObject(object types.Object) originSet {
	switch obj := object.(type) {
	case *types.Var:
		if isPackageLevel(obj) {
			return originSet{varOrigin(originGlobal, obj): true}
		}
		set := originSet{}
		if held, ok := f.Vars[obj]; ok {
			set.addAll(held)
		}
		return set
	case *types.Func:
		return originSet{funcOrigin(obj): true}
	default:
		return originSet{}
	}
}

func (f *flows) ofSelector(x *ast.SelectorExpr) originSet {
	sel, ok := f.Info.Selections[x]
	if !ok {
		return f.ofName(x.Sel)
	}
	switch sel.Kind() {
	case types.FieldVal:
		return f.within(x.X)
	case types.MethodVal:
		set := f.within(x.X)
		if isDynamicSelection(sel) {
			f.addDynamic(set, sel.Obj())
		} else if fn, ok := sel.Obj().(*types.Func); ok {
			set[funcOrigin(fn)] = true
			if !f.suppliesCode(f.Info.TypeOf(x.X)) {
				// The func value runs that method, and no other of the
				// type of the value it is bound to.
				deleteTypes(set)
			}
			f.addInstance(set, x, fn)
		}
		return set
	case types.MethodExpr:
		set := f.ofObject(sel.Obj())
		if fn, ok := sel.Obj().(*types.Func); ok {
			f.addInstance(set, x, fn)
		}
		return set
	default:
		return originSet{newOrigin(originUnknown): true}
	}
}

func (f *flows) ofUnary(x *ast.UnaryExpr) originSet {
	set := originSet{}
	set.addAll(f.within(x.X))
	if x.Op == token.AND {
		if _, ok := ast.Unparen(x.X).(*ast.CompositeLit); ok {
			set[siteOrigin(x)] = true
		}
	}
	return set
}

func (f *flows) ofComposite(x *ast.CompositeLit) originSet {
	set := originSet{siteOrigin(x): true}
	for i, elt := range x.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			field, isField := f.Info.Uses[identOf(kv.Key)].(*types.Var)
			if isField && field.IsField() {
				set.addAll(f.into(field.Type(), kv.Value))
				continue
			}
			set.addAll(f.of(kv.Key))
			set.addAll(f.into(f.elementType(x, i), kv.Value))
			continue
		}
		set.addAll(f.into(f.elementType(x, i), elt))
	}
	return set
}

func identOf(e ast.Expr) *ast.Ident {
	id, _ := e.(*ast.Ident)
	return id
}

// ofCall is what a call gives: a value that reaches what it was passed, or,
// for a function the check judges, a value it builds, whose methods that
// judgment covers. A call of code a caller supplied gives what that code
// gives, which is the caller's too. A collection that the catalog says the
// call makes reaches what the call was passed only through its elements, so
// where those hold no reference and no methods it reaches nothing.
func (f *flows) ofCall(call *ast.CallExpr) originSet {
	if tv, ok := f.Info.Types[call.Fun]; ok && tv.IsType() {
		return f.ofConversion(call, tv.Type)
	}
	callee := calleeOf(f.Info, call)
	if b, ok := callee.(*types.Builtin); ok {
		return f.ofBuiltin(b, call)
	}
	if f.givesUnlinked(call) {
		return originSet{siteOrigin(call): true}
	}
	set := f.passedBy(call)
	if fn, ok := callee.(*types.Func); ok && !isDynamicMethod(f.Info, call) {
		set[siteOrigin(call)] = true
		f.addUntold(set, call, fn.Origin())
		return set
	}
	set.addAll(f.ofFuncValueCall(call))
	return set
}

// ofConversion is what call, a conversion to target, gives: the reference it
// converts, or a new value that reaches what the one it converts does, such as
// the slice that it copies a string into. A pointer that givesUntraced reports
// of can be to anything.
func (f *flows) ofConversion(call *ast.CallExpr, target types.Type) originSet {
	set := originSet{}
	if !isReference(target) || f.copiesString(call, target) {
		set[siteOrigin(call)] = true
	}
	if len(call.Args) != 1 {
		return set
	}
	set.addAll(f.of(call.Args[0]))
	if f.givesUntraced(call, target) {
		set[newOrigin(originUnknown)] = true
	}
	return set
}

// copiesString reports whether call, a conversion to target, can copy a
// string into a new slice.
func (f *flows) copiesString(call *ast.CallExpr, target types.Type) bool {
	targets, _ := underlyingTypes(target)
	return len(call.Args) == 1 && slices.ContainsFunc(targets, isSlice) &&
		mayBe(f.Info.TypeOf(call.Args[0]), func(allowed types.Type) bool { return isString(allowed.Underlying()) })
}

func isSlice(underlying types.Type) bool {
	_, ok := underlying.(*types.Slice)
	return ok
}

// givesUnlinked reports whether call gives a collection that it makes, whose
// elements hold no reference and no methods, so that nothing the call was
// passed can be reached through it.
func (f *flows) givesUnlinked(call *ast.CallExpr) bool {
	t := f.Info.TypeOf(call)
	return f.Claims.isNewCollection(call) && !f.refersOn(t) && !f.hasMethods(t)
}

// ofFuncValueCall is what a call of a func value or a dynamic method gives,
// by where the func value comes from.
func (f *flows) ofFuncValueCall(call *ast.CallExpr) originSet {
	set := originSet{}
	for o := range f.of(call.Fun) {
		switch o.Kind {
		case originLiteral:
			set.addAll(f.result(o.Lit))
			set[siteOrigin(call)] = true
		case originFunc:
			set[siteOrigin(call)] = true
			f.addUntold(set, call, o.Func)
		case originUntold:
			set[siteOrigin(call)] = true
			f.addUntold(set, call, nil)
		case originTyped:
			// A method of what a type parameter stands for gives what the
			// function's caller supplied, or the call of it fails.
			if len(f.ownMethods(o.Type)) > 0 {
				set[siteOrigin(call)] = true
				f.addUntold(set, call, nil)
			}
		case originFresh, originLocal:
			set[o] = true
			set[siteOrigin(call)] = true
			f.addUntold(set, call, nil)
		case originParam, originCopy:
			set[o] = true
			set[varOrigin(originGiven, o.Var)] = true
		case originGlobal, originUnknown, originGiven:
			set[o] = true
		}
	}
	return set
}

// ofBuiltin is what a call of a predeclared function gives. What append
// gives shares its first argument's array, and holds copies of the
// elements it adds, so it reaches what those reach, not the slice a call
// spreads into them. What recover gives was thrown by any code at all.
func (f *flows) ofBuiltin(b *types.Builtin, call *ast.CallExpr) originSet {
	set := originSet{siteOrigin(call): true}
	if b.Name() == "recover" {
		set[newOrigin(originUnknown)] = true
		return set
	}
	within := f.Claims.startsWithin(call)
	for i, a := range call.Args {
		if b.Name() == "append" && i > 0 && i == len(call.Args)-1 && call.Ellipsis.IsValid() && !f.elementsReach(a) {
			continue
		}
		// A start that the call takes no more from than its storage holds
		// leads only to that storage.
		if start, ok := ast.Unparen(a).(*ast.CallExpr); ok && slices.Contains(within, start) {
			set.addAll(f.of(start.Args[0]))
			continue
		}
		set.addAll(f.of(a))
	}
	if f.Claims.givesUntracedStart(b, call) {
		set[newOrigin(originUnknown)] = true
	}
	return set
}

// elementsReach reports whether the elements of the slice e gives can
// reach other storage.
func (f *flows) elementsReach(e ast.Expr) bool {
	s, ok := coreType(f.Info.TypeOf(e)).(*types.Slice)
	return !ok || mayReach(s.Elem(), map[types.Type]bool{})
}

// calleeOf is the declared function or predeclared function a call names,
// or nil for a call of a func value or a conversion.
func calleeOf(info *types.Info, call *ast.CallExpr) types.Object {
	fun := ast.Unparen(call.Fun)
	switch x := fun.(type) {
	case *ast.IndexExpr:
		fun = x.X
	case *ast.IndexListExpr:
		fun = x.X
	}
	switch x := ast.Unparen(fun).(type) {
	case *ast.Ident:
		return calleeObject(info.Uses[x])
	case *ast.SelectorExpr:
		if sel, ok := info.Selections[x]; ok {
			if sel.Kind() == types.FieldVal {
				return nil
			}
			return sel.Obj()
		}
		return calleeObject(info.Uses[x.Sel])
	default:
		return nil
	}
}

func calleeObject(object types.Object) types.Object {
	switch object.(type) {
	case *types.Func, *types.Builtin:
		return object
	default:
		return nil
	}
}

// isDynamicMethod reports whether call calls a method whose code the
// dynamic type of an interface value, or of a value of a type parameter,
// supplies.
func isDynamicMethod(info *types.Info, call *ast.CallExpr) bool {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	selection, ok := info.Selections[sel]
	return ok && isDynamicSelection(selection)
}

// isDynamicSelection reports whether selection is of an interface's method,
// or of one a type parameter's constraint has: through a value of it, one
// of a struct that embeds it, or either's type.
func isDynamicSelection(selection *types.Selection) bool {
	fn, ok := selection.Obj().(*types.Func)
	return ok && isInterfaceMethod(fn)
}

func isDynamicReceiver(t types.Type) bool {
	if _, ok := types.Unalias(t).(*types.TypeParam); ok {
		return true
	}
	return types.IsInterface(t)
}

// isPackageLevel reports whether v is a package-level variable.
func isPackageLevel(v *types.Var) bool {
	return v.Pkg() != nil && !v.IsField() && v.Parent() == v.Pkg().Scope()
}

// isPlainInterface reports whether t is an interface, and not a type
// parameter.
func isPlainInterface(t types.Type) bool {
	_, isParam := types.Unalias(t).(*types.TypeParam)
	return !isParam && types.IsInterface(t)
}
