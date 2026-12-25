package provenpurity

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/build/constraint"
	"go/token"
	"go/types"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// selectedFact records that the build selects a declaration of the
// project's own: a file with a build constraint declares it, or its
// declaration names one that the build selects.
type selectedFact struct{}

// AFact marks selectedFact as a fact.
func (*selectedFact) AFact() {}

// selection is the declarations of the project's own that the build
// selects, as the catalog's build-selected-declaration-use says: those of
// the package being analyzed, and those of the packages it imports, which
// their facts record.
type selection struct {
	Pass *analysis.Pass
	Own  keySet[types.Object]
}

// newSelection finds the declarations of the package that the build
// selects, and exports a fact on each. A package that isn't the project's
// own has none: what a dependency or the standard library selects by build
// is a platform-variance.
func newSelection(pass *analysis.Pass, source packageSource) (selection, error) {
	selected := selection{Pass: pass, Own: keySet[types.Object]{}}
	if source != sourceProject {
		return selected, nil
	}
	for _, file := range pass.Files {
		constrained, err := isConstrained(pass.Fset, file)
		if err != nil {
			return selection{}, err
		}
		if constrained {
			selected.addDeclared(file)
		}
	}
	declarations := declarationsOf(pass.Files)
	for selected.addDerived(declarations) {
	}
	for obj := range selected.Own {
		pass.ExportObjectFact(obj, &selectedFact{})
	}
	return selected, nil
}

// inProject reports whether a package of module is the project's own
// rather than a dependency's. A dependency is a module at a version; the
// module being built, a module of its workspace and a package in no module
// have none.
func inProject(module *analysis.Module) bool {
	return module == nil || module.Version == ""
}

// has reports whether the build selects what obj denotes.
func (selected selection) has(obj types.Object) bool {
	if obj == nil || obj.Pkg() == nil {
		return false
	}
	declared := declarationOf(obj)
	if declared.Pkg() == selected.Pass.Pkg {
		return selected.Own.has(declared)
	}
	return selected.Pass.ImportObjectFact(declared, &selectedFact{})
}

// declarationOf gives the function, method or field that obj is an
// instance of, where it is one of an instantiated generic type or
// function, and obj itself otherwise.
func declarationOf(obj types.Object) types.Object {
	switch o := obj.(type) {
	case *types.Func:
		return o.Origin()
	case *types.Var:
		return o.Origin()
	default:
		return obj
	}
}

// add takes in obj, and reports whether it wasn't selected already.
func (selected selection) add(obj types.Object) bool {
	if obj == nil || selected.Own.has(obj) {
		return false
	}
	selected.Own.add(obj)
	return true
}

// addDeclared takes in what a file with a build constraint declares at
// package level: each function, method, constant, variable and type, and
// each field and method that a type's declaration writes.
func (selected selection) addDeclared(file *ast.File) {
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			selected.add(selected.Pass.TypesInfo.Defs[d.Name])
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				selected.addSpecified(spec)
			}
		}
	}
}

// addSpecified takes in what one specification of a declaration declares.
func (selected selection) addSpecified(spec ast.Spec) {
	info := selected.Pass.TypesInfo
	switch s := spec.(type) {
	case *ast.ValueSpec:
		for _, name := range s.Names {
			selected.add(info.Defs[name])
		}
	case *ast.TypeSpec:
		selected.add(info.Defs[s.Name])
		selected.addMembers(s.Type)
	}
}

// addMembers takes in each field and method that a type expression writes.
func (selected selection) addMembers(typeExpr ast.Expr) {
	info := selected.Pass.TypesInfo
	ast.Inspect(typeExpr, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		switch member := info.Defs[id].(type) {
		case *types.Var:
			if member.IsField() {
				selected.add(member)
			}
		case *types.Func:
			selected.add(member)
		}
		return true
	})
}

// declaration is the names that one specification at package level
// declares, constants, variables or a type, and the code they are made
// from: the type and the expressions that give constants and variables
// their values, and a type's parameters and the type it is declared as.
type declaration struct {
	Names []*ast.Ident
	From  []ast.Node
}

// declarationsOf lists the constants, variables and types that the files
// declare at package level.
func declarationsOf(files []*ast.File) []declaration {
	var declarations []declaration
	for _, file := range files {
		for _, d := range file.Decls {
			if gen, ok := d.(*ast.GenDecl); ok {
				declarations = append(declarations, specified(gen)...)
			}
		}
	}
	return declarations
}

