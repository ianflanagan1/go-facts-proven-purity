package provenpurity

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// initializer is one piece of a package's global initialization code: a
// variable's initial value, its declaration with a type, which builds a
// value of that type, or an init function.
type initializer struct {
	// Fills lists the variables it declares.
	Fills []*types.Var
	// Code is what it runs: an expression or an init function's body. For a
	// variable declared with a type it is the variable's name.
	Code ast.Node
	// Built is the type a variable is declared with, nil for any other
	// initializer.
	Built types.Type
}

// initializers lists the package's, in source order within each kind.
func (packageJudge *packageJudge) initializers() []initializer {
	info := packageJudge.Pass.TypesInfo
	var all []initializer
	for _, init := range info.InitOrder {
		all = append(all, initializer{Fills: init.Lhs, Code: init.Rhs, Built: nil})
	}
	for _, file := range packageJudge.Pass.Files {
		for _, d := range file.Decls {
			all = append(all, declaredInitializers(info, d)...)
		}
	}
	return all
}

// declaredInitializers lists those that d, a declaration of the package,
// makes apart from its variables' initial values.
func declaredInitializers(info *types.Info, d ast.Decl) []initializer {
	switch d := d.(type) {
	case *ast.FuncDecl:
		if d.Body != nil && isInitFunc(d) {
			return []initializer{{Fills: nil, Code: d.Body, Built: nil}}
		}
	case *ast.GenDecl:
		return typedVariables(info, d)
	}
	return nil
}

// typedVariables lists an initializer for each package-level variable that
// d declares with a type.
func typedVariables(info *types.Info, d *ast.GenDecl) []initializer {
	if d.Tok != token.VAR {
		return nil
	}
	var all []initializer
	for _, spec := range d.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || vs.Type == nil {
			continue
		}
		for _, name := range vs.Names {
			if v, ok := info.Defs[name].(*types.Var); ok {
				all = append(all, initializer{Fills: []*types.Var{v}, Code: name, Built: v.Type()})
			}
		}
	}
	return all
}

// fillings gives, for each of the package's own variables, what filling it
// fails: what every initializer of its group fails. Two variables are of
// one group where one initializer reaches both, since one can hold what
// leads to the other: an initializer reaches those it declares, those it
// names, and those that each function of the package that it reaches
// names. An initializer that reaches no variable of the package is no
// function's failure.
//
// It is to be asked once the functions' verdicts are at their fixed point
// with no filling charged: what a function an initializer calls reads is
// then in the initializer's own group, and so is charged from there.
func (packageJudge *packageJudge) fillings() map[*types.Var][]Failure {
	callees := packageJudge.callees()
	groups := varGroups{}
	byVar := map[*types.Var][]Failure{}
	for _, init := range packageJudge.initializers() {
		j := packageJudge.judgeInitializer(init)
		vars := packageJudge.reachedVars(init, reachedFrom(j.Reached, callees))
		if len(vars) == 0 {
			continue
		}
		for _, v := range vars {
			groups.join(vars[0], v)
		}
		byVar[vars[0]] = append(byVar[vars[0]], j.verdict().Failures...)
	}
	byGroup := map[*types.Var][]Failure{}
	for v, failures := range byVar {
		byGroup[groups.root(v)] = append(byGroup[groups.root(v)], failures...)
	}
	fillings := map[*types.Var][]Failure{}
	for v := range groups {
		if failures := fillingFailures(byGroup[groups.root(v)]); len(failures) > 0 {
			fillings[v] = failures
		}
	}
	return fillings
}

// reachedVars lists the package's own variables that init declares or
// names, or that one of reached, the functions it reaches, names.
func (packageJudge *packageJudge) reachedVars(init initializer, reached keySet[*types.Func]) []*types.Var {
	vars := append(slices.Clone(init.Fills), packageJudge.namedVars(init.Code)...)
	for _, d := range packageJudge.Decls {
		if reached.has(d.Func) {
			vars = append(vars, packageJudge.namedVars(d.Decl.Body)...)
		}
	}
	return vars
}

// judgeInitializer judges what an initializer runs and builds.
func (packageJudge *packageJudge) judgeInitializer(init initializer) *judge {
	initFlows := newInitFlows(claims{Info: packageJudge.Pass.TypesInfo, Catalog: packageJudge.Catalog, Sizes: packageJudge.Pass.TypesSizes}, []ast.Node{init.Code})
	initFlows.settle(packageJudge.lookup)
	j := newJudge(packageJudge.Pass, packageJudge.Catalog, initFlows, packageJudge.lookup, packageJudge.variables(), packageJudge.Selection.has, packageJudge.Types)
	j.Phase = phaseInitialization
	j.selectedUses(init.Code)
	if init.Built == nil {
		j.initializes(init)
	}
	filled := make([]types.Type, 0, len(init.Fills))
	for _, v := range init.Fills {
		filled = append(filled, v.Type())
	}
	j.runsConvertedInternal(init.Code, filled)
	j.converts(init.Code, filled)
	switch code := init.Code.(type) {
	case *ast.BlockStmt:
		j.block(code)
	case ast.Expr:
		if init.Built != nil {
			j.built(init.Built, code.Pos(), code)
			break
		}
		j.expr(code)
	}
	// Nothing orders the pieces of initialization code that can change the
	// bytes, so each string that shares any fails.
	j.failsShares(j.Shares)
	return j
}

