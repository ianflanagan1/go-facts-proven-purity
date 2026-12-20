package provenpurity

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strings"
)

// places maps each of some variables to the first place in the source that
// something happens to it.
type places map[*types.Var]token.Pos

// add notes that it happens to v at pos, and reports whether that tells
// more: no place was noted, or a later one was. fset orders places of two
// files by the files' names, since their positions are in the order the
// files were parsed in, which can differ between runs.
func (p places) add(fset *token.FileSet, v *types.Var, pos token.Pos) bool {
	if first, ok := p[v]; ok && !before(fset.Position(pos), fset.Position(first)) {
		return false
	}
	p[v] = pos
	return true
}

func before(a token.Position, b token.Position) bool {
	return cmp.Or(cmp.Compare(a.Filename, b.Filename), cmp.Compare(a.Offset, b.Offset)) < 0
}

// variables is what a judge asks of package-level variables.
type variables struct {
	// Changeable gives why reading one reads global state, as the end of a
	// cause, and reports false where it doesn't.
	Changeable func(v *types.Var) (string, bool)
	// DeclareConstant says, as the end of a cause, how to declare one as a
	// constant instead, where it is a sentinel error of the project's own,
	// and is empty for any other.
	DeclareConstant func(v *types.Var) string
	// CompareInShell says, as the end of a cause, where to compare with one
	// instead, where it is a sentinel error of the standard library's that
	// the project's own code names, and is empty for any other.
	CompareInShell func(v *types.Var) string
	// Initial is what initialValues gives of the package.
	Initial map[*types.Var]ast.Expr
}

func (packageJudge *packageJudge) variables() variables {
	return variables{
		Changeable: packageJudge.changeable, DeclareConstant: packageJudge.declareConstant,
		CompareInShell: packageJudge.compareInShell, Initial: packageJudge.Initial,
	}
}

// changeable gives why reading v reads global state, as the end of a
// cause, and reports false where it doesn't. It does for a standard-library
// variable listed as one it holds for code to change; a variable code
// outside its package can name, which code the check never reads can
// change; one that code in the package changes after initialization; one
// whose content code in the package lets out, which any code can then
// change; or one that can hold the same value as any of these. What the
// package's global initialization code fills a variable from is judged
// apart, by [packageJudge.fillings].
func (packageJudge *packageJudge) changeable(v *types.Var) (string, bool) {
	pkg := v.Pkg()
	if pkg == nil {
		return "", false
	}
	if isStandardPath(pkg.Path()) {
		return "", packageJudge.Catalog.ChangeableHolders[pkg.Name()+"."+v.Name()] || packageJudge.isWritten(v)
	}
	if v.Exported() || pkg != packageJudge.Pass.Pkg {
		return ", since code outside its package can assign it" + packageJudge.declareConstant(v), true
	}
	if why, ok := packageJudge.changedByItsPackage(v, "what it holds"); ok {
		return ", since " + why, true
	}
	why := packageJudge.throughAnother(v)
	return why, why != ""
}

// throughAnother gives why code can change what v holds through another
// variable that can hold the same value, and is empty where none can.
func (packageJudge *packageJudge) throughAnother(v *types.Var) string {
	for _, other := range packageJudge.Sharing.group(v) {
		if why, ok := packageJudge.changedByItsPackage(other, "what that holds"); ok {
			return fmt.Sprintf(", since it can hold the same value as %s, and %s", nameOf(other), why)
		}
		if other.Exported() {
			return fmt.Sprintf(", since it can hold the same value as %s, which code outside its package can change", nameOf(other))
		}
	}
	return ""
}

func (packageJudge *packageJudge) isWritten(v *types.Var) bool {
	_, written := packageJudge.Written[v]
	return written
}

