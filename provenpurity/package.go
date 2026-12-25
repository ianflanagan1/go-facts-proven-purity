package provenpurity

import (
	"errors"
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/ianflanagan1/code-rulebook/gocatalog"
)

// funcDecl is a function the package declares with a body.
type funcDecl struct {
	Func  *types.Func
	Decl  *ast.FuncDecl
	Flows *flows
}

// packageJudge judges every function a package declares, to a fixed point
// over the calls between them.
type packageJudge struct {
	Pass      *analysis.Pass
	Catalog   gocatalog.Catalog
	Source    packageSource
	Selection selection
	Decls     []funcDecl
	Verdicts  map[*types.Func]Verdict
	// Written maps each of the package's own variables that its code changes
	// after initialization to the first place that does.
	Written    places
	Dependents map[*types.Func][]*types.Func
	// Types caches what the judges find of the types the package's code
	// uses.
	Types *typeCache
	// LetOut maps each of the package's own variables that its code lets out
	// to the first place that does.
	LetOut places
	// Sharing groups the variables that global initialization code can make
	// hold one value.
	Sharing varGroups
	// Fillings holds what filling each of the package's own variables fails,
	// once its functions have been judged without.
	Fillings map[*types.Var][]Failure
	// Initial is what initialValues gives of the package.
	Initial map[*types.Var]ast.Expr
}

// maxRounds bounds the fixed point, which grows monotonically and so ends;
// reaching the bound is a bug.
const maxRounds = 1000

func runPackage(pass *analysis.Pass, catalog gocatalog.Catalog) (any, error) {
	source := sourceOf(pass)
	selected, err := newSelection(pass, source)
	if err != nil {
		return nil, err
	}
	packageJudge := &packageJudge{
		Pass: pass, Catalog: catalog, Source: source, Selection: selected, Decls: nil,
		Verdicts: map[*types.Func]Verdict{}, Written: places{},
		Dependents: map[*types.Func][]*types.Func{}, Types: newTypeCache(),
		LetOut: places{}, Sharing: varGroups{}, Fillings: nil, Initial: initialValues(pass),
	}
	exportDynamicNames(pass)
	packageJudge.collect()
	if err := packageJudge.judgeAll(); err != nil {
		return nil, err
	}
	for _, decl := range packageJudge.Decls {
		verdict, ok := packageJudge.Verdicts[decl.Func]
		if !ok {
			continue
		}
		pass.ExportObjectFact(decl.Func, &functionFact{Verdict: verdict})
	}
	packageJudge.exportQuiet()
	return Result{lookup: packageJudge.lookup}, nil
}

// judgeAll judges every function: first with no variable's filling charged,
// again for as long as global initialization code is found to make more
// variables ones that code can change, or share a value, then, outside the
// standard library, with what that shows filling each fails.
func (packageJudge *packageJudge) judgeAll() error {
	if err := packageJudge.fixpoint(); err != nil || packageJudge.Source == sourceStandard {
		return err
	}
	for packageJudge.judgeInitializers() {
		if err := packageJudge.fixpoint(); err != nil {
			return err
		}
	}
	packageJudge.Fillings = packageJudge.fillings()
	return packageJudge.fixpoint()
}

func (packageJudge *packageJudge) collect() {
	info := packageJudge.Pass.TypesInfo
	for _, file := range packageJudge.Pass.Files {
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || isInitFunc(fd) {
				continue
			}
			fn, ok := info.Defs[fd.Name].(*types.Func)
			if !ok {
				continue
			}
			packageJudge.Decls = append(packageJudge.Decls, funcDecl{Func: fn, Decl: fd, Flows: newFlows(claims{Info: info, Catalog: packageJudge.Catalog, Sizes: packageJudge.Pass.TypesSizes}, fd.Recv, fd.Type, fd.Body)})
			packageJudge.Verdicts[fn] = Verdict{Failures: nil, CodeRunningParameters: nil, ResultRunningParameters: nil, ShallowChangedParameters: nil, ArgumentFilledParameters: nil, Gives: GivesNoActingCode, ConvertedTypeParameters: nil, SharedParameters: nil}
		}
	}
}

func isInitFunc(fd *ast.FuncDecl) bool {
	return fd.Recv == nil && fd.Name.Name == "init"
}

// lookup gives the verdict on fn: the catalog's for an operation it
// records, this package's for one it declares, and the fact's for one
// another package declares. Of a function the catalog records, only what
// giving says comes from its body. A function with no entry, of another
// package the catalog has an entry for every function of, has none.
func (packageJudge *packageJudge) lookup(called *types.Func) (Verdict, bool) {
	fn := called.Origin()
	if op, ok := packageJudge.Catalog.Function(fn); ok {
		verdict := verdictOf(op, anyCall)
		verdict.ConvertedTypeParameters = typeParameterNames(fn)
		packageJudge.giving(&verdict, fn)
		return verdict, true
	}
	isElsewhere := fn.Pkg() != nil && fn.Pkg() != packageJudge.Pass.Pkg
	verdict, ok := packageJudge.read(fn)
	if !ok || isElsewhere && packageJudge.Catalog.CompletePackages[fn.Pkg().Path()] {
		return Verdict{Failures: nil, CodeRunningParameters: nil, ResultRunningParameters: nil, ShallowChangedParameters: nil, ArgumentFilledParameters: nil, Gives: GivesNoActingCode, ConvertedTypeParameters: nil, SharedParameters: nil}, false
	}
	return verdict, true
}

