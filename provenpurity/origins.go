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
}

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
}

// newFlows traces the function whose type and body are given, with its
// receiver if it has one, to a fixed point.
func newFlows(info *types.Info, recv *ast.FieldList, typ *ast.FuncType, body ast.Node) *flows {
	f := &flows{
		Info:     info,
		Vars:     map[types.Object]originSet{},
		Results:  map[*ast.FuncLit]originSet{},
		Literals: map[*types.Var]*ast.FuncLit{},
		Edges:    nil,
		Calls:    nil,
	}
	f.seedParams(recv, nil)
	f.seedParams(typ.Params, nil)
	if body != nil {
		ast.Inspect(body, f.collect)
	}
	for f.step() {
	}
	return f
}

// newInitFlows traces package-level initializers and init functions
// together, as one body.
func newInitFlows(info *types.Info, nodes []ast.Node) *flows {
	f := &flows{
		Info:     info,
		Vars:     map[types.Object]originSet{},
		Results:  map[*ast.FuncLit]originSet{},
		Literals: map[*types.Var]*ast.FuncLit{},
		Edges:    nil,
		Calls:    nil,
	}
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
				f.edge(f.Info.Defs[name], n.Values[i])
			} else if len(n.Values) == 1 {
				f.edge(f.Info.Defs[name], n.Values[0])
			}
		}
	case *ast.RangeStmt:
		f.edgeTo(n.Key, n.X)
		f.edgeTo(n.Value, n.X)
	case *ast.TypeSwitchStmt:
		f.collectTypeSwitch(n)
	case *ast.SendStmt:
		f.edgeTo(n.Chan, n.Value)
	case *ast.CallExpr:
		f.Calls = append(f.Calls, n)
	}
	return true
}

func (f *flows) collectAssign(n *ast.AssignStmt) {
	if len(n.Lhs) == len(n.Rhs) {
		for i, lhs := range n.Lhs {
			f.edgeTo(lhs, n.Rhs[i])
		}
		return
	}
	for _, lhs := range n.Lhs {
		for _, rhs := range n.Rhs {
			f.edgeTo(lhs, rhs)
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
			f.edge(f.Info.Implicits[clause], x)
		}
	}
}

// collectReturns records that what each return statement directly in lit
// gives, and each of its named results, is what a call to it gives.
func (f *flows) collectReturns(lit *ast.FuncLit) {
	if lit.Type.Results != nil {
		for _, name := range fieldNames(lit.Type.Results) {
			f.Edges = append(f.Edges, flowEdge{Dst: nil, Lit: lit, Src: name})
		}
	}
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		ret, ok := n.(*ast.ReturnStmt)
		if ok {
			for _, r := range ret.Results {
				f.Edges = append(f.Edges, flowEdge{Dst: nil, Lit: lit, Src: r})
			}
		}
		_, nested := n.(*ast.FuncLit)
		return !nested
	})
}

// edgeTo records that what src gives, the variable at the root of dst
// holds: assigning a field, an element, or through a pointer makes the
// root reach the value.
func (f *flows) edgeTo(dst, src ast.Expr) {
	if dst == nil {
		return
	}
	if root := rootIdent(dst); root != nil {
		f.edge(f.objectOf(root), src)
	}
}

func (f *flows) edge(dst types.Object, src ast.Expr) {
	v, ok := dst.(*types.Var)
	if !ok || isPackageLevel(v) {
		return
	}
	f.Edges = append(f.Edges, flowEdge{Dst: v, Lit: nil, Src: src})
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
		from := f.of(e.Src)
		if e.Lit != nil {
			grew = f.result(e.Lit).addAll(from) || grew
			continue
		}
		grew = f.holder(e.Dst).addAll(from) || grew
	}
	for _, call := range f.Calls {
		grew = f.stepCall(call) || grew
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
// each parameter of a literal the call can run hold what the call passes.
func (f *flows) stepCall(call *ast.CallExpr) bool {
	grew := f.linkOperands(callOperands(call))
	for o := range f.of(call.Fun) {
		if o.Kind == originLiteral {
			grew = f.bindLiteral(o.Lit, call.Args) || grew
		}
	}
	return grew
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

// localRoot is the local variable at the root of e, where e's value is
// traced.
func (f *flows) localRoot(e ast.Expr) (*types.Var, bool) {
	root := rootIdent(e)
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

func (f *flows) bindLiteral(lit *ast.FuncLit, args []ast.Expr) bool {
	grew := false
	var params []*types.Var
	for _, field := range lit.Type.Params.List {
		for _, name := range field.Names {
			if v, ok := f.Info.Defs[name].(*types.Var); ok {
				params = append(params, v)
			}
		}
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

// of is every place the value e gives can come from, as the sets stand.
func (f *flows) of(e ast.Expr) originSet {
	if e == nil || !f.isTraced(e) {
		return originSet{}
	}
	if tv, ok := f.Info.Types[e]; ok && (tv.IsType() || tv.Value != nil || tv.IsNil()) {
		return originSet{}
	}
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
		if fn, ok := sel.Obj().(*types.Func); ok && !types.IsInterface(sel.Recv()) {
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
		case originParam, originGlobal, originUnknown:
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

// isDynamicMethod reports whether call calls a method through an interface
// value or a value of a type parameter, whose code the value's dynamic type
// supplies.
func isDynamicMethod(info *types.Info, call *ast.CallExpr) bool {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	selection, ok := info.Selections[sel]
	if !ok || selection.Kind() != types.MethodVal {
		return false
	}
	return isDynamicReceiver(selection.Recv())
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