// specified lists what one declaration declares, each specification apart.
func specified(gen *ast.GenDecl) []declaration {
	var declarations []declaration
	var typeExpr ast.Expr
	var values []ast.Expr
	for _, spec := range gen.Specs {
		switch s := spec.(type) {
		case *ast.TypeSpec:
			from := []ast.Node{s.Type}
			if s.TypeParams != nil {
				from = append(from, s.TypeParams)
			}
			declarations = append(declarations, declaration{Names: []*ast.Ident{s.Name}, From: from})
		case *ast.ValueSpec:
			// A constant with no type and no value repeats the last one's,
			// so the last one's are what it is made from.
			if gen.Tok != token.CONST || s.Type != nil || len(s.Values) > 0 {
				typeExpr, values = s.Type, s.Values
			}
			declarations = append(declarations, declaration{Names: s.Names, From: valueSources(typeExpr, values)})
		}
	}
	return declarations
}

// valueSources lists the code a constant or a variable is made from: its
// type, where it declares one, and the expressions that give its value.
func valueSources(typeExpr ast.Expr, values []ast.Expr) []ast.Node {
	var from []ast.Node
	if typeExpr != nil {
		from = append(from, typeExpr)
	}
	for _, value := range values {
		from = append(from, value)
	}
	return from
}

// addDerived takes in each constant, variable and type that is made from
// a selected declaration, by naming it, and reports whether it found one
// that wasn't selected already. A function isn't taken in: its own code
// performs the operation where it names one.
func (selected selection) addDerived(declarations []declaration) bool {
	grew := false
	for _, declaration := range declarations {
		if !slices.ContainsFunc(declaration.From, selected.names) {
			continue
		}
		for _, name := range declaration.Names {
			if selected.add(selected.Pass.TypesInfo.Defs[name]) {
				grew = true
			}
		}
	}
	return grew
}

// names reports whether the code under n names a selected declaration.
func (selected selection) names(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && selected.has(selected.Pass.TypesInfo.Uses[id]) {
			found = true
		}
		return !found
	})
	return found
}

// isConstrained reports whether the build selects file by a build
// constraint: a //go:build or // +build line above its package clause, or
// a name that ends in an operating system or an architecture.
func isConstrained(fset *token.FileSet, file *ast.File) (bool, error) {
	for _, group := range file.Comments {
		if group.Pos() >= file.Package {
			break
		}
		for _, comment := range group.List {
			if constraint.IsGoBuild(comment.Text) || constraint.IsPlusBuild(comment.Text) {
				return true, nil
			}
		}
	}
	suffixed, err := hasPlatformSuffix(filepath.Base(fset.Position(file.Package).Filename))
	if err != nil {
		return false, err
	}
	return suffixed, nil
}

// hasPlatformSuffix reports whether go/build leaves a file of this name
// out of the build for some operating system or architecture. It asks
// go/build, which keeps the list of them, whether a build for no platform
// holds a file of this name with no constraint written in it: such a build
// holds the file exactly when its name constrains it to none.
func hasPlatformSuffix(name string) (bool, error) {
	noPlatform := build.Context{
		GOARCH: "", GOOS: "", GOROOT: "", GOPATH: "", Dir: "",
		CgoEnabled: false, UseAllFiles: false, Compiler: "",
		BuildTags: nil, ToolTags: nil, ReleaseTags: nil, InstallSuffix: "",
		JoinPath: nil, SplitPathList: nil, IsAbsPath: nil, IsDir: nil, HasSubdir: nil, ReadDir: nil,
		OpenFile: func(string) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("package p\n")), nil
		},
	}
	held, err := noPlatform.MatchFile("", name)
	if err != nil {
		return false, fmt.Errorf("provenpurity: asking go/build whether %s is in a build: %w", name, err)
	}
	return !held, nil
}

// nameOf names a declaration as a failure's cause does: a function or a
// method in full, and anything else by its package's path and its name.
func nameOf(obj types.Object) string {
	if fn, ok := obj.(*types.Func); ok {
		return fn.FullName()
	}
	return obj.Pkg().Path() + "." + obj.Name()
}