// read is lookup from fn's body alone.
func (packageJudge *packageJudge) read(fn *types.Func) (Verdict, bool) {
	if fn.Pkg() == packageJudge.Pass.Pkg {
		v, ok := packageJudge.Verdicts[fn]
		if !ok {
			return Verdict{Failures: nil, CodeRunningParameters: nil, ResultRunningParameters: nil, ShallowChangedParameters: nil, ArgumentFilledParameters: nil, Gives: GivesNoActingCode, ConvertedTypeParameters: nil, SharedParameters: nil}, false
		}
		return v, true
	}
	fact := functionFact{Verdict: Verdict{Failures: nil, CodeRunningParameters: nil, ResultRunningParameters: nil, ShallowChangedParameters: nil, ArgumentFilledParameters: nil, Gives: GivesNoActingCode, ConvertedTypeParameters: nil, SharedParameters: nil}}
	if !packageJudge.Pass.ImportObjectFact(fn, &fact) {
		return Verdict{Failures: nil, CodeRunningParameters: nil, ResultRunningParameters: nil, ShallowChangedParameters: nil, ArgumentFilledParameters: nil, Gives: GivesNoActingCode, ConvertedTypeParameters: nil, SharedParameters: nil}, false
	}
	return fact.Verdict, true
}

// judgeFunc judges d, again while what its code puts in an interface grows
// past what the judge was told it does, which grows each time and so ends.
func (packageJudge *packageJudge) judgeFunc(d funcDecl) *judge {
	converted := keySet[string]{}
	for {
		j := packageJudge.judgeFuncAssuming(d, converted)
		if !slices.ContainsFunc(sortedKeys(j.ConvertedParameters), func(name string) bool { return !converted.has(name) }) {
			return j
		}
		converted = j.ConvertedParameters
	}
}

// judgeFuncAssuming judges d, told that its code puts values of the type
// parameters that converted names in an interface.
func (packageJudge *packageJudge) judgeFuncAssuming(d funcDecl, converted keySet[string]) *judge {
	d.Flows.settle(packageJudge.lookup)
	j := newJudge(packageJudge.Pass, packageJudge.Catalog, d.Flows, packageJudge.lookup, packageJudge.variables(), packageJudge.Selection.has, packageJudge.Types)
	j.Converting = converted
	j.Fillings = packageJudge.Fillings
	j.nameParams(d.Decl.Recv, d.Decl.Type)
	j.steadyParams(d.Decl.Body)
	j.selectedUses(d.Decl)
	j.block(d.Decl.Body)
	j.runsConvertedInternal(d.Decl, nil)
	j.converts(d.Decl, nil)
	j.returns(d.Decl.Type)
	j.gives(d.Func.Signature(), d.Decl)
	j.settleShares(d.Decl)
	return j
}

// fixpoint judges each function until no verdict changes, re-judging a
// function whenever one it reaches changes, and every function whenever
// code is found to change or let out another package-level variable.
func (packageJudge *packageJudge) fixpoint() error {
	w := newWorklist(packageJudge.Decls)
	limit := maxRounds * (len(packageJudge.Decls) + 1)
	for steps := 0; ; steps++ {
		if steps > limit {
			return errors.New("provenpurity: no fixed point reached in " + packageJudge.Pass.Pkg.Path())
		}
		d, ok := w.pop()
		if !ok {
			return nil
		}
		j := packageJudge.judgeFunc(d)
		if packageJudge.addChangeable(j) {
			w.pushAll(packageJudge.Decls)
		}
		packageJudge.addDependent(d.Func, j.Reached, w)
		verdict := j.verdict()
		if prev, ok := packageJudge.Verdicts[d.Func]; !ok || !equalVerdicts(verdict, prev) {
			packageJudge.Verdicts[d.Func] = verdict
			packageJudge.Types.forget(d.Func)
			w.push(packageJudge.Dependents[d.Func]...)
		}
	}
}

// addDependent records that caller reaches each function of the package in
// reached, so that a change to one re-judges it.
func (packageJudge *packageJudge) addDependent(caller *types.Func, reached keySet[*types.Func], w *worklist) {
	for fn := range reached {
		if w.has(fn) && !slices.Contains(packageJudge.Dependents[fn], caller) {
			packageJudge.Dependents[fn] = append(packageJudge.Dependents[fn], caller)
		}
	}
}

