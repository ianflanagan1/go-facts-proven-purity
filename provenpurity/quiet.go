package provenpurity

import (
	"go/ast"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/analysis"
)

// A function that gives what a package-level variable holds, such as io.EOF,
// gives code that its caller didn't pass. What code that is the variable's
// type doesn't say where it is an interface, but its initial value does,
// where the package that declares it assigns it nowhere. Code that assigns
// it elsewhere makes reading it a mutable-ambient-read, which the function
// that names it fails.

// quietFact says that a package-level variable whose type is an interface
// holds no code that can do something to what it is passed.
type quietFact struct{}

// AFact marks quietFact as a fact.
func (*quietFact) AFact() {}

// initialValues maps each of the package's own variables that its code
// assigns only where it declares it to its initial value.
func initialValues(pass *analysis.Pass) map[*types.Var]ast.Expr {
	assigned := assignedVariables(pass)
	values := map[*types.Var]ast.Expr{}
	for _, init := range pass.TypesInfo.InitOrder {
		if len(init.Lhs) == 1 && !assigned.has(init.Lhs[0]) {
			values[init.Lhs[0]] = init.Rhs
		}
	}
	return values
}

// assignedVariables is the set of variables that the package's code assigns,
// or takes the address of, other than where it declares them.
func assignedVariables(pass *analysis.Pass) keySet[*types.Var] {
	assigned := keySet[*types.Var]{}
	for _, file := range pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			for _, e := range assignedBy(n) {
				if v, ok := rootVariable(pass.TypesInfo, e); ok {
					assigned.add(v)
				}
			}
			return true
		})
	}
	return assigned
}

// rootVariable gives the variable that e is, or is a part of.
func rootVariable(info *types.Info, e ast.Expr) (*types.Var, bool) {
	root := rootIdent(e)
	if root == nil {
		return nil, false
	}
	v, ok := info.Uses[root].(*types.Var)
	if !ok {
		return nil, false
	}
	return v, true
}

// assignedBy lists what n assigns, or takes the address of, which code can
// assign through it.
func assignedBy(n ast.Node) []ast.Expr {
	switch n := n.(type) {
	case *ast.AssignStmt:
		return n.Lhs
	case *ast.RangeStmt:
		return []ast.Expr{n.Key, n.Value}
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			return []ast.Expr{n.X}
		}
	}
	return nil
}

// exportQuiet exports a quietFact on each of the package's own variables
// that isQuiet reports, once its functions have been judged.
func (packageJudge *packageJudge) exportQuiet() {
	for _, init := range packageJudge.initializers() {
		for _, v := range init.Fills {
			if types.IsInterface(v.Type()) && packageJudge.judgeInitializer(init).isQuiet(v) {
				packageJudge.Pass.ExportObjectFact(v, &quietFact{})
			}
		}
	}
}

// isQuiet reports whether v, a package-level variable, holds no code that can
// do something to what it is passed, other than what its type writes, which
// another origin gives.
func (j *judge) isQuiet(v *types.Var) bool {
	if !types.IsInterface(v.Type()) {
		return !j.Flows.suppliesCode(v.Type())
	}
	if v.Pkg() != j.Pass.Pkg {
		return j.Pass.ImportObjectFact(v, &quietFact{})
	}
	value, ok := j.Variables.Initial[v]
	return ok && j.givesQuiet(value)
}

// givesQuiet is isQuiet of what initial, the initial value of a variable,
// gives. No variable's initial value names the variable itself.
func (j *judge) givesQuiet(initial ast.Expr) bool {
	value := ast.Unparen(initial)
	if v, ok := j.namedGlobal(value); ok {
		return j.isQuiet(v)
	}
	if t := j.Pass.TypesInfo.TypeOf(value); !types.IsInterface(t) {
		return !j.Flows.suppliesCode(t) && !j.isActingCode(typedOrigin(t))
	}
	call, ok := value.(*ast.CallExpr)
	if !ok {
		return false
	}
	fn, ok := calleeOf(j.Pass.TypesInfo, call).(*types.Func)
	return ok && !isDynamicMethod(j.Pass.TypesInfo, call) && !j.givesCode(fn)
}
