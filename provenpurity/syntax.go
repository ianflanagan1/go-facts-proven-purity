package provenpurity

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/ianflanagan1/code-rulebook/gocatalog"
)

func (j *judge) block(b *ast.BlockStmt) {
	if b == nil {
		return
	}
	for _, s := range b.List {
		j.stmt(s)
	}
}

func (j *judge) stmt(statement ast.Stmt) {
	switch s := statement.(type) {
	case nil:
	case *ast.BlockStmt:
		j.block(s)
	case *ast.ExprStmt:
		j.expr(s.X)
	case *ast.AssignStmt:
		j.assign(s)
	case *ast.IncDecStmt:
		j.lhs(s.X, writeUpdate)
		j.assignsOwn(s.X, assignedOnce)
		j.arithmetic(s.X, s.X, token.ADD, s.TokPos)
	case *ast.DeclStmt:
		j.decl(s.Decl)
	case *ast.ReturnStmt:
		j.exprs(s.Results)
		j.letOut(s.Results, s.Pos())
	case *ast.IfStmt:
		j.stmt(s.Init)
		j.expr(s.Cond)
		j.block(s.Body)
		j.stmt(s.Else)
	case *ast.ForStmt:
		if init, ok := s.Init.(*ast.AssignStmt); ok {
			j.Loop.add(init)
		}
		j.stmt(s.Init)
		j.expr(s.Cond)
		j.stmt(s.Post)
		j.block(s.Body)
	case *ast.RangeStmt:
		j.rangeStmt(s)
	case *ast.SwitchStmt:
		j.switchStmt(s)
	case *ast.TypeSwitchStmt:
		j.typeSwitch(s)
	case *ast.SelectStmt:
		j.op(opSelect, s.Pos(), nil, "")
		for _, c := range s.Body.List {
			if clause, ok := c.(*ast.CommClause); ok {
				j.stmt(clause.Comm)
				j.stmts(clause.Body)
			}
		}
	case *ast.SendStmt:
		j.expr(s.Chan)
		j.expr(s.Value)
		j.letOut([]ast.Expr{s.Value}, s.Arrow)
		j.op(opChanSend, s.Arrow, map[string][]ast.Expr{"ch": {s.Chan}, "v": {s.Value}}, "")
	case *ast.GoStmt:
		j.op(opGo, s.Pos(), nil, "")
		j.expr(s.Call)
	case *ast.DeferStmt:
		j.op(opDefer, s.Pos(), nil, "")
		j.expr(s.Call)
	case *ast.LabeledStmt:
		j.stmt(s.Stmt)
	case *ast.BranchStmt, *ast.EmptyStmt:
	default:
		j.unreadable(statement)
	}
}

func (j *judge) stmts(list []ast.Stmt) {
	for _, s := range list {
		j.stmt(s)
	}
}

func (j *judge) exprs(list []ast.Expr) {
	for _, e := range list {
		j.expr(e)
	}
}

func (j *judge) assign(s *ast.AssignStmt) {
	kind := writePlain
	if s.Tok != token.ASSIGN && s.Tok != token.DEFINE {
		kind = writeUpdate
	}
	times := assignedOnce
	if j.Loop.has(s) {
		times = assignedEachIteration
	}
	for i, l := range s.Lhs {
		j.lhs(l, kind)
		j.assignsOwn(l, times)
		j.stores(l, assignedTo(s, i))
		j.assignsPart(l, assignedTo(s, i))
	}
	j.exprs(s.Rhs)
	if kind == writeUpdate && len(s.Lhs) == 1 && len(s.Rhs) == 1 {
		j.arithmetic(s.Lhs[0], s.Rhs[0], assignOperator(s.Tok), s.TokPos)
	}
}

// assignedTo lists what can give the i'th operand that s assigns its value.
func assignedTo(s *ast.AssignStmt, i int) []ast.Expr {
	if len(s.Lhs) == len(s.Rhs) {
		return s.Rhs[i : i+1]
	}
	return s.Rhs
}

func assignOperator(tok token.Token) token.Token {
	switch tok {
	case token.ADD_ASSIGN:
		return token.ADD
	case token.SUB_ASSIGN:
		return token.SUB
	case token.MUL_ASSIGN:
		return token.MUL
	case token.QUO_ASSIGN:
		return token.QUO
	default:
		return token.ILLEGAL
	}
}