// changedByItsPackage says how code of the package that declares v can make
// what v holds change, which the sentence calls held, and reports false
// where none does.
func (packageJudge *packageJudge) changedByItsPackage(v *types.Var, held string) (string, bool) {
	if pos, ok := packageJudge.Written[v]; ok {
		return fmt.Sprintf("code changes %s at %s%s", held, packageJudge.line(pos), packageJudge.declareConstant(v)), true
	}
	if pos, ok := packageJudge.LetOut[v]; ok {
		return fmt.Sprintf("%s is let out at %s, to code that can change it%s", held, packageJudge.line(pos), packageJudge.declareConstant(v)), true
	}
	return "", false
}

// line names the line pos is on, in a file of the package being judged.
func (packageJudge *packageJudge) line(pos token.Pos) string {
	at := packageJudge.Pass.Fset.Position(pos)
	return fmt.Sprintf("%s:%d", filepath.Base(at.Filename), at.Line)
}

// declareConstant says, as the end of a cause, how to declare v as a
// constant instead, where v is a sentinel error that the project's own code
// declares: a variable of type error with an initial value. It is empty for
// any other variable, and for every one in code outside the project, which
// the project can't change.
func (packageJudge *packageJudge) declareConstant(v *types.Var) string {
	if !packageJudge.ofProject() || !isErrorVariable(v) || !packageJudge.ownWithValue(v) {
		return ""
	}
	return fmt.Sprintf("; declare %s as a constant of a string type that has an Error method, as const %s = sentinelError(\"...\")", v.Name(), v.Name())
}

// compareInShell says, as the end of the cause of a comparison with v, where
// to compare instead, where v is a sentinel error that the standard library
// declares, so that the project can't declare it as a constant. It is empty
// for any other variable, and for every one in code outside the project.
func (packageJudge *packageJudge) compareInShell(v *types.Var) string {
	if !packageJudge.ofProject() || !isErrorVariable(v) || !isStandardPath(v.Pkg().Path()) {
		return ""
	}
	return fmt.Sprintf("; compare with %s.%s in the shell, where the error arrives, and pass on a value of your own", v.Pkg().Name(), v.Name())
}

// ofProject reports whether the package being judged is the project's own.
func (packageJudge *packageJudge) ofProject() bool {
	return !packageJudge.Standard && inProject(packageJudge.Pass.Module)
}

// isErrorVariable reports whether v's type is error.
func isErrorVariable(v *types.Var) bool {
	return types.Identical(v.Type(), types.Universe.Lookup("error").Type())
}

// ownWithValue reports whether v has an initial value, for a variable of
// the package being judged, and whether its package is of the same module,
// for any other, whose initial value isn't known here.
func (packageJudge *packageJudge) ownWithValue(v *types.Var) bool {
	pass := packageJudge.Pass
	if v.Pkg() == pass.Pkg {
		return slices.ContainsFunc(pass.TypesInfo.InitOrder, func(init *types.Initializer) bool { return slices.Contains(init.Lhs, v) })
	}
	module := pass.Module
	return module != nil && module.Path != "" && inProject(module) && strings.HasPrefix(v.Pkg().Path()+"/", module.Path+"/")
}

// sentinelAdvice is the advice on comparing with the first sentinel error
// among operands that a package-level variable holds, and empty for none.
func (j *judge) sentinelAdvice(operands map[string][]ast.Expr) string {
	for _, e := range allOperands(operands) {
		v, ok := j.namedGlobal(e)
		if !ok {
			continue
		}
		if advice := j.Variables.DeclareConstant(v) + j.Variables.CompareInShell(v); advice != "" {
			return advice
		}
	}
	return ""
}

// namedGlobal is the package-level variable that e names.
func (j *judge) namedGlobal(e ast.Expr) (*types.Var, bool) {
	var id *ast.Ident
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	default:
		return nil, false
	}
	v, ok := j.Pass.TypesInfo.Uses[id].(*types.Var)
	if !ok || !isPackageLevel(v) {
		return nil, false
	}
	return v, true
}
