package provenpurity

import (
	"errors"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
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
	Pass       *analysis.Pass
	Catalog    catalog
	Standard   bool
	Selection  selection
	Decls      []funcDecl
	Verdicts   map[*types.Func]Verdict
	Written    map[*types.Var]bool
	Dependents map[*types.Func][]*types.Func
	// Types caches what the judges find of the types the package's code
	// uses.
	Types *typeCache
	// LetOut maps each of the package's own variables that its code lets out
	// to the first place that does.
	LetOut map[*types.Var]token.Pos
	// Sharing groups the variables that global initialization code can make
	// hold one value.
	Sharing varGroups
	// Fillings holds what filling each of the package's own variables fails,
	// once its functions have been judged without.
	Fillings map[*types.Var][]Failure
}

// maxRounds bounds the fixed point, which grows monotonically and so ends;
// reaching the bound is a bug.
const maxRounds = 1000

func runPackage(pass *analysis.Pass, catalog catalog) (any, error) {
	standard := isStandard(pass)
	selected, err := newSelection(pass, !standard && inProject(pass.Module))
	if err != nil {
		return nil, err
	}
	packageJudge := &packageJudge{
		Pass: pass, Catalog: catalog, Standard: standard, Selection: selected, Decls: nil,
		Verdicts: map[*types.Func]Verdict{}, Written: map[*types.Var]bool{},
		Dependents: map[*types.Func][]*types.Func{}, Types: newTypeCache(),
		LetOut: map[*types.Var]token.Pos{}, Sharing: varGroups{}, Fillings: nil,
	}
	if packageJudge.Standard && catalog.Packages[pass.Pkg.Path()] {
		return Result{lookup: packageJudge.lookup}, nil
	}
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
	return Result{lookup: packageJudge.lookup}, nil
}

// judgeAll judges every function: first with no variable's filling charged,
// again for as long as global initialization code is found to make more
// variables ones that code can change, or share a value, then, outside the
// standard library, with what that shows filling each fails.
func (packageJudge *packageJudge) judgeAll() error {
	if err := packageJudge.fixpoint(); err != nil || packageJudge.Standard {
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
			packageJudge.Decls = append(packageJudge.Decls, funcDecl{Func: fn, Decl: fd, Flows: newFlows(info, fd.Recv, fd.Type, fd.Body)})
			packageJudge.Verdicts[fn] = Verdict{Failures: nil, CodeRunningParameters: nil}
		}
	}
}

func isInitFunc(fd *ast.FuncDecl) bool {
	return fd.Recv == nil && fd.Name.Name == "init"
}

// lookup gives the verdict on fn: the catalog's for an operation it
// records, this package's for one it declares, and the fact's for one
// another package declares. A function with no entry, of a package the
// catalog has an entry for every function of, has none: the analyzer reads
// no body there.
func (packageJudge *packageJudge) lookup(called *types.Func) (Verdict, bool) {
	fn := called.Origin()
	if op, ok := packageJudge.Catalog.function(fn); ok {
		return op.verdict(anyCall), true
	}
	if fn.Pkg() != nil && packageJudge.Catalog.Packages[fn.Pkg().Path()] {
		return Verdict{Failures: nil, CodeRunningParameters: nil}, false
	}
	if fn.Pkg() == packageJudge.Pass.Pkg {
		v, ok := packageJudge.Verdicts[fn]
		if !ok {
			return Verdict{Failures: nil, CodeRunningParameters: nil}, false
		}
		return v, true
	}
	fact := functionFact{Verdict: Verdict{Failures: nil, CodeRunningParameters: nil}}
	if !packageJudge.Pass.ImportObjectFact(fn, &fact) {
		return Verdict{Failures: nil, CodeRunningParameters: nil}, false
	}
	return fact.Verdict, true
}