// arithmetic judges x op y where it is floating-point or complex
// arithmetic, which the catalog records apart from every other operator.
func (j *judge) arithmetic(x ast.Expr, y ast.Expr, op token.Token, pos token.Pos) {
	if !isFloat(j.Pass.TypesInfo.TypeOf(x)) {
		return
	}
	operands := map[string][]ast.Expr{"x": {x}, "y": {y}}
	switch op {
	case token.ADD, token.SUB, token.MUL:
		j.op(opFloatArith, pos, operands, "")
	case token.QUO:
		j.op(opFloatDivision, pos, operands, "")
	default:
	}
}

// isFloat reports whether a value of t can be a floating-point or complex
// number.
func isFloat(t types.Type) bool {
	return t != nil && mayBe(t, func(allowed types.Type) bool {
		b, ok := allowed.Underlying().(*types.Basic)
		return ok && b.Info()&(types.IsFloat|types.IsComplex) != 0
	})
}

// lhs judges a write of kind to e.
func (j *judge) lhs(e ast.Expr, kind writeKind) {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		if v, ok := j.Flows.objectOf(x).(*types.Var); ok && isPackageLevel(v) {
			j.globalWrite(v, kind, x.Pos())
		}
	case *ast.SelectorExpr:
		j.lhsSelector(x, kind)
	case *ast.IndexExpr:
		j.lhsIndex(x, kind)
	case *ast.StarExpr:
		j.expr(x.X)
		j.op(opDerefWrite, x.Pos(), map[string][]ast.Expr{"p": {x.X}}, "")
	default:
		j.unreadable(e)
	}
}

// lhsSelector judges an assignment to a field, or to another package's
// variable: through a pointer it changes what the pointer points to, and
// otherwise it assigns the variable that holds the field.
func (j *judge) lhsSelector(x *ast.SelectorExpr, kind writeKind) {
	sel, ok := j.Pass.TypesInfo.Selections[x]
	if !ok {
		if v, ok := j.Pass.TypesInfo.Uses[x.Sel].(*types.Var); ok {
			j.globalWrite(v, kind, x.Pos())
		}
		return
	}
	if sel.Indirect() {
		j.expr(x.X)
		j.op(opPointerFieldWrite, x.Sel.Pos(), map[string][]ast.Expr{"x": {x.X}}, "")
		return
	}
	j.lhs(x.X, kind)
}

func (j *judge) lhsIndex(x *ast.IndexExpr, kind writeKind) {
	j.expr(x.Index)
	switch t := coreType(j.Pass.TypesInfo.TypeOf(x.X)).(type) {
	case *types.Map:
		j.expr(x.X)
		name := opMapWrite
		if holdsInterface(t.Key()) {
			name = opIfaceMapWrite
		}
		j.op(name, x.Lbrack, map[string][]ast.Expr{"m": {x.X}, "k": {x.Index}}, "")
	case *types.Slice:
		j.expr(x.X)
		j.op(opSliceWrite, x.Lbrack, map[string][]ast.Expr{"a": {x.X}}, "")
	case *types.Pointer:
		j.expr(x.X)
		j.op(opArrayPtrWrite, x.Lbrack, map[string][]ast.Expr{"a": {x.X}}, "")
	case *types.Array:
		j.lhs(x.X, kind)
	default:
		j.unreadable(x)
	}
}

func (j *judge) globalWrite(v *types.Var, kind writeKind, pos token.Pos) {
	if j.Phase == phaseInitialization && v.Pkg() == j.Pass.Pkg {
		return
	}
	j.Written.add(j.Pass.Fset, v, pos)
	name := opPackageAssign
	if kind == writeUpdate {
		name = opPackageUpdate
	}
	j.op(name, pos, nil, " of "+v.Pkg().Path()+"."+v.Name())
}

// globalRead judges naming v, a package-level variable, which reads global
// state where code can change what it holds. Global initialization code
// reads its own package's as initialization leaves them, before any code
// that changes them can run.
func (j *judge) globalRead(v *types.Var, pos token.Pos) {
	if j.Phase == phaseInitialization && v.Pkg() == j.Pass.Pkg {
		return
	}
	why, changeable := j.Variables.Changeable(v)
	if !changeable {
		return
	}
	j.opDeclared(opPackageRead, pos, passed{Operands: nil, Declared: nil, Code: anywhere(codeInWhole), Passing: passesAsWritten}, " of "+v.Pkg().Path()+"."+v.Name(), why)
}

func (j *judge) decl(d ast.Decl) {
	gen, ok := d.(*ast.GenDecl)
	if !ok {
		j.unreadable(d)
		return
	}
	for _, spec := range gen.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		j.exprs(vs.Values)
		if vs.Type != nil {
			for _, name := range vs.Names {
				j.built(j.Pass.TypesInfo.TypeOf(vs.Type), vs.Pos(), name)
			}
		}
	}
}