// worklist is the functions of the package waiting to be judged, each at
// most once at a time.
type worklist struct {
	Queue  []*types.Func
	Queued keySet[*types.Func]
	ByFunc map[*types.Func]funcDecl
}

func newWorklist(decls []funcDecl) *worklist {
	w := &worklist{Queue: nil, Queued: keySet[*types.Func]{}, ByFunc: map[*types.Func]funcDecl{}}
	for _, d := range decls {
		w.ByFunc[d.Func] = d
	}
	w.pushAll(decls)
	return w
}

func (w *worklist) has(fn *types.Func) bool {
	_, ok := w.ByFunc[fn]
	return ok
}

// pop takes the next function to judge, and reports false when none is
// waiting.
func (w *worklist) pop() (funcDecl, bool) {
	for len(w.Queue) > 0 {
		fn := w.Queue[0]
		w.Queue = w.Queue[1:]
		delete(w.Queued, fn)
		if d, ok := w.ByFunc[fn]; ok {
			return d, true
		}
	}
	return funcDecl{}, false
}

func (w *worklist) push(fns ...*types.Func) {
	for _, fn := range fns {
		if !w.Queued.has(fn) {
			w.Queued.add(fn)
			w.Queue = append(w.Queue, fn)
		}
	}
}

func (w *worklist) pushAll(decls []funcDecl) {
	for _, d := range decls {
		w.push(d.Func)
	}
}

// addChangeable takes in which of the package's variables j found that code
// changes or lets out, and reports whether that tells more.
func (packageJudge *packageJudge) addChangeable(j *judge) bool {
	written, letOut := packageJudge.addWritten(j.Written), packageJudge.addLets(j.Lets)
	return written || letOut
}

func (packageJudge *packageJudge) addWritten(written places) bool {
	grew := false
	for v, pos := range written {
		if v.Pkg() == packageJudge.Pass.Pkg {
			grew = packageJudge.Written.add(packageJudge.Pass.Fset, v, pos) || grew
		}
	}
	return grew
}

// addLets takes in what some code lets out, and reports whether that tells
// more. Outside the standard library, whose variables the catalog lists.
func (packageJudge *packageJudge) addLets(found lets) bool {
	if packageJudge.Source == sourceStandard {
		return false
	}
	grew := false
	for v, pos := range found.Out {
		grew = packageJudge.LetOut.add(packageJudge.Pass.Fset, v, pos) || grew
	}
	for _, pair := range found.Shared {
		grew = packageJudge.Sharing.join(pair[0], pair[1]) || grew
	}
	return grew
}

// judgeInitializers takes in which of the package's variables its global
// initialization code lets out, or builds function literals that change,
// and reports whether that tells more.
func (packageJudge *packageJudge) judgeInitializers() bool {
	grew := false
	for _, init := range packageJudge.initializers() {
		grew = packageJudge.addChangeable(packageJudge.judgeInitializer(init)) || grew
	}
	return grew
}

func equalVerdicts(a Verdict, b Verdict) bool {
	return a.Gives == b.Gives && slices.Equal(a.CodeRunningParameters, b.CodeRunningParameters) &&
		slices.Equal(a.ResultRunningParameters, b.ResultRunningParameters) &&
		slices.Equal(a.ShallowChangedParameters, b.ShallowChangedParameters) &&
		slices.Equal(a.ArgumentFilledParameters, b.ArgumentFilledParameters) &&
		slices.Equal(a.ConvertedTypeParameters, b.ConvertedTypeParameters) &&
		slices.Equal(a.SharedParameters, b.SharedParameters) &&
		slices.EqualFunc(a.Failures, b.Failures, func(x Failure, y Failure) bool {
			return x.Aspect == y.Aspect && x.Parameter == y.Parameter && x.Cause == y.Cause &&
				x.Position == y.Position && slices.Equal(x.Via, y.Via) && x.Uncataloged.equal(y.Uncataloged)
		})
}

// isStandard reports whether the package being analyzed is the standard
// library's, or one of its tests: one in no module with a path, whose
// import path's first element has no dot. analysistest gives every package
// a module with no path, so its fixtures sit under dotted paths.
func isStandard(pass *analysis.Pass) bool {
	inModule := pass.Module != nil && pass.Module.Path != ""
	return !inModule && isStandardPath(strings.TrimSuffix(pass.Pkg.Path(), ".test"))
}

// packageSource is whose code the package being analyzed is.
type packageSource int

const (
	// sourceDependency is another module's, at the version the build resolves.
	sourceDependency packageSource = iota
	// sourceProject is the project's own.
	sourceProject
	// sourceStandard is the standard library's, or one of its tests.
	sourceStandard
)

// sourceOf is whose code the package that pass analyzes is.
func sourceOf(pass *analysis.Pass) packageSource {
	switch {
	case isStandard(pass):
		return sourceStandard
	case inProject(pass.Module):
		return sourceProject
	default:
		return sourceDependency
	}
}

func isStandardPath(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}
