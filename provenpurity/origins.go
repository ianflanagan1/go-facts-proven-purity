package provenpurity

import (
	"go/ast"
	"go/token"
	"go/types"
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
	// originFresh is a value code the check reads builds: a composite
	// literal, a make, a new, or a result of a call to a function the check
	// judges, whose built values that judgment covers.
	originFresh originKind = "fresh"
	// originUnknown is a value the check can't trace, such as what recover
	// returns.
	originUnknown originKind = "unknown"
	// originCopy is a copy of what a parameter or a package-level variable
	// holds, Var, of a type that reaches no other storage but has methods:
	// no change to it reaches the variable, but code can still run its
	// methods, as when it is converted to an interface.
	originCopy originKind = "copy"
)

// origin is one place a value can come from. Var is set for a parameter or
// a global, Lit for a literal and Func for a func.
type origin struct {
	Kind originKind
	Var  *types.Var
	Lit  *ast.FuncLit
	Func *types.Func
}

func newOrigin(kind originKind) origin {
	return origin{Kind: kind, Var: nil, Lit: nil, Func: nil}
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

// flowEdge says that whatever src can give, the holder dst can hold.
type flowEdge struct {
	Dst types.Object
	Lit *ast.FuncLit
	Src ast.Expr
	// Holds is how much of dst the edge assigns.
	Holds holdKind
}

// holdKind is how much of a variable an assignment assigns.
type holdKind int

const (
	// holdPart is a field, an element or what a pointer points to: the
	// variable reaches the value.
	holdPart holdKind = iota
	// holdWhole is the whole variable, which is then what src gives.
	holdWhole
	// holdElement is the whole variable, which is then an element of what
	// src gives.
	holdElement
)

// flows is a flow-insensitive account of where each variable's value in
// one function can come from: a variable holds anything any assignment to
// it, or to any part of it, gives. Only values whose type can reach other
// storage (a pointer, slice, map, chan, func, interface or a type
// parameter, or an array or struct of one) are traced; a value of any other
// type is a copy no change to can reach a caller's.
type flows struct {
	Info     *types.Info
	Vars     map[types.Object]originSet
	Results  map[*ast.FuncLit]originSet
	Literals map[*types.Var]*ast.FuncLit
	Edges    []flowEdge
	Calls    []*ast.CallExpr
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
}

func emptyFlows(info *types.Info) *flows {
	return &flows{
		Info:         info,
		Vars:         map[types.Object]originSet{},
		Results:      map[*ast.FuncLit]originSet{},
		Literals:     map[*types.Var]*ast.FuncLit{},
		Edges:        nil,
		Calls:        nil,
		Is:           map[types.Object]originSet{},
		Addressed:    map[types.Object]bool{},
		Assigned:     map[types.Object]bool{},
		AddressTaken: map[ast.Expr]bool{},
		Methods:      map[types.Type]bool{},
	}
}

// newFlows traces the function whose type and body are given, with its
// receiver if it has one, to a fixed point.
func newFlows(info *types.Info, recv *ast.FieldList, typ *ast.FuncType, body ast.Node) *flows {
	f := emptyFlows(info)
	f.seedParams(recv, nil)
	f.seedParams(typ.Params, nil)
	if body != nil {
		ast.Inspect(body, f.collect)
	}
	for f.step() {
	}
	return f
}

// newInitFlows traces nodes, package-level initializers or init functions'
// bodies, together, as one body.
func newInitFlows(info *types.Info, nodes []ast.Node) *flows {
	f := emptyFlows(info)
	for _, n := range nodes {
		ast.Inspect(n, f.collect)
	}
	for f.step() {
	}
	return f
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
			f.Vars[v] = originSet{origin{Kind: originParam, Var: v, Lit: nil, Func: nil}: true}
			f.Is[v] = originSet{origin{Kind: originParam, Var: v, Lit: nil, Func: nil}: true}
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
	case *ast.RangeStmt:
		f.edgeTo(n.Key, n.X, holdElement)
		f.edgeTo(n.Value, n.X, holdElement)
	case *ast.TypeSwitchStmt:
		f.collectTypeSwitch(n)
	case *ast.SendStmt:
		f.edgeTo(n.Chan, n.Value, holdPart)
	case *ast.UnaryExpr:
		if root := rootIdent(n.X); n.Op == token.AND && root != nil {
			f.Addressed[f.objectOf(root)] = true
		}
	case *ast.SelectorExpr:
		f.collectImplicitAddress(n)
	case *ast.CallExpr:
		f.Calls = append(f.Calls, n)
	}
	return true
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
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		ret, ok := n.(*ast.ReturnStmt)
		if ok {
			for _, r := range ret.Results {
				f.Edges = append(f.Edges, flowEdge{Dst: nil, Lit: lit, Src: r, Holds: holdWhole})
			}
		}
		_, nested := n.(*ast.FuncLit)
		return !nested
	})
}