func (j *judge) rangeStmt(s *ast.RangeStmt) {
	j.expr(s.X)
	for _, dst := range []ast.Expr{s.Key, s.Value} {
		if dst != nil {
			j.rangeAssigns(s, dst)
		}
	}
	operands := map[string][]ast.Expr{"x": {s.X}}
	switch coreType(j.Pass.TypesInfo.TypeOf(s.X)).(type) {
	case *types.Map:
		j.op(opMapRange, s.For, operands, "")
	case *types.Chan:
		j.op(opChanRange, s.For, operands, "")
	case *types.Signature:
		j.op(opFuncRange, s.For, operands, "")
	case *types.Pointer:
		j.op(opArrayPtrRange, s.For, operands, "")
	case *types.Basic, *types.Slice, *types.Array:
		j.op(opSequenceRange, s.For, operands, "")
	default:
		j.unreadable(s)
	}
	j.block(s.Body)
}

// rangeAssigns judges the assignment that s, a range, makes to dst each time
// round: to a variable that it declares, or to a place that the code names.
func (j *judge) rangeAssigns(s *ast.RangeStmt, dst ast.Expr) {
	switch s.Tok {
	case token.DEFINE:
		j.assignsOwn(dst, assignedEachIteration)
	case token.ASSIGN:
		j.lhs(dst, writePlain)
		j.assignsOwn(dst, assignedOnce)
		j.stores(dst, []ast.Expr{s.X})
		j.assignsPart(dst, []ast.Expr{s.X})
	default:
	}
}

func (j *judge) switchStmt(s *ast.SwitchStmt) {
	j.stmt(s.Init)
	j.expr(s.Tag)
	for _, c := range s.Body.List {
		clause, ok := c.(*ast.CaseClause)
		if !ok {
			continue
		}
		for _, e := range clause.List {
			j.expr(e)
			if s.Tag != nil {
				j.compare(s.Tag, e, e.Pos())
			}
		}
		j.stmts(clause.Body)
	}
}

func (j *judge) typeSwitch(s *ast.TypeSwitchStmt) {
	j.stmt(s.Init)
	switch a := s.Assign.(type) {
	case *ast.AssignStmt:
		j.exprs(a.Rhs)
	case *ast.ExprStmt:
		j.expr(a.X)
	default:
		j.unreadable(s.Assign)
	}
	for _, c := range s.Body.List {
		if clause, ok := c.(*ast.CaseClause); ok {
			j.stmts(clause.Body)
		}
	}
}

func (j *judge) expr(e ast.Expr) {
	if e == nil {
		return
	}
	// What a constant expression's operands are, the compiler evaluates.
	if tv, ok := j.Pass.TypesInfo.Types[e]; ok && (tv.IsType() || tv.Value != nil) {
		return
	}
	switch x := e.(type) {
	case *ast.Ident:
		j.ident(x)
	case *ast.BasicLit:
	case *ast.ParenExpr:
		j.expr(x.X)
	case *ast.SelectorExpr:
		j.selector(x)
	case *ast.CallExpr:
		j.call(x)
	case *ast.BinaryExpr:
		j.binary(x)
	case *ast.UnaryExpr:
		j.unary(x)
	case *ast.StarExpr:
		j.expr(x.X)
	case *ast.IndexExpr:
		j.index(x)
	case *ast.IndexListExpr:
		j.expr(x.X)
	case *ast.SliceExpr:
		j.exprs([]ast.Expr{x.X, x.Low, x.High, x.Max})
	case *ast.TypeAssertExpr:
		j.expr(x.X)
	case *ast.CompositeLit:
		j.composite(x)
	case *ast.FuncLit:
		j.literal(x, phaseRun)
	case *ast.KeyValueExpr:
		j.expr(x.Key)
		j.expr(x.Value)
	default:
		j.unreadable(e)
	}
}

// literal judges the body of a function literal, as code that runs in p: in
// global initialization only where such code calls the literal where it
// writes it. Any other that such code builds can run afterwards.
func (j *judge) literal(x *ast.FuncLit, p phase) {
	outer := j.Phase
	j.Phase = p
	j.block(x.Body)
	j.returns(x.Type)
	j.Phase = outer
}

func (j *judge) ident(x *ast.Ident) {
	switch obj := j.Pass.TypesInfo.Uses[x].(type) {
	case *types.Var:
		if isPackageLevel(obj) {
			j.globalRead(obj, x.Pos())
			j.fillingOf(obj, x.Pos())
		}
	case *types.Func:
		j.instance(x, obj)
		j.reach(obj.Origin(), x.Pos(), nil, byValue)
	}
}

