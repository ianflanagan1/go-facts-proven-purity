package provenpurity

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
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
		j.lhs(s.X, true)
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
	update := s.Tok != token.ASSIGN && s.Tok != token.DEFINE
	for i, l := range s.Lhs {
		j.lhs(l, update)
		j.stores(l, assignedTo(s, i))
		j.fills(l, assignedTo(s, i))
	}
	j.exprs(s.Rhs)
	if update && len(s.Lhs) == 1 && len(s.Rhs) == 1 {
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

func isFloat(t types.Type) bool {
	if t == nil {
		return false
	}
	if tp, ok := types.Unalias(t).(*types.TypeParam); ok {
		return typeSetHas(tp, isFloat)
	}
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&(types.IsFloat|types.IsComplex) != 0
}

// typeSetHas reports whether some type in a type parameter's type set
// meets has, or whether its set is unbounded.
func typeSetHas(tp *types.TypeParam, has func(types.Type) bool) bool {
	iface, ok := tp.Constraint().Underlying().(*types.Interface)
	if !ok || iface.IsMethodSet() {
		return true
	}
	return slices.ContainsFunc(typeSetTerms(iface), has)
}

// typeSetTerms lists the types a constraint's embedded unions and types
// name.
func typeSetTerms(iface *types.Interface) []types.Type {
	var terms []types.Type
	for embedded := range iface.EmbeddedTypes() {
		u, ok := embedded.(*types.Union)
		if !ok {
			terms = append(terms, embedded)
			continue
		}
		for term := range u.Terms() {
			terms = append(terms, term.Type())
		}
	}
	return terms
}

// lhs judges an assignment to e: update is set for an operator-assignment
// or an increment, which reads what it writes.
func (j *judge) lhs(e ast.Expr, update bool) {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		if v, ok := j.Flows.objectOf(x).(*types.Var); ok && isPackageLevel(v) {
			j.globalWrite(v, update, x.Pos())
		}
	case *ast.SelectorExpr:
		j.lhsSelector(x, update)
	case *ast.IndexExpr:
		j.lhsIndex(x, update)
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
func (j *judge) lhsSelector(x *ast.SelectorExpr, update bool) {
	sel, ok := j.Pass.TypesInfo.Selections[x]
	if !ok {
		if v, ok := j.Pass.TypesInfo.Uses[x.Sel].(*types.Var); ok {
			j.globalWrite(v, update, x.Pos())
		}
		return
	}
	if sel.Indirect() {
		j.expr(x.X)
		j.op(opPointerFieldWrite, x.Sel.Pos(), map[string][]ast.Expr{"x": {x.X}}, "")
		return
	}
	j.lhs(x.X, update)
}

func (j *judge) lhsIndex(x *ast.IndexExpr, update bool) {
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
		j.lhs(x.X, update)
	default:
		j.unreadable(x)
	}
}

// coreType is t's underlying type, or for a type parameter the underlying
// type all of its type set shares, or nil when they share none.
func coreType(t types.Type) types.Type {
	if t == nil {
		return nil
	}
	tp, ok := types.Unalias(t).(*types.TypeParam)
	if !ok {
		return t.Underlying()
	}
	iface, ok := tp.Constraint().Underlying().(*types.Interface)
	if !ok || iface.IsMethodSet() {
		return nil
	}
	terms := typeSetTerms(iface)
	if len(terms) == 0 {
		return nil
	}
	core := terms[0].Underlying()
	for _, term := range terms[1:] {
		if !types.Identical(core, term.Underlying()) {
			return nil
		}
	}
	return core
}

func (j *judge) globalWrite(v *types.Var, update bool, pos token.Pos) {
	if j.Init && v.Pkg() == j.Pass.Pkg {
		return
	}
	j.Written.add(j.Pass.Fset, v, pos)
	name := opPackageAssign
	if update {
		name = opPackageUpdate
	}
	j.op(name, pos, nil, " of "+v.Pkg().Path()+"."+v.Name())
}

// globalRead judges naming v, a package-level variable, which reads global
// state where code can change what it holds. Global initialization code
// reads its own package's as initialization leaves them, before any code
// that changes them can run.
func (j *judge) globalRead(v *types.Var, pos token.Pos) {
	if j.Init && v.Pkg() == j.Pass.Pkg {
		return
	}
	why, changeable := j.Variables.Changeable(v)
	if !changeable {
		return
	}
	j.opDeclared(opPackageRead, pos, passed{Operands: nil, Declared: nil, Code: anywhere(codeInWhole), Spreads: false}, " of "+v.Pkg().Path()+"."+v.Name(), why)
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
	if s.Tok == token.ASSIGN {
		for _, dst := range []ast.Expr{s.Key, s.Value} {
			if dst != nil {
				j.lhs(dst, false)
				j.stores(dst, []ast.Expr{s.X})
				j.fills(dst, []ast.Expr{s.X})
			}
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
	if tv, ok := j.Pass.TypesInfo.Types[e]; ok && (tv.IsType() || tv.Value != nil) {
		j.constant(e, tv)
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
		j.literal(x, false)
	case *ast.KeyValueExpr:
		j.expr(x.Key)
		j.expr(x.Value)
	default:
		j.unreadable(e)
	}
}

// literal judges the body of a function literal. init says whether it runs
// as global initialization code: only where such code calls the literal
// where it writes it. Any other that such code builds can run afterwards.
func (j *judge) literal(x *ast.FuncLit, init bool) {
	outer := j.Init
	j.Init = init
	j.block(x.Body)
	j.returns(x.Type)
	j.Init = outer
}

// constant judges e, whose type and value tv gives, where it is a constant
// expression and no type: the code builds a value of its type, whose
// methods go where the value goes. What e's own operands are, the compiler
// evaluates.
func (j *judge) constant(e ast.Expr, tv types.TypeAndValue) {
	if tv.Value != nil {
		j.built(tv.Type, e.Pos(), nil)
	}
}

func (j *judge) ident(x *ast.Ident) {
	j.instance(x)
	switch obj := j.Pass.TypesInfo.Uses[x].(type) {
	case *types.Var:
		if isPackageLevel(obj) {
			j.globalRead(obj, x.Pos())
			j.fillingOf(obj, x.Pos())
		}
	case *types.Func:
		j.reach(obj.Origin(), x.Pos(), nil, byValue)
	}
}

// instance takes in, for a generic function or type the code instantiates
// at x, the methods of each type argument, which the instance's code can
// call.
func (j *judge) instance(x *ast.Ident) {
	inst, ok := j.Pass.TypesInfo.Instances[x]
	if !ok {
		return
	}
	for t := range inst.TypeArgs.Types() {
		j.built(t, x.Pos(), nil)
	}
}

func (j *judge) selector(x *ast.SelectorExpr) {
	info := j.Pass.TypesInfo
	sel, ok := info.Selections[x]
	if !ok {
		j.ident(x.Sel)
		return
	}
	j.instance(x.Sel)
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
		j.reach(fn.Origin(), x.Sel.Pos(), map[string][]ast.Expr{receiverName: {x.X}}, byValue)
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

// holdsInterface reports whether t is an interface, a type parameter whose
// values may be one, or an array or struct holding one.
func holdsInterface(t types.Type) bool {
	return holds(t, func(u types.Type) bool {
		if tp, ok := types.Unalias(u).(*types.TypeParam); ok {
			return typeSetHas(tp, holdsInterface)
		}
		return types.IsInterface(u)
	}, map[types.Type]bool{})
}

// holdsPointer reports whether t is a pointer, a channel or an
// unsafe.Pointer, or an array or struct holding one.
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
	}, map[types.Type]bool{})
}

func holds(t types.Type, is func(types.Type) bool, seen map[types.Type]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	if is(t) {
		return true
	}
	switch u := t.Underlying().(type) {
	case *types.Array:
		return holds(u.Elem(), is, seen)
	case *types.Struct:
		for field := range u.Fields() {
			if holds(field.Type(), is, seen) {
				return true
			}
		}
	}
	return false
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

func (j *judge) index(x *ast.IndexExpr) {
	j.expr(x.X)
	j.expr(x.Index)
	if m, ok := coreType(j.Pass.TypesInfo.TypeOf(x.X)).(*types.Map); ok {
		name := opMapRead
		if holdsInterface(m.Key()) {
			name = opIfaceMapRead
		}
		j.op(name, x.Lbrack, map[string][]ast.Expr{"m": {x.X}, "k": {x.Index}}, "")
	}
}

func (j *judge) composite(x *ast.CompositeLit) {
	t := j.Pass.TypesInfo.TypeOf(x)
	j.built(t, x.Pos(), x)
	_, isStruct := coreType(t).(*types.Struct)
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

// built takes in the methods of each named type a value of t is, holds
// not through a pointer, slice, map, chan or func, or, where t is a
// pointer, points to: the code builds a value of each, which carries its
// methods wherever it goes. value is the expression whose value is built,
// nil for none: what a method does to its receiver it does to what that
// value holds.
func (j *judge) built(t types.Type, pos token.Pos, value ast.Expr) {
	held := t
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		held = p.Elem()
	}
	j.builtType(held, pos, value, map[types.Type]bool{})
}

func (j *judge) builtType(t types.Type, pos token.Pos, value ast.Expr, seen map[types.Type]bool) {
	if t == nil || seen[t] {
		return
	}
	seen[t] = true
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

// fills judges an assignment of what values give to dst, a part of a value
// that another function built, as building each value that dst is a part of:
// where that function built it, its methods had nothing of these to run on.
// It asks only for values that come from outside the code or from a
// package-level variable, since a change to any other is nobody's to see.
func (j *judge) fills(dst ast.Expr, values []ast.Expr) {
	if !slices.ContainsFunc(values, j.comesFromOutside) {
		return
	}
	for part, whole := dst, wholeOf(dst); whole != nil; part, whole = whole, wholeOf(whole) {
		if !j.Flows.of(whole)[newOrigin(originFresh)] {
			continue
		}
		j.built(j.Pass.TypesInfo.TypeOf(whole), dst.Pos(), whole)
		for _, t := range embeddedOnPath(j.Pass.TypesInfo, part) {
			j.built(t, dst.Pos(), whole)
		}
	}
}

// comesFromOutside reports whether the value e gives can reach what a
// parameter or a package-level variable holds, or what the check can't
// trace.
func (j *judge) comesFromOutside(e ast.Expr) bool {
	for o := range j.Flows.of(e) {
		switch o.Kind {
		case originParam, originCopy, originGlobal, originUnknown:
			return true
		case originFresh, originLiteral, originFunc:
		}
	}
	return false
}

// embeddedOnPath lists the types of the embedded fields through which e, if
// it selects a field, selects it without naming them.
func embeddedOnPath(info *types.Info, e ast.Expr) []types.Type {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	selection, ok := info.Selections[sel]
	if !ok {
		return nil
	}
	var embedded []types.Type
	t := selection.Recv()
	for _, i := range selection.Index()[:len(selection.Index())-1] {
		if p, ok := t.Underlying().(*types.Pointer); ok {
			t = p.Elem()
		}
		s, ok := t.Underlying().(*types.Struct)
		if !ok {
			return embedded
		}
		t = s.Field(i).Type()
		embedded = append(embedded, t)
	}
	return embedded
}

// wholeOf is the expression that e selects a field or an element of, or
// follows as a pointer, and nil where e does none of these.
func wholeOf(e ast.Expr) ast.Expr {
	switch x := ast.Unparen(e).(type) {
	case *ast.SelectorExpr:
		return x.X
	case *ast.IndexExpr:
		return x.X
	case *ast.StarExpr:
		return x.X
	default:
		return nil
	}
}

// builtNamed takes in the methods of a named type the code builds a value
// of, other than those of another package that only its own code can call,
// run on that value, then the types it holds and its type arguments. A
// method the build selects is one the code uses without naming it.
func (j *judge) builtNamed(named *types.Named, pos token.Pos, value ast.Expr, seen map[types.Type]bool) {
	if types.IsInterface(named) {
		return
	}
	var operands []ast.Expr
	if value != nil {
		operands = []ast.Expr{value}
	}
	// An unexported method of another package runs only where that
	// package's code calls it: on a value built here, through a function of
	// that package the code reaches, which its verdict covers, or through
	// one that runs code on a value the code passes it, which runsCode
	// judges.
	methods := slices.DeleteFunc(slices.Clone(j.methodsOf(named)), func(fn *types.Func) bool {
		return !fn.Exported() && fn.Pkg() != j.Pass.Pkg
	})
	j.runs(methods, pos, value, operands, boundToReceiver)
	j.runsEmbedded(named, pos, value)
	for arg := range named.TypeArgs().Types() {
		j.builtType(arg, pos, value, seen)
	}
	j.builtType(named.Underlying(), pos, value, seen)
}

// runsEmbedded takes in, for a value of named that the code builds, nil for
// none, the methods that named has from interfaces it embeds, run on what
// the value holds: whoever has the value can call them, through an
// interface that the value's holdings needn't be values of.
func (j *judge) runsEmbedded(named *types.Named, pos token.Pos, value ast.Expr) {
	if value == nil {
		return
	}
	for _, fn := range embeddedMethods(named) {
		if !fn.Exported() && fn.Pkg() != j.Pass.Pkg {
			continue
		}
		code := supplied{In: codeInParts, Method: fn, AsPassed: false}
		j.runsCode(value, pos, "a value of "+named.Obj().Name()+" runs code through "+fn.Name()+", of an interface that it embeds", runsWithAnyOperand, code, nil)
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
	if isBasic(target, types.Uintptr) && from != nil && isBasic(from, types.UnsafePointer) {
		j.op(opPointerToUintptr, c.Pos(), map[string][]ast.Expr{"p": {c.Args[0]}}, "")
	}
	j.built(target, c.Pos(), c)
}

func isBasic(t types.Type, kind types.BasicKind) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Kind() == kind
}

func (j *judge) builtin(b *types.Builtin, c *ast.CallExpr) {
	j.exprs(c.Args)
	j.builtinLets(b, c)
	params, ok := builtinParameters()[b.Name()]
	if !ok {
		j.unsettled(c.Pos(), fmt.Sprintf("a call of %s, which has no catalog entry", b.Name()), c.Args)
		return
	}
	operands := operandsByName(j.Pass.TypesInfo, params, c.Args)
	if b.Name() == "make" || b.Name() == "new" {
		if len(c.Args) > 0 {
			j.built(j.Pass.TypesInfo.TypeOf(c.Args[0]), c.Pos(), c)
		}
	}
	j.opDeclared(b.Name(), c.Pos(), passed{Operands: operands, Declared: j.builtinDeclared(c, params), Code: anywhere(codeInWhole), Spreads: c.Ellipsis.IsValid()}, "", "")
}

// builtinDeclared maps each parameter of the predeclared function that c
// calls, named as params names them, to the type that the call gives it,
// where go/types records one.
func (j *judge) builtinDeclared(c *ast.CallExpr, params []string) map[string]types.Type {
	sig, ok := j.Pass.TypesInfo.TypeOf(c.Fun).(*types.Signature)
	if !ok {
		return nil
	}
	declared := map[string]types.Type{}
	for i := range min(sig.Params().Len(), len(params)) {
		declared[params[i]] = sig.Params().At(i).Type()
	}
	return declared
}

// staticCall judges a call of a function the code names.
func (j *judge) staticCall(fn *types.Func, c *ast.CallExpr) {
	recv, args := j.receiverAndArgs(c)
	j.exprs(c.Args)
	j.reach(fn, c.Lparen, j.operandsOf(fn.Signature(), recv, args), calledBy(c))
}

// receiverAndArgs gives the value a call of a declared function passes as
// its receiver, nil for a function, and the arguments it passes as its
// parameters, judging the receiver expression of a method value and taking
// in the methods of the type arguments of an instance.
func (j *judge) receiverAndArgs(c *ast.CallExpr) (ast.Expr, []ast.Expr) {
	switch fun := unwrapFun(c.Fun).(type) {
	case *ast.Ident:
		j.instance(fun)
	case *ast.SelectorExpr:
		j.instance(fun.Sel)
		selection, ok := j.Pass.TypesInfo.Selections[fun]
		if !ok {
			return nil, c.Args
		}
		switch selection.Kind() {
		case types.MethodVal:
			j.expr(fun.X)
			return fun.X, c.Args
		case types.MethodExpr:
			if len(c.Args) > 0 {
				return c.Args[0], c.Args[1:]
			}
		case types.FieldVal:
		}
	}
	return nil, c.Args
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
func (j *judge) operandsOf(sig *types.Signature, recv ast.Expr, args []ast.Expr) map[string][]ast.Expr {
	params := make([]string, 0, sig.Params().Len())
	for i := range sig.Params().Len() {
		params = append(params, paramName(sig, i))
	}
	if recv == nil {
		return operandsByName(j.Pass.TypesInfo, params, args)
	}
	given := args
	if several, ok := severalResults(j.Pass.TypesInfo, []ast.Expr{recv}); ok {
		given = []ast.Expr{several}
	}
	operands := operandsByName(j.Pass.TypesInfo, params, given)
	operands[receiverName] = []ast.Expr{recv}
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

// paramName names the i'th parameter as the catalog does: by its name, or
// _i where it has none or is blank.
func paramName(sig *types.Signature, i int) string {
	name := sig.Params().At(i).Name()
	if name == "" || name == "_" {
		return fmt.Sprintf("_%d", i)
	}
	return name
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
	name := selection.Obj().Name()
	method, _ := selection.Obj().(*types.Func)
	asPassed := j.Flows.isAsPassed(recv)
	whole := supplied{In: codeInWhole, Method: method, AsPassed: asPassed}
	if _, isParam := types.Unalias(selection.Recv()).(*types.TypeParam); isParam {
		j.runsCode(recv, pos, "a call of "+name+" runs code through a value of a type parameter", runsWithAnyOperand, whole, args)
		return
	}
	if !types.IsInterface(selection.Recv()) {
		embedded := supplied{In: codeInParts, Method: method, AsPassed: asPassed && !selection.Indirect()}
		j.runsCode(recv, pos, "a call of "+name+" runs code through an interface value that a struct embeds", runsWithAnyOperand, embedded, args)
		return
	}
	j.opDeclared(opIfaceCall, pos, passed{Operands: map[string][]ast.Expr{"x": {recv}, "args": args}, Declared: nil, Code: whole, Spreads: false}, " of "+name, "")
}

// funcValueCall judges a call of a func value: one a declared function or
// method gives is judged by that function's verdict.
func (j *judge) funcValueCall(c *ast.CallExpr) {
	if lit, ok := ast.Unparen(c.Fun).(*ast.FuncLit); ok {
		j.literal(lit, j.Init)
	} else {
		j.expr(c.Fun)
	}
	j.exprs(c.Args)
	j.op(opFuncValueCall, c.Lparen, map[string][]ast.Expr{"f": {c.Fun}, "args": c.Args}, "")
	for _, o := range sortedOrigins(j.Flows.of(c.Fun)) {
		if o.Kind != originFunc {
			continue
		}
		if o.Func.Signature().Recv() != nil {
			// A method value holds its receiver, and a method expression
			// takes it as its first argument, so any of them can be any.
			j.runs([]*types.Func{o.Func}, c.Lparen, c.Fun, append([]ast.Expr{c.Fun}, c.Args...), boundToEvery)
			continue
		}
		j.reach(o.Func, c.Lparen, j.operandsOf(o.Func.Signature(), nil, c.Args), calledBy(c))
	}
}