// edgeTo records that what src gives, the variable at the root of dst
// holds: assigning a field, an element, or through a pointer makes the
// root reach the value. holds is how much of dst an assignment of all of
// it assigns.
func (f *flows) edgeTo(dst ast.Expr, src ast.Expr, holds holdKind) {
	if dst == nil {
		return
	}
	root := rootIdent(dst)
	if root == nil {
		return
	}
	assigned := holds
	if _, whole := ast.Unparen(dst).(*ast.Ident); !whole {
		assigned = holdPart
	}
	f.edge(f.objectOf(root), src, assigned)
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

// step applies every edge once, and every call's flow between its
// arguments and into the parameters of each literal it can call, and
// reports whether any set grew.
func (f *flows) step() bool {
	grew := false
	for _, e := range f.Edges {
		grew = f.stepEdge(e) || grew
	}
	for _, call := range f.Calls {
		grew = f.stepCall(call) || grew
	}
	return grew
}

// stepEdge applies e once, and reports whether any set grew.
func (f *flows) stepEdge(e flowEdge) bool {
	from := f.of(e.Src)
	if e.Lit != nil {
		return f.result(e.Lit).addAll(from)
	}
	grew := f.holder(e.Dst).addAll(from)
	switch e.Holds {
	case holdWhole:
		grew = f.isHolder(e.Dst).addAll(f.isOf(e.Src)) || grew
	case holdElement:
		grew = f.isHolder(e.Dst).addAll(from) || grew
	case holdPart:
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
// can be or reach: for a pointer, slice, map or channel, the places what it
// refers to can be. They differ for a local variable of an interface,
// pointer, slice, map or channel type or a type parameter, which no code
// takes the address of, and which isn't a parameter of a literal: a callee
// can change what such a variable reaches, but only an assignment of it can
// change which value it is. A slice of a slice or a pointer refers to what
// it does, and what append gives refers to what its slice does or to a new
// array.
func (f *flows) isOf(e ast.Expr) originSet {
	switch x := ast.Unparen(e).(type) {
	case *ast.SliceExpr:
		if isReference(f.Info.TypeOf(x.X)) {
			return f.isOf(x.X)
		}
		return f.of(e)
	case *ast.CallExpr:
		return f.isOfCall(x)
	case *ast.Ident:
		return f.isOfIdent(x)
	default:
		return f.of(e)
	}
}

// isOfCall is isOf of a call: of what append gives, its slice's or a new
// array, and otherwise of.
func (f *flows) isOfCall(call *ast.CallExpr) originSet {
	b, ok := calleeOf(f.Info, call).(*types.Builtin)
	if !ok || b.Name() != "append" || len(call.Args) == 0 {
		return f.of(call)
	}
	set := f.isOf(call.Args[0])
	set[newOrigin(originFresh)] = true
	return set
}

// isReference reports whether a value of t refers to other storage as a
// whole, which only assigning the value can change: an interface, a
// pointer, a slice, a map, a channel or a type parameter.
func isReference(t types.Type) bool {
	if t == nil {
		return false
	}
	if types.IsInterface(t) {
		return true
	}
	switch types.Unalias(t).Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Chan:
		return true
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
		return ok && !isLiteralParam && is[origin{Kind: originParam, Var: v, Lit: nil, Func: nil}]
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

// stepCall lets each argument a call passes, its receiver among them, reach
// what every other one reaches, since the callee can link them, and lets
// each parameter of a literal the call can run hold what the call passes:
// a literal it calls the argument in its place, and a literal an operand
// can give, which the callee can run with any operand, every operand.
func (f *flows) stepCall(call *ast.CallExpr) bool {
	operands := callOperands(call)
	grew := f.linkOperands(operands)
	for o := range f.of(call.Fun) {
		if o.Kind == originLiteral {
			grew = f.bindLiteral(o.Lit, call.Args) || grew
		}
	}
	return f.bindPassed(operands) || grew
}

// bindPassed lets each parameter of a literal an operand can give hold what
// every operand can give.
func (f *flows) bindPassed(operands []ast.Expr) bool {
	all := originSet{}
	var passed []*ast.FuncLit
	for _, a := range operands {
		for o := range f.of(a) {
			all[o] = true
			if o.Kind == originLiteral {
				passed = append(passed, o.Lit)
			}
		}
	}
	grew := false
	for _, lit := range passed {
		for _, p := range literalParams(f.Info, lit) {
			grew = f.holder(p).addAll(all) || grew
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

// linkOperands lets the variable at the root of each operand reach what
// every operand reaches.
func (f *flows) linkOperands(operands []ast.Expr) bool {
	if len(operands) < 2 {
		return false
	}
	all := originSet{}
	for _, a := range operands {
		all.addAll(f.of(a))
	}
	grew := false
	for _, a := range operands {
		if v, ok := f.localRoot(a); ok {
			grew = f.holder(v).addAll(all) || grew
		}
	}
	return grew
}

// localRoot is the local variable at the root of e, or of what e takes
// the address of, where e's value is traced.
func (f *flows) localRoot(e ast.Expr) (*types.Var, bool) {
	root := rootIdent(e)
	if u, ok := ast.Unparen(e).(*ast.UnaryExpr); ok && u.Op == token.AND {
		root = rootIdent(u.X)
	}
	if root == nil || !f.isTraced(e) {
		return nil, false
	}
	v, ok := f.objectOf(root).(*types.Var)
	if !ok || isPackageLevel(v) {
		return nil, false
	}
	return v, true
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
		grew = f.holder(p).addAll(f.of(arg)) || grew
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

// of is every place the value e gives can come from, as the sets stand. A
// value that reaches no other storage comes from nowhere that matters,
// unless it has methods: then it is a copy of each parameter and
// package-level variable it can come from. An address reaches where the
// storage it is of can be, whatever the type of what that holds.
func (f *flows) of(e ast.Expr) originSet {
	set := f.ofValue(e)
	set.addAll(f.ofAddress(e))
	return set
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

// storing is every place the storage that holds e can be in: the
// package-level variable that e is or is a part of, or, where the code
// reaches e through a pointer or a slice, each place that can come from. A
// local variable's storage, a parameter's among them, is the function's
// own.
func (f *flows) storing(e ast.Expr) originSet {
	switch x := e.(type) {
	case *ast.Ident:
		if v, ok := f.objectOf(x).(*types.Var); ok && isPackageLevel(v) {
			return originSet{origin{Kind: originGlobal, Var: v, Lit: nil, Func: nil}: true}
		}
	case *ast.ParenExpr:
		return f.storing(x.X)
	case *ast.SelectorExpr:
		return f.storingField(x)
	case *ast.IndexExpr:
		if isArray(f.Info.TypeOf(x.X)) {
			return f.storing(x.X)
		}
		return f.of(x.X)
	case *ast.StarExpr:
		return f.of(x.X)
	}
	return originSet{}
}

// storingField is storing of x: a field, or another package's variable.
func (f *flows) storingField(x *ast.SelectorExpr) originSet {
	sel, ok := f.Info.Selections[x]
	switch {
	case !ok:
		return f.storing(x.Sel)
	case sel.Indirect():
		return f.of(x.X)
	default:
		return f.storing(x.X)
	}
}

func isArray(t types.Type) bool {
	_, ok := coreType(t).(*types.Array)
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
			copies[origin{Kind: originCopy, Var: o.Var, Lit: nil, Func: nil}] = true
		case originLiteral, originFunc, originFresh, originUnknown:
		}
	}
	return copies
}

// hasMethods reports whether a value of t is or holds a value of a type
// with methods.
func (f *flows) hasMethods(t types.Type) bool {
	has, ok := f.Methods[t]
	if !ok {
		has = slices.ContainsFunc(typesReached(t).Concrete, func(n *types.Named) bool {
			return types.NewMethodSet(types.NewPointer(n)).Len() > 0
		})
		f.Methods[t] = has
	}
	return has
}

func (f *flows) ofExpr(e ast.Expr) originSet {
	switch x := e.(type) {
	case *ast.Ident:
		return f.ofObject(f.objectOf(x))
	case *ast.ParenExpr:
		return f.of(x.X)
	case *ast.SelectorExpr:
		return f.ofSelector(x)
	case *ast.IndexExpr:
		return f.of(x.X)
	case *ast.IndexListExpr:
		return f.of(x.X)
	case *ast.SliceExpr:
		return f.of(x.X)
	case *ast.StarExpr:
		return f.of(x.X)
	case *ast.TypeAssertExpr:
		return f.of(x.X)
	case *ast.UnaryExpr:
		return f.ofUnary(x)
	case *ast.CallExpr:
		return f.ofCall(x)
	case *ast.CompositeLit:
		return f.ofComposite(x)
	case *ast.FuncLit:
		return originSet{origin{Kind: originLiteral, Var: nil, Lit: x, Func: nil}: true}
	default:
		return originSet{newOrigin(originUnknown): true}
	}
}

func (f *flows) ofObject(object types.Object) originSet {
	switch obj := object.(type) {
	case *types.Var:
		if isPackageLevel(obj) {
			return originSet{origin{Kind: originGlobal, Var: obj, Lit: nil, Func: nil}: true}
		}
		set := originSet{}
		if held, ok := f.Vars[obj]; ok {
			set.addAll(held)
		}
		return set
	case *types.Func:
		return originSet{origin{Kind: originFunc, Var: nil, Lit: nil, Func: obj.Origin()}: true}
	default:
		return originSet{}
	}
}

func (f *flows) ofSelector(x *ast.SelectorExpr) originSet {
	sel, ok := f.Info.Selections[x]
	if !ok {
		return f.ofObject(f.Info.Uses[x.Sel])
	}
	switch sel.Kind() {
	case types.FieldVal:
		return f.of(x.X)
	case types.MethodVal:
		set := f.of(x.X)
		if fn, ok := sel.Obj().(*types.Func); ok && !isDynamicSelection(sel) {
			set[origin{Kind: originFunc, Var: nil, Lit: nil, Func: fn.Origin()}] = true
		}
		return set
	case types.MethodExpr:
		return f.ofObject(sel.Obj())
	default:
		return originSet{newOrigin(originUnknown): true}
	}
}

func (f *flows) ofUnary(x *ast.UnaryExpr) originSet {
	set := originSet{}
	set.addAll(f.of(x.X))
	if x.Op == token.AND {
		if _, ok := ast.Unparen(x.X).(*ast.CompositeLit); ok {
			set[newOrigin(originFresh)] = true
		}
	}
	return set
}

func (f *flows) ofComposite(x *ast.CompositeLit) originSet {
	set := originSet{newOrigin(originFresh): true}
	for _, elt := range x.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if _, isField := f.Info.Uses[identOf(kv.Key)].(*types.Var); !isField {
				set.addAll(f.of(kv.Key))
			}
			set.addAll(f.of(kv.Value))
			continue
		}
		set.addAll(f.of(elt))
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
// gives, which is the caller's too.
func (f *flows) ofCall(call *ast.CallExpr) originSet {
	if tv, ok := f.Info.Types[call.Fun]; ok && tv.IsType() {
		if len(call.Args) == 1 {
			return f.of(call.Args[0])
		}
		return originSet{}
	}
	callee := calleeOf(f.Info, call)
	if b, ok := callee.(*types.Builtin); ok {
		return f.ofBuiltin(b, call)
	}
	set := originSet{}
	for _, a := range callOperands(call) {
		set.addAll(f.of(a))
	}
	if _, ok := callee.(*types.Func); ok && !isDynamicMethod(f.Info, call) {
		set[newOrigin(originFresh)] = true
		return set
	}
	set.addAll(f.ofFuncValueCall(call))
	return set
}

// ofFuncValueCall is what a call of a func value or a dynamic method gives,
// by where the func value comes from.
func (f *flows) ofFuncValueCall(call *ast.CallExpr) originSet {
	set := originSet{}
	for o := range f.of(call.Fun) {
		switch o.Kind {
		case originLiteral:
			set.addAll(f.result(o.Lit))
			set[newOrigin(originFresh)] = true
		case originFunc, originFresh:
			set[newOrigin(originFresh)] = true
		case originParam, originGlobal, originUnknown, originCopy:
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
	set := originSet{newOrigin(originFresh): true}
	if b.Name() == "recover" {
		set[newOrigin(originUnknown)] = true
		return set
	}
	for i, a := range call.Args {
		if b.Name() == "append" && i > 0 && i == len(call.Args)-1 && call.Ellipsis.IsValid() && !f.elementsReach(a) {
			continue
		}
		set.addAll(f.of(a))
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