// catalogName names fn as the catalog does: strings.Repeat,
// (*strings.Builder).WriteString, time.Time.Format.
func catalogName(fn *types.Func) string {
	recv := fn.Signature().Recv()
	if recv == nil {
		return fn.Pkg().Name() + "." + fn.Name()
	}
	t, pointer := recv.Type(), false
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t, pointer = p.Elem(), true
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return ""
	}
	base := fn.Pkg().Name() + "." + named.Obj().Name()
	if pointer {
		return "(*" + base + ")." + fn.Name()
	}
	return base + "." + fn.Name()
}

// changeable reports whether reading v reads global state: a
// standard-library variable listed as one it holds for code to change; a
// variable code outside its package can name, which code the check never
// reads can change; one code in the package changes after initialization;
// one whose content code in the package lets out, which any code can then
// change; or one that can hold the same value as any of these. What the package's global initialization code fills a
// variable from is judged apart, by [packageJudge.fillings].
func (packageJudge *packageJudge) changeable(v *types.Var) bool {
	pkg := v.Pkg()
	if pkg == nil {
		return false
	}
	if isStandardPath(pkg.Path()) {
		return packageJudge.Catalog.Holders[pkg.Name()+"."+v.Name()] || (pkg == packageJudge.Pass.Pkg && packageJudge.Written[v])
	}
	if pkg != packageJudge.Pass.Pkg {
		return true
	}
	return slices.ContainsFunc(packageJudge.Sharing.group(v), func(v *types.Var) bool {
		_, letOut := packageJudge.LetOut[v]
		return v.Exported() || packageJudge.Written[v] || letOut
	})
}

func (packageJudge *packageJudge) judgeFunc(d funcDecl) *judge {
	j := newJudge(packageJudge.Pass, packageJudge.Catalog, d.Flows, packageJudge.lookup, packageJudge.changeable, packageJudge.Selection.has, packageJudge.Types)
	j.Fillings = packageJudge.Fillings
	j.nameParams(d.Decl.Recv, d.Decl.Type)
	j.selectedUses(d.Decl)
	j.block(d.Decl.Body)
	j.returns(d.Decl.Type)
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
			w.push(packageJudge.Dependents[d.Func]...)
		}
	}
}

// addDependent records that caller reaches each function of the package in
// reached, so that a change to one re-judges it.
func (packageJudge *packageJudge) addDependent(caller *types.Func, reached map[*types.Func]bool, w *worklist) {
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
	Queued map[*types.Func]bool
	ByFunc map[*types.Func]funcDecl
}

func newWorklist(decls []funcDecl) *worklist {
	w := &worklist{Queue: nil, Queued: map[*types.Func]bool{}, ByFunc: map[*types.Func]funcDecl{}}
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
		w.Queued[fn] = false
		if d, ok := w.ByFunc[fn]; ok {
			return d, true
		}
	}
	return funcDecl{}, false
}

func (w *worklist) push(fns ...*types.Func) {
	for _, fn := range fns {
		if !w.Queued[fn] {
			w.Queued[fn] = true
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

func (packageJudge *packageJudge) addWritten(written map[*types.Var]bool) bool {
	grew := false
	for v := range written {
		if v.Pkg() == packageJudge.Pass.Pkg && !packageJudge.Written[v] {
			packageJudge.Written[v] = true
			grew = true
		}
	}
	return grew
}

// addLets takes in what some code lets out, and reports whether that tells
// more. Outside the standard library, whose variables the catalog lists.
func (packageJudge *packageJudge) addLets(found lets) bool {
	if packageJudge.Standard {
		return false
	}
	grew := false
	for v, pos := range found.Out {
		if first, ok := packageJudge.LetOut[v]; !ok || pos < first {
			packageJudge.LetOut[v] = pos
			grew = true
		}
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
	return slices.Equal(a.CodeRunningParameters, b.CodeRunningParameters) &&
		slices.EqualFunc(a.Failures, b.Failures, func(x Failure, y Failure) bool {
			return x.Aspect == y.Aspect && x.Parameter == y.Parameter && x.Cause == y.Cause &&
				x.Position == y.Position && slices.Equal(x.Via, y.Via) && slices.Equal(x.Uncataloged, y.Uncataloged)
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

func isStandardPath(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}