func (j *judge) selector(x *ast.SelectorExpr) {
	info := j.Pass.TypesInfo
	sel, ok := info.Selections[x]
	if !ok {
		j.ident(x.Sel)
		return
	}
	if fn, ok := sel.Obj().(*types.Func); ok {
		j.instance(x, fn)
	}
	switch sel.Kind() {
	case types.FieldVal:
		j.expr(x.X)
	case types.MethodVal:
		j.methodValue(x, sel)
	case types.MethodExpr:
		if fn, ok := sel.Obj().(*types.Func); ok {
			j.reach(fn.Origin(), x.Sel.Pos(), nil, byValue)
		}
	}
}

// methodValue judges x, a method bound to a receiver, as a function literal
// there that calls it: whoever gets the value can call it, and only its
// other arguments are theirs to choose.
func (j *judge) methodValue(x *ast.SelectorExpr, sel *types.Selection) {
	j.expr(x.X)
	if isDynamicSelection(sel) {
		j.runsDynamic(x.X, sel, nil, x.Sel.Pos())
		return
	}
	if fn, ok := sel.Obj().(*types.Func); ok {
		j.reach(fn.Origin(), x.Sel.Pos(), map[string][]ast.Expr{gocatalog.Receiver: {x.X}}, byValue)
	}
}

func (j *judge) binary(x *ast.BinaryExpr) {
	j.expr(x.X)
	j.expr(x.Y)
	switch x.Op {
	case token.EQL, token.NEQ:
		j.compare(x.X, x.Y, x.OpPos)
	default:
		j.arithmetic(x.X, x.Y, x.Op, x.OpPos)
	}
}

// compare judges a comparison for equality by the types it compares.
func (j *judge) compare(a ast.Expr, b ast.Expr, pos token.Pos) {
	info := j.Pass.TypesInfo
	operands := map[string][]ast.Expr{"x": {a}, "y": {b}}
	if info.Types[a].IsNil() || info.Types[b].IsNil() {
		j.op(opValueCompare, pos, operands, "")
		return
	}
	ta, tb := info.TypeOf(a), info.TypeOf(b)
	switch {
	case holdsInterface(ta) || holdsInterface(tb):
		j.op(opIfaceCompare, pos, operands, "")
	case holdsPointer(ta) || holdsPointer(tb):
		j.op(opIdentityCompare, pos, operands, "")
	default:
		j.op(opValueCompare, pos, operands, "")
	}
}

// holdsInterface reports whether t is an interface, or an array or struct
// holding one, or a type parameter whose values may be one of these.
func holdsInterface(t types.Type) bool {
	return holds(t, types.IsInterface, keySet[types.Type]{})
}

// holdsPointer reports whether t is a pointer, a channel or an
// unsafe.Pointer, or an array or struct holding one, or a type parameter
// whose values may be one of these.
func holdsPointer(t types.Type) bool {
	return holds(t, func(u types.Type) bool {
		switch b := u.Underlying().(type) {
		case *types.Pointer, *types.Chan:
			return true
		case *types.Basic:
			return b.Kind() == types.UnsafePointer
		default:
			return false
		}
	}, keySet[types.Type]{})
}

func holds(t types.Type, is func(types.Type) bool, seen keySet[types.Type]) bool {
	if t == nil || seen.has(t) {
		return false
	}
	seen.add(t)
	partHolds := func(part types.Type) bool { return holds(part, is, seen) }
	if _, isParam := types.Unalias(t).(*types.TypeParam); isParam {
		return mayBe(t, partHolds)
	}
	return is(t) || slices.ContainsFunc(partTypes(t), partHolds)
}

func (j *judge) unary(x *ast.UnaryExpr) {
	j.expr(x.X)
	switch x.Op {
	case token.ARROW:
		j.op(opChanReceive, x.OpPos, map[string][]ast.Expr{"ch": {x.X}}, "")
	case token.SUB, token.ADD:
		if isFloat(j.Pass.TypesInfo.TypeOf(x.X)) {
			j.op(opFloatArith, x.OpPos, map[string][]ast.Expr{"x": {x.X}}, "")
		}
	default:
	}
}

// index judges x, which reads an element, or names an instance of a generic
// function.
func (j *judge) index(x *ast.IndexExpr) {
	j.expr(x.X)
	j.expr(x.Index)
	indexed, ok := underlyingTypes(j.Pass.TypesInfo.TypeOf(x.X))
	if !ok {
		j.unreadable(x)
		return
	}
	for _, u := range indexed {
		j.indexOf(u, x)
	}
}

