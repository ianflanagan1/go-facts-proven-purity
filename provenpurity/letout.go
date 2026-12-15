package provenpurity

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// lets is where the code judged lets out what its package's own variables
// hold: hands a reference to it to code, or puts one where code can find
// it, that the check can't show changes nothing through it. What such a
// variable holds is then no longer fixed, though nothing the check reads
// changes it.
type lets struct {
	// Out maps each variable let out to the first place that does.
	Out map[*types.Var]token.Pos
	// Shared lists pairs of variables that global initialization code can
	// make hold one value, so that a change to either can be one to both.
	Shared [][2]*types.Var
}

func newLets() lets {
	return lets{Out: map[*types.Var]token.Pos{}, Shared: nil}
}

// heldBy lists the package's own variables whose storage, or whose value's,
// the value e gives can reach.
func (j *judge) heldBy(e ast.Expr) []*types.Var {
	var vars []*types.Var
	for _, o := range sortedOrigins(j.Flows.of(e)) {
		if o.Kind == originGlobal && o.Var.Pkg() == j.Pass.Pkg {
			vars = append(vars, o.Var)
		}
	}
	return vars
}

// letOut records that the code at pos lets out each of values.
func (j *judge) letOut(values []ast.Expr, pos token.Pos) {
	for _, e := range values {
		for _, v := range j.heldBy(e) {
			if first, ok := j.Lets.Out[v]; !ok || pos < first {
				j.Lets.Out[v] = pos
			}
		}
	}
}

// returns records that a function whose type is typ lets out what its named
// results hold when it returns; a return statement's own results it lets
// out where that is judged.
func (j *judge) returns(typ *ast.FuncType) {
	for _, name := range fieldNames(typ.Results) {
		j.letOut([]ast.Expr{name}, name.Pos())
	}
}

// stores judges an assignment of what values give to dst for what it lets
// out. An assignment of a local variable, or of a part of one that the code
// reaches through no pointer, slice or map, keeps the value where the flows
// trace it. Every other lets it out, since the flows don't trace what else
// reaches the place; other than one, in global initialization code, of a
// variable of the package or of a part of one, which then shares the value.
func (j *judge) stores(dst ast.Expr, values []ast.Expr) {
	root := rootIdent(dst)
	if root != nil && root.Name == "_" {
		return
	}
	var v *types.Var
	if root != nil {
		v, _ = j.Flows.objectOf(root).(*types.Var)
	}
	switch {
	case v == nil:
		j.letOut(values, dst.Pos())
	case isPackageLevel(v) && j.Init && v.Pkg() == j.Pass.Pkg:
		j.shares(v, values)
	case isPackageLevel(v) || !j.isOwnStorage(dst):
		j.letOut(values, dst.Pos())
	}
}

// shares records that global initialization code gives v what values give.
func (j *judge) shares(v *types.Var, values []ast.Expr) {
	for _, e := range values {
		for _, held := range j.heldBy(e) {
			j.Lets.Shared = append(j.Lets.Shared, [2]*types.Var{v, held})
		}
	}
}

// isOwnStorage reports whether e, whose root is a local variable, is that
// variable or a part of it that the code reaches through no pointer, slice
// or map.
func (j *judge) isOwnStorage(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		sel, ok := j.Pass.TypesInfo.Selections[x]
		return ok && !sel.Indirect() && j.isOwnStorage(x.X)
	case *ast.IndexExpr:
		return isArray(j.Pass.TypesInfo.TypeOf(x.X)) && j.isOwnStorage(x.X)
	default:
		return false
	}
}

// builtinLets records what c, a call of the predeclared function b, lets
// out: what panic throws, and the elements that append and copy store.
func (j *judge) builtinLets(b *types.Builtin, c *ast.CallExpr) {
	switch b.Name() {
	case "panic":
		j.letOut(c.Args, c.Pos())
	case "append", "copy":
		j.letOut(j.storedElements(c, c.Args[min(1, len(c.Args)):]), c.Pos())
	default:
	}
}

// storedElements lists those of added, what the call c of append or copy
// adds elements from, whose elements reach other storage: each element
// itself, or a slice that c takes the elements of.
func (j *judge) storedElements(c *ast.CallExpr, added []ast.Expr) []ast.Expr {
	spreads := c.Ellipsis.IsValid() || isCopy(c)
	if !spreads {
		return added
	}
	return slices.DeleteFunc(slices.Clone(added), func(e ast.Expr) bool { return !j.Flows.elementsReach(e) })
}

func isCopy(c *ast.CallExpr) bool {
	id, ok := ast.Unparen(c.Fun).(*ast.Ident)
	return ok && id.Name == "copy"
}

// keeps reports whether a function whose verdict is v can keep what it is
// passed where other code can find it: by storing it in an argument or
// outside, or in code the check can't read.
func keeps(v Verdict) bool {
	return slices.ContainsFunc(v.Failures, func(f Failure) bool {
		switch f.Aspect {
		case AspectArgumentChanging, AspectAmbientWrite, AspectForeignCode:
			return true
		case AspectAmbientRead, AspectIdentityReading, AspectWithinRunPlatformVariance:
			return false
		}
		return true
	})
}

// letOutTo records what a call that passes operands lets out to a function
// whose verdict is v.
func (j *judge) letOutTo(v Verdict, operands map[string][]ast.Expr, pos token.Pos) {
	if keeps(v) {
		j.letOut(allOperands(operands), pos)
	}
}

// letOutToCodeOf records what a call-site that runs code on e, which can
// come from origins, lets out to that code, where e can supply code the
// check doesn't read there: any of operands. What a function literal or a
// declared function does with them is judged apart.
func (j *judge) letOutToCodeOf(e ast.Expr, origins []origin, operands []ast.Expr, pos token.Pos) {
	unread := slices.ContainsFunc(origins, func(o origin) bool { return o.Kind != originLiteral && o.Kind != originFunc })
	if unread && j.carriesCode(e) {
		j.letOut(operands, pos)
	}
}

// carriesCode reports whether a value of e's type can supply code for a
// call-site that runs code on it.
func (j *judge) carriesCode(e ast.Expr) bool {
	t := j.Pass.TypesInfo.TypeOf(e)
	return t == nil || maySupplyCode(t) || j.Flows.hasMethods(t)
}