// initializes records that each variable init declares shares what init's
// initial value gives.
func (j *judge) initializes(init initializer) {
	if code, ok := init.Code.(ast.Expr); ok {
		for _, v := range init.Fills {
			j.shares(v, []ast.Expr{code})
		}
	}
}

// callees maps each function of the package to those of the package that
// its code reaches, as the fixed point found them.
func (packageJudge *packageJudge) callees() map[*types.Func][]*types.Func {
	callees := map[*types.Func][]*types.Func{}
	for callee, callers := range packageJudge.Dependents {
		for _, caller := range callers {
			callees[caller] = append(callees[caller], callee)
		}
	}
	return callees
}

// reachedFrom is first and every function reached from them by callees.
func reachedFrom(first keySet[*types.Func], callees map[*types.Func][]*types.Func) keySet[*types.Func] {
	reached := keySet[*types.Func]{}
	var visit func(fn *types.Func)
	visit = func(fn *types.Func) {
		if reached.has(fn) {
			return
		}
		reached.add(fn)
		for _, callee := range callees[fn] {
			visit(callee)
		}
	}
	for fn := range first {
		visit(fn)
	}
	return reached
}

// namedVars lists the package's own package-level variables that n names.
func (packageJudge *packageJudge) namedVars(n ast.Node) []*types.Var {
	var vars []*types.Var
	ast.Inspect(n, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		v, ok := packageJudge.Pass.TypesInfo.Uses[id].(*types.Var)
		if ok && isPackageLevel(v) && v.Pkg() == packageJudge.Pass.Pkg {
			vars = append(vars, v)
		}
		return true
	})
	return vars
}

// varGroups is a partition of variables: each maps to another of its
// group, or to itself where it stands for the group.
type varGroups map[*types.Var]*types.Var

func (g varGroups) root(v *types.Var) *types.Var {
	parent, ok := g[v]
	if !ok || parent == v {
		g[v] = v
		return v
	}
	root := g.root(parent)
	g[v] = root
	return root
}

// join makes the groups of a and b one, and reports whether they were two.
func (g varGroups) join(a *types.Var, b *types.Var) bool {
	rootA, rootB := g.root(a), g.root(b)
	g[rootB] = rootA
	return rootA != rootB
}

// group lists the variables of v's group, in the order of their names.
func (g varGroups) group(v *types.Var) []*types.Var {
	if _, joined := g[v]; !joined {
		return []*types.Var{v}
	}
	root := g.root(v)
	var members []*types.Var
	for member := range g {
		if g.root(member) == root {
			members = append(members, member)
		}
	}
	slices.SortFunc(members, func(a *types.Var, b *types.Var) int { return cmp.Compare(a.Name(), b.Name()) })
	return members
}

// fillingFailures gives what the failures of a group's initializers make
// of every function that names one of its variables: for each aspect, the
// first of those that go through a function of the standard library with no
// catalog entry, which stands for all of those, and the first of those that
// go through none. A failure to write, or in foreign code, is one of
// mutable-ambient-read too, since it decides what the variable holds, and
// keeps its own aspect, since the variable can hold the code that fails.
func fillingFailures(failures []Failure) []Failure {
	all := slices.Clone(failures)
	for _, f := range failures {
		if f.Aspect == AspectAmbientWrite || f.Aspect == AspectForeignCode {
			f.Aspect = AspectMutableAmbientRead
			all = append(all, f)
		}
	}
	sortFailures(all)
	var stand []Failure
	for _, f := range all {
		i := slices.IndexFunc(stand, func(s Failure) bool {
			return s.Aspect == f.Aspect && s.Uncataloged.None() == f.Uncataloged.None()
		})
		if i < 0 {
			stand = append(stand, f)
			continue
		}
		stand[i].Uncataloged = stand[i].Uncataloged.with(f.Uncataloged)
	}
	return stand
}

// fillingOf charges the code at pos, which names v, with what filling v
// fails.
func (j *judge) fillingOf(v *types.Var, pos token.Pos) {
	for _, f := range j.Fillings[v] {
		cause := fmt.Sprintf("%s.%s, which its package's global initialization code fills: %s", v.Pkg().Path(), v.Name(), f.Cause)
		j.reached(f.Aspect, "", cause, pos, route{Via: f.Via, Uncataloged: f.Uncataloged})
	}
}