// indexOf judges x where the underlying type of what it indexes is u.
func (j *judge) indexOf(u types.Type, x *ast.IndexExpr) {
	switch t := u.(type) {
	case *types.Map:
		name := opMapRead
		if holdsInterface(t.Key()) {
			name = opIfaceMapRead
		}
		j.op(name, x.Lbrack, map[string][]ast.Expr{"m": {x.X}, "k": {x.Index}}, "")
	case *types.Slice, *types.Array, *types.Pointer, *types.Basic, *types.Signature:
	default:
		j.unreadable(x)
	}
}

func (j *judge) composite(x *ast.CompositeLit) {
	t := j.Pass.TypesInfo.TypeOf(x)
	j.built(t, x.Pos(), x)
	isStruct := false
	switch u := literalType(t).(type) {
	case *types.Struct:
		isStruct = true
	case *types.Map:
		j.mapLiteral(u, x)
	case *types.Slice, *types.Array:
	default:
		j.unreadable(x)
	}
	for _, elt := range x.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			j.expr(elt)
			continue
		}
		if !isStruct {
			j.expr(kv.Key)
		}
		j.expr(kv.Value)
	}
}

// mapLiteral judges what x, a literal of a map of type m, does with its
// keys, which it compares with each other: with one key, nothing.
func (j *judge) mapLiteral(m *types.Map, x *ast.CompositeLit) {
	if len(x.Elts) < 2 {
		return
	}
	var keys []ast.Expr
	for _, elt := range x.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			keys = append(keys, kv.Key)
		}
	}
	name := opMapLiteral
	if holdsInterface(m.Key()) {
		name = opIfaceMapLiteral
	}
	j.op(name, x.Lbrace, map[string][]ast.Expr{"keys": keys}, "")
}

// built takes in the methods of each named type a value of t is, holds
// not through a pointer, slice, map, chan or func, or, where t is a
// pointer, points to: what a method does to its receiver it does to what
// value, the expression whose value the code builds, holds.
func (j *judge) built(t types.Type, pos token.Pos, value ast.Expr) {
	held := t
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		held = p.Elem()
	}
	j.builtType(held, pos, value, keySet[types.Type]{})
}

func (j *judge) builtType(t types.Type, pos token.Pos, value ast.Expr, seen keySet[types.Type]) {
	if t == nil || seen.has(t) {
		return
	}
	seen.add(t)
	switch u := types.Unalias(t).(type) {
	case *types.Named:
		j.builtNamed(u, pos, value, seen)
	case *types.Struct:
		for _, field := range structFields(u) {
			j.builtType(field.Type(), pos, value, seen)
		}
	case *types.Array:
		j.builtType(u.Elem(), pos, value, seen)
	}
}

// builtNamed takes in the methods of a named type the code builds a value
// of, other than those of another package that only its own code can call,
// run on that value, then the types it holds and its type arguments.
func (j *judge) builtNamed(named *types.Named, pos token.Pos, value ast.Expr, seen keySet[types.Type]) {
	if types.IsInterface(named) {
		return
	}
	// An unexported method of another package runs only where that
	// package's code calls it: on a value built here, through a function of
	// that package the code reaches, which its verdict covers, or through
	// one that runs code on a value the code passes it, which runsCode
	// judges.
	j.carries(j.groupOf(j.callableMethods(named)), pos, value)
	j.runsEmbedded(named, pos, value)
	for arg := range named.TypeArgs().Types() {
		j.builtType(arg, pos, value, seen)
	}
	j.builtType(named.Underlying(), pos, value, seen)
}

// embeddedCall says, as the start of a cause, that a value of named runs fn,
// a method that named has from an interface it embeds.
func (j *judge) embeddedCall(named *types.Named, fn *types.Func) string {
	return "a value of " + nameOf(named.Obj()) + " runs code through " + j.Types.name(fn) + ", of an interface that it embeds"
}

// runsEmbedded takes in, for a value of named that the code builds, the
// methods that named has from interfaces it embeds, run on what
// the value holds: whoever has the value can call them, through an
// interface that the value's holdings needn't be values of.
func (j *judge) runsEmbedded(named *types.Named, pos token.Pos, value ast.Expr) {
	for _, fn := range embeddedMethods(named) {
		if !fn.Exported() && fn.Pkg() != j.Pass.Pkg {
			continue
		}
		code := supplied{In: codeInParts, Method: fn, Receiver: receiverAnyValue}
		j.runsCode(value, pos, j.embeddedCall(named, fn), runsWithAnyOperand, code, nil)
	}
}

func (j *judge) call(c *ast.CallExpr) {
	info := j.Pass.TypesInfo
	if tv, ok := info.Types[c.Fun]; ok && tv.IsType() {
		j.conversion(tv.Type, c)
		return
	}
	switch callee := calleeOf(info, c).(type) {
	case *types.Builtin:
		j.builtin(callee, c)
		return
	case *types.Func:
		if isDynamicMethod(info, c) {
			j.dynamicCall(c)
			return
		}
		j.staticCall(callee.Origin(), c)
		return
	}
	j.funcValueCall(c)
}

func (j *judge) conversion(target types.Type, c *ast.CallExpr) {
	j.exprs(c.Args)
	if len(c.Args) != 1 {
		return
	}
	from := j.Pass.TypesInfo.TypeOf(c.Args[0])
	if givesAddress(from, target) {
		j.op(opPointerToUintptr, c.Pos(), map[string][]ast.Expr{"p": {c.Args[0]}}, "")
	}
	if givesPointer(from, target) {
		j.op(opUintptrToPointer, c.Pos(), map[string][]ast.Expr{"u": {c.Args[0]}}, "")
	}
	j.rereads(target, c)
	j.built(target, c.Pos(), c)
}

// givesAddress reports whether converting a value of from to target may
// convert an unsafe.Pointer to uintptr.
func givesAddress(from types.Type, target types.Type) bool {
	return mayConvertBasic(from, types.UnsafePointer, target, types.Uintptr)
}

// givesPointer reports whether converting a value of from to target may
// convert a uintptr to an unsafe.Pointer, which then points to whatever the
// runtime put at that address.
func givesPointer(from types.Type, target types.Type) bool {
	return mayConvertBasic(from, types.Uintptr, target, types.UnsafePointer)
}

// mayConvertBasic reports whether converting a value of from to target may
// convert one whose underlying type is the basic type of kind given to one
// whose underlying type is that of kind wanted. A value converted to the type
// it already has stays as it is, whatever type a type parameter stands for.
func mayConvertBasic(from types.Type, given types.BasicKind, target types.Type, wanted types.BasicKind) bool {
	return !types.Identical(from, target) && mayBeBasic(from, given) && mayBeBasic(target, wanted)
}

// mayBeBasic reports whether a value of t may have a type whose underlying
// type is the basic type of kind.
func mayBeBasic(t types.Type, kind types.BasicKind) bool {
	return mayBe(t, func(allowed types.Type) bool {
		b, ok := allowed.Underlying().(*types.Basic)
		return ok && b.Kind() == kind
	})
}

// builtin judges c, a call of b, which the language builds in.
func (j *judge) builtin(b *types.Builtin, c *ast.CallExpr) {
	j.builtinFor(b, c, nil)
}

// builtinFor is builtin where c is an argument of taker, a call that the
// check shows to take no more from the start that c gives than the storage
// it is the start of holds, or where taker is nil. The catalog frees c of its
// ambient effects in such a taker.
func (j *judge) builtinFor(b *types.Builtin, c *ast.CallExpr, taker *ast.CallExpr) {
	j.exprs(j.startsWithin(c))
	j.builtinLets(b, c)
	o, call, ok := j.Flows.Claims.builtinOperation(b, c)
	if !ok {
		j.unsettled(c.Pos(), fmt.Sprintf("a call of %s, which has no catalog entry", gocatalog.BuiltinName(b)), c.Args)
		return
	}
	if j.Flows.Claims.pointsIntoString(c) && (taker == nil || !isStringType(j.Pass.TypesInfo.TypeOf(taker))) {
		j.unsettled(c.Pos(), fmt.Sprintf("a call of %s, which gives a pointer to a string's bytes, which the check can't tell that nothing changes", o.Name), c.Args)
		return
	}
	if b.Name() == "make" || b.Name() == "new" {
		if len(c.Args) > 0 {
			j.built(j.Pass.TypesInfo.TypeOf(c.Args[0]), c.Pos(), c)
		}
	}
	if taker != nil {
		o.AmbientReads, o.AmbientWrites = nil, nil
	}
	j.opEntry(o, o.Name, c.Pos(), call, "")
}

// startsWithin judges each argument of c that gives the start of some
// storage, where the check shows that c takes no more from there than the
// storage holds, and gives the rest of c's arguments, which it doesn't judge.
// A string that c makes of a slice's elements so shares the slice's bytes.
func (j *judge) startsWithin(c *ast.CallExpr) []ast.Expr {
	rest := c.Args
	for _, start := range j.Flows.Claims.startsWithin(c) {
		rest = slices.DeleteFunc(slices.Clone(rest), func(e ast.Expr) bool { return ast.Unparen(e) == ast.Expr(start) })
		b, ok := calleeOf(j.Pass.TypesInfo, start).(*types.Builtin)
		if !ok {
			j.expr(start)
			continue
		}
		of := start.Args[0]
		if isStringType(j.Pass.TypesInfo.TypeOf(c)) && !j.Flows.Claims.pointsIntoString(start) {
			j.Shares = append(j.Shares, share{Of: of, Storage: j.Flows.yielded(of), Pos: c.Pos()})
		}
		j.builtinFor(b, start, c)
	}
	return rest
}

// staticCall judges a call of a function the code names.
func (j *judge) staticCall(fn *types.Func, c *ast.CallExpr) {
	unordered := j.Flows.Claims.unorderedArguments(c)
	if len(unordered) == 0 {
		operands := j.operands(fn, c, c.Args)
		j.reach(fn, c.Lparen, operands, calledBy(c))
		j.runsTypeArguments(fn, c, operands)
		return
	}
	o, _ := j.Catalog.Function(fn)
	o.CodeRunning = slices.DeleteFunc(slices.Clone(o.CodeRunning), func(param string) bool { return unordered[param] != nil })
	ordered := slices.Clone(c.Args)
	for _, param := range sortedKeys(unordered) {
		sequence := unordered[param]
		ordered = slices.DeleteFunc(ordered, func(e ast.Expr) bool { return ast.Unparen(e) == ast.Expr(sequence) })
		j.unorderedSequence(sequence)
	}
	j.catalogedCall(fn, o, c, ordered)
}

// unorderedSequence judges c, a call that gives a sequence to a call that its
// order reaches nothing through. The catalog says that the order is all that
// the ambient effects of c reach.
func (j *judge) unorderedSequence(c *ast.CallExpr) {
	fn, ok := calleeOf(j.Pass.TypesInfo, c).(*types.Func)
	if !ok {
		return
	}
	o, _ := j.Catalog.Function(fn)
	o.AmbientReads = nil
	o.AmbientWrites = nil
	j.catalogedCall(fn, o, c, c.Args)
}

// catalogedCall judges c, a call of fn of which the catalog says o, and
// those of its arguments that args lists.
func (j *judge) catalogedCall(fn *types.Func, o gocatalog.Operation, c *ast.CallExpr, args []ast.Expr) {
	operands := j.operands(fn, c, args)
	j.reachCataloged(fn, o, c.Lparen, operands, calledBy(c))
	j.runsTypeArguments(fn, c, operands)
}

// operands maps each parameter of fn to what c, a call of it, passes there,
// and judges the type arguments that c gives it and the expressions of args,
// those of c's arguments that nothing else does.
func (j *judge) operands(fn *types.Func, c *ast.CallExpr, args []ast.Expr) map[string][]ast.Expr {
	j.instance(unwrapFun(c.Fun), fn)
	recv, passes := j.receiverAndArgs(c)
	j.exprs(args)
	return operandsOf(j.Pass.TypesInfo, fn.Signature(), recv, passes)
}

// receiverAndArgs gives the value a call of a declared function passes as
// its receiver, nil for a function, and the arguments it passes as its
// parameters, judging the receiver expression of a method value.
func (j *judge) receiverAndArgs(c *ast.CallExpr) (ast.Expr, []ast.Expr) {
	if fun, ok := unwrapFun(c.Fun).(*ast.SelectorExpr); ok {
		if selection, ok := j.Pass.TypesInfo.Selections[fun]; ok && selection.Kind() == types.MethodVal {
			j.expr(fun.X)
		}
	}
	return receiverOf(j.Pass.TypesInfo, c)
}

func unwrapFun(fun ast.Expr) ast.Expr {
	switch x := ast.Unparen(fun).(type) {
	case *ast.IndexExpr:
		return ast.Unparen(x.X)
	case *ast.IndexListExpr:
		return ast.Unparen(x.X)
	default:
		return x
	}
}

// operandsOf maps each parameter of sig, named as the catalog names them,
// to what a call passes it.
func operandsOf(info *types.Info, sig *types.Signature, recv ast.Expr, args []ast.Expr) map[string][]ast.Expr {
	params := make([]string, 0, sig.Params().Len())
	for i := range sig.Params().Len() {
		params = append(params, gocatalog.ParameterName(sig, i))
	}
	if recv == nil {
		return operandsByName(info, params, args)
	}
	given := args
	if several, ok := severalResults(info, []ast.Expr{recv}); ok {
		given = []ast.Expr{several}
	}
	operands := operandsByName(info, params, given)
	operands[gocatalog.Receiver] = []ast.Expr{recv}
	return operands
}

// operandsByName maps each of params, the names of a function's parameters
// in order, to those of args that a call passes it, the last parameter
// taking every argument past it. A call f(g()), where g has several
// results, passes one to each parameter, so each parameter's operand is the
// call of g, which stands for any of them.
func operandsByName(info *types.Info, params []string, args []ast.Expr) map[string][]ast.Expr {
	operands := map[string][]ast.Expr{}
	if several, ok := severalResults(info, args); ok {
		for _, name := range params {
			operands[name] = []ast.Expr{several}
		}
		return operands
	}
	for i, a := range args {
		if len(params) == 0 {
			break
		}
		name := params[min(i, len(params)-1)]
		operands[name] = append(operands[name], a)
	}
	return operands
}

// severalResults gives the one of passed, what a call is written with, that
// is a call of a function with several results, which the call passes one
// to each parameter: its only argument, or, in a call of a method
// expression, what receiverAndArgs takes as the receiver.
func severalResults(info *types.Info, passed []ast.Expr) (ast.Expr, bool) {
	for _, e := range passed {
		if _, ok := info.TypeOf(e).(*types.Tuple); ok {
			return e, true
		}
	}
	return nil, false
}

// dynamicCall judges a call of a method through an interface value or a
// value of a type parameter, which a method expression's call takes as its
// first argument. A type argument's methods are its caller's to supply, so
// a call through a parameter's value makes it code-running.
func (j *judge) dynamicCall(c *ast.CallExpr) {
	recv, args := j.receiverAndArgs(c)
	j.exprs(c.Args)
	sel, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr)
	if !ok || recv == nil {
		j.unreadable(c)
		return
	}
	j.runsDynamic(recv, j.Pass.TypesInfo.Selections[sel], args, c.Lparen)
}

// runsDynamic judges what a call at pos of the method that selection
// selects, through recv, runs with args. Through a struct that embeds the
// interface, it runs what the struct holds, not the struct's own methods.
func (j *judge) runsDynamic(recv ast.Expr, selection *types.Selection, args []ast.Expr, pos token.Pos) {
	name := nameOf(selection.Obj())
	method, _ := selection.Obj().(*types.Func)
	receiver := receiverAnyValue
	if j.Flows.isAsPassed(recv) {
		receiver = receiverAsPassed
	}
	whole := supplied{In: codeInWhole, Method: method, Receiver: receiver}
	if _, isParam := types.Unalias(selection.Recv()).(*types.TypeParam); isParam {
		j.runsCode(recv, pos, "a call of "+name+" runs code through a value of a type parameter", runsWithAnyOperand, whole, args)
		return
	}
	if !types.IsInterface(selection.Recv()) {
		embeddedReceiver := receiverAnyValue
		if receiver == receiverAsPassed && !selection.Indirect() {
			embeddedReceiver = receiverAsPassed
		}
		embedded := supplied{In: codeInParts, Method: method, Receiver: embeddedReceiver}
		j.runsCode(recv, pos, "a call of "+name+" runs code through an interface value that a struct embeds", runsWithAnyOperand, embedded, args)
		return
	}
	j.opDeclared(opIfaceCall, pos, passed{Operands: map[string][]ast.Expr{"x": {recv}, "args": args}, Declared: nil, Code: whole, Passing: passesAsWritten}, " of "+name, "")
}

// funcValueCall judges a call of a func value: one a declared function or
// method gives is judged by that function's verdict.
func (j *judge) funcValueCall(c *ast.CallExpr) {
	if lit, ok := ast.Unparen(c.Fun).(*ast.FuncLit); ok {
		j.literal(lit, j.Phase)
	} else {
		j.expr(c.Fun)
	}
	j.exprs(c.Args)
	j.op(opFuncValueCall, c.Lparen, map[string][]ast.Expr{"f": {c.Fun}, "args": c.Args}, "")
	for _, o := range j.Flows.origins(c.Fun) {
		if o.Kind != originFunc {
			continue
		}
		if o.Func.Signature().Recv() != nil {
			// A method value holds its receiver, and a method expression
			// takes it as its first argument, so any of them can be any.
			j.runs(j.groupOf([]*types.Func{o.Func}), c.Lparen, c.Fun, append([]ast.Expr{c.Fun}, c.Args...), boundToEvery)
			continue
		}
		j.reach(o.Func, c.Lparen, operandsOf(j.Pass.TypesInfo, o.Func.Signature(), nil, c.Args), calledBy(c))
	}
}

// writeKind is what a write to a place does.
type writeKind int

const (
	// writePlain is an assignment, which only writes.
	writePlain writeKind = iota
	// writeUpdate is an operator-assignment or an increment, which reads
	// what it writes.
	writeUpdate
)
