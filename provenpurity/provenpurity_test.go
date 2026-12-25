package provenpurity_test

import (
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/types"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	"github.com/ianflanagan1/go-facts-proven-purity/provenpurity"
)

// Fixtures live under testdata/src at dotted import paths, such as
// example.com/basic, so that they don't count as the standard library's.
//
// The analyzer reports nothing, so its verdicts are tested through probe,
// a test-only analyzer that reports, at each function, the aspects it
// fails, each argument-changing or identity-reading one with its
// parameter, the parameters it runs code through, and those whose bytes a
// string can share.
//
// reports gives each package's reporter by its import path.
func newProbe(t *testing.T, reports map[string]reporter) *analysis.Analyzer {
	t.Helper()
	provenpurityAnalyzer, err := provenpurity.NewAnalyzer()
	if err != nil {
		t.Fatal(err)
	}
	return &analysis.Analyzer{
		Name:             "probe",
		Doc:              "reports what the provenpurity result says of each function",
		Requires:         []*analysis.Analyzer{provenpurityAnalyzer},
		URL:              "",
		Flags:            *flag.NewFlagSet("probe", flag.ContinueOnError),
		RunDespiteErrors: false,
		ResultType:       nil,
		FactTypes:        nil,
		Run: func(pass *analysis.Pass) (any, error) {
			res, ok := pass.ResultOf[provenpurityAnalyzer].(provenpurity.Result)
			if !ok {
				return nil, errors.New("no provenpurity result")
			}
			report, ok := reports[pass.Pkg.Path()]
			if !ok {
				return nil, fmt.Errorf("no reporter for %s", pass.Pkg.Path())
			}
			for _, f := range pass.Files {
				for _, d := range f.Decls {
					fd, ok := d.(*ast.FuncDecl)
					if !ok {
						continue
					}
					fn, ok := pass.TypesInfo.Defs[fd.Name].(*types.Func)
					if !ok {
						continue
					}
					pass.Reportf(fd.Name.Pos(), "%s", report(res, fn))
				}
			}
			return nil, nil
		},
	}
}

// reporter says what the result holds of a function.
type reporter func(provenpurity.Result, *types.Func) string

func describe(res provenpurity.Result, fn *types.Func) string {
	v, ok := res.VerdictOf(fn)
	if !ok {
		return fn.Name() + ": no verdict"
	}
	var parts []string
	for _, f := range v.Failures {
		part := string(f.Aspect)
		if f.Parameter != "" {
			part += "(" + f.Parameter + ")"
		}
		if !slices.Contains(parts, part) {
			parts = append(parts, part)
		}
	}
	verdict := "proven"
	if len(parts) > 0 {
		verdict = "fails " + strings.Join(parts, ", ")
	}
	if len(v.CodeRunningParameters) > 0 {
		verdict += fmt.Sprintf("; runs code through %s", strings.Join(v.CodeRunningParameters, ", "))
	}
	if len(v.SharedParameters) > 0 {
		verdict += fmt.Sprintf("; a string can share %s", strings.Join(v.SharedParameters, ", "))
	}
	return fn.Name() + ": " + verdict
}

// detail reports each failure with its cause and the chain of functions
// through which the function reaches it.
func detail(res provenpurity.Result, fn *types.Func) string {
	v, ok := res.VerdictOf(fn)
	if !ok {
		return fn.Name() + ": no verdict"
	}
	lines := make([]string, 0, len(v.Failures))
	for _, f := range v.Failures {
		line := string(f.Aspect)
		if f.Parameter != "" {
			line += "(" + f.Parameter + ")"
		}
		line += ": " + f.Cause
		if len(f.Via) > 0 {
			line += " via " + strings.Join(f.Via, " > ")
		}
		lines = append(lines, line)
	}
	return fn.Name() + ": " + strings.Join(lines, "; ")
}

// through reports the functions of the standard library with no catalog
// entry that the function's failures go through, each held
// one marked, and whether every failure
// goes through one of them (alone) or some go through none (among others).
func through(res provenpurity.Result, fn *types.Func) string {
	v, ok := res.VerdictOf(fn)
	if !ok {
		return fn.Name() + ": no verdict"
	}
	var names []string
	extent := "alone"
	for _, f := range v.Failures {
		if f.Uncataloged.None() {
			extent = "among others"
		}
		names = append(names, f.Uncataloged.Named...)
		for _, name := range f.Uncataloged.Held {
			names = append(names, name+" held")
		}
	}
	if len(names) == 0 {
		return fn.Name() + ": through nothing"
	}
	slices.Sort(names)
	names = slices.Compact(names)
	return fn.Name() + ": through " + strings.Join(names, ", ") + " " + extent
}

// The fixtures share one load, because each load type-checks and analyzes
// its own copy of the standard library's packages that they import.
func TestTheVerdictOnEachFunctionIsWhatItsFixtureWants(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		report   reporter
		packages []string
	}{
		{
			name:     "a pure function is proven",
			report:   describe,
			packages: []string{"example.com/basic"},
		},
		{
			name:     "a parameter is judged by what the code does with what it is bound to",
			report:   describe,
			packages: []string{"example.com/params"},
		},
		{
			name:     "a change through the address of a part of what a parameter is bound to is a change to it",
			report:   describe,
			packages: []string{"example.com/params/addresses"},
		},
		{
			name:     "what is stored through one name for storage is reached through every other",
			report:   describe,
			packages: []string{"example.com/params/shared"},
		},
		{
			name:     "a value's methods run on whatever is ever stored in it",
			report:   describe,
			packages: []string{"example.com/params/filled"},
		},
		{
			name:     "the methods of a value another function built run on what is stored in it under a name of any type",
			report:   describe,
			packages: []string{"example.com/params/refilled"},
		},
		{
			name:     "a method of a value the code builds changes what the call that runs it passes it",
			report:   describe,
			packages: []string{"example.com/owncode/ran"},
		},
		{
			name:     "sorting a map's keys keeps its order from the result only where equal keys can't be told apart",
			report:   describe,
			packages: []string{"example.com/mapsorted"},
		},
		{
			name:     "a copy that the standard library makes can be changed but not what its elements refer to",
			report:   describe,
			packages: []string{"example.com/cloned"},
		},
		{
			name:     "returning a copy of a package variable lets out only what its elements refer to",
			report:   describe,
			packages: []string{"example.com/cloned/variables"},
		},
		{
			name:     "a method that a constraint doesn't name is the function's own code on a value of the type parameter that the function made",
			report:   describe,
			packages: []string{"example.com/owncode/unnamed"},
		},
		{
			name:     "a function that passes code to one which runs code of what that gives answers for what it gives",
			report:   describe,
			packages: []string{"example.com/owncode/given"},
		},
		{
			name:     "a call links what it passes only in what its callee can change",
			report:   describe,
			packages: []string{"example.com/params/linked"},
		},
		{
			name:     "a call changes only what its argument refers to where its callee changes nothing that reaches",
			report:   describe,
			packages: []string{"example.com/params/shallow"},
		},
		{
			name:     "code that a function's caller supplied changes no argument, whichever function runs it",
			report:   describe,
			packages: []string{"example.com/params/through"},
		},
		{
			name:     "a function that changes what a function literal gives changes it for whoever passes the literal",
			report:   describe,
			packages: []string{"example.com/params/yielded"},
		},
		{
			name:     "what a return statement assigns to a named result is reached through it by code that runs after the return",
			report:   describe,
			packages: []string{"example.com/params/results"},
		},
		{
			name:     "a call of an interface's method runs code through the value however it names the method",
			report:   describe,
			packages: []string{"example.com/codes/promoted"},
		},
		{
			name:     "a call of an interface's method runs no other method of what it is called on",
			report:   describe,
			packages: []string{"example.com/codes/named"},
		},
		{
			name:     "a call of an interface's method runs the code that the value forwards it to",
			report:   describe,
			packages: []string{"example.com/codes/forwarded"},
		},
		{
			name:     "a call through an interface runs the methods of a struct filled after another function built it",
			report:   describe,
			packages: []string{"example.com/codes/filled"},
		},
		{
			name:     "a method bound to what a parameter holds is judged as code that calls it there",
			report:   describe,
			packages: []string{"example.com/params/bound"},
		},
		{
			name:     "reading a package variable reads global state only where code can change it",
			report:   describe,
			packages: []string{"example.com/globals"},
		},
		{
			name:     "a change through the package variable's address is a change to it",
			report:   describe,
			packages: []string{"example.com/globals/addresses"},
		},
		{
			name:     "reading a package variable reads global state where a function returns what it holds",
			report:   describe,
			packages: []string{"example.com/globals/returned", "example.com/globals/returned/user"},
		},
		{
			name:     "reading a package variable reads global state where what it holds is let out to code that can change it",
			report:   describe,
			packages: []string{"example.com/globals/letout", "example.com/globals/letout/other"},
		},
		{
			name:     "a function literal that initialization builds changes a package variable after initialization",
			report:   describe,
			packages: []string{"example.com/globals/later"},
		},
		{
			name:     "a failure that a package variable causes says why and how to declare a sentinel error instead or where to compare with it",
			report:   detail,
			packages: []string{"example.com/globals/causes"},
		},
		{
			name:     "a function fails what every function it calls or takes fails",
			report:   describe,
			packages: []string{"example.com/calls"},
		},
		{
			name:     "code a caller supplies is the caller's and code no one settles fails",
			report:   describe,
			packages: []string{"example.com/codes"},
		},
		{
			name:     "a method a declared type writes and a function the code names or writes are the function's own code wherever they go",
			report:   describe,
			packages: []string{"example.com/owncode", "example.com/owncode/built"},
		},
		{
			name:     "a constant put in an interface brings the methods of its type as any other value does",
			report:   describe,
			packages: []string{"example.com/owncode/constants"},
		},
		{
			name:     "a function that puts a value in an interface answers for the methods of its type and one that only makes it doesn't",
			report:   describe,
			packages: []string{"example.com/converted", "example.com/converted/lib"},
		},
		{
			name:     "a value in an interface leads to what its functions and methods take and return",
			report:   describe,
			packages: []string{"example.com/converted/reflected"},
		},
		{
			name:     "a failure reached through own code a value supplies names that code",
			report:   detail,
			packages: []string{"example.com/owncode/causes"},
		},
		{
			name:     "a cause names a type or a method in full",
			report:   detail,
			packages: []string{"example.com/named/causes"},
		},
		{
			name:     "an operation of the syntax changes only what its operand is not what that reaches",
			report:   describe,
			packages: []string{"example.com/referents"},
		},
		{
			name:     "a function with no Go body is foreign code",
			report:   describe,
			packages: []string{"example.com/foreign"},
		},
		{
			name:   "a function fails what filling a variable it names fails and nothing else that loading runs",
			report: describe,
			packages: []string{
				"example.com/loaded/variables",
				"example.com/loaded/user",
				"example.com/loaded/dirty",
				"example.com/loaded/registry",
				"example.com/loaded/clock",
				"example.com/loaded/clean",
			},
		},
		{
			name:     "a failure of filling a variable names the variable",
			report:   detail,
			packages: []string{"example.com/loaded/causes"},
		},
		{
			name:     "each failure names its cause and the chain that reaches it",
			report:   detail,
			packages: []string{"example.com/chains"},
		},
		{
			name:     "a failure reached through several chains names the shortest",
			report:   detail,
			packages: []string{"example.com/shortest"},
		},
		{
			name:   "a failure names every standard library function outside the catalog that it or a failure it stands for goes through",
			report: through,
			packages: []string{
				"example.com/uncataloged",
				"example.com/uncataloged/lib",
				"example.com/uncataloged/initialized",
				"example.com/uncataloged/several",
			},
		},
		{
			name:     "a failure tells a standard library function the code names from a method it reaches only through a value's type",
			report:   through,
			packages: []string{"example.com/uncataloged/held"},
		},
		{
			name:     "an operation is free of an ambient effect where its arguments meet the conditions its entry gives",
			report:   describe,
			packages: []string{"example.com/conditional"},
		},
		{
			name:     "fmt prints no address of an error where it prints the error by its error method",
			report:   describe,
			packages: []string{"example.com/printed"},
		},
		{
			name:     "fmt prints no address of a value that it prints by its contents or by the name of its type",
			report:   describe,
			packages: []string{"example.com/printed/contents"},
		},
		{
			name:     "an error is compared by identity with a sentinel that is a variable",
			report:   describe,
			packages: []string{"example.com/sentinels/exported", "example.com/sentinels/unexported"},
		},
		{
			name:     "an error is compared by its type and data with a value that holds no identity such as a constant sentinel",
			report:   describe,
			packages: []string{"example.com/sentinels/constants"},
		},
		{
			name:     "a comparison with a sentinel error of the standard library fails only for reading identity",
			report:   describe,
			packages: []string{"example.com/sentinels/standard"},
		},
		{
			name:     "an operation that finds a key in a map compares the keys the map holds by identity too",
			report:   describe,
			packages: []string{"example.com/mapkeys"},
		},
		{
			name:     "code on a value of a type parameter is judged by every type its constraint allows",
			report:   describe,
			packages: []string{"example.com/typesets"},
		},
		{
			name:     "code that makes a pointer from a number reaches memory that nothing passes it",
			report:   describe,
			packages: []string{"example.com/memory"},
		},
		{
			name:     "code that rereads storage as another type is proven only where the two lay out the same",
			report:   describe,
			packages: []string{"example.com/rereads"},
		},
		{
			name:     "a string that shares the bytes of a slice is proven only where nothing changes them after it is made",
			report:   describe,
			packages: []string{"example.com/rereads/views", "example.com/rereads/views/user"},
		},
		{
			name:     "a string or a slice made from where a slice's storage starts is proven only where it takes no more than the slice holds",
			report:   describe,
			packages: []string{"example.com/rereads/starts"},
		},
		{
			name:     "a function of a package the catalog is partial for is judged by its entry where it has one",
			report:   describe,
			packages: []string{"example.com/partial"},
		},
		{
			name:     "a function of a package the catalog is partial for is judged by its body where it has no entry",
			report:   through,
			packages: []string{"example.com/partial/bodies"},
		},
		{
			name:     "code run on a value runs only the methods that some code can call on it",
			report:   describe,
			packages: []string{"example.com/uncallable"},
		},
		{
			name:     "code run on a reflect.Value reaches no method that only reflect can call",
			report:   through,
			packages: []string{"example.com/uncallable/reflected"},
		},
		{
			name:     "naming a declaration a build constraint selects reads the build",
			report:   describe,
			packages: []string{"example.com/selected"},
		},
		// The fixture declares one function for each of linux and darwin, and one
		// for each of amd64 and arm64, so it builds only for those.
		{
			name:     "a file name ending in an operating system or an architecture selects its declarations",
			report:   detail,
			packages: []string{"example.com/selected/suffixed"},
		},
		{
			name:     "a declaration the build selects is one to every package that names it",
			report:   describe,
			packages: []string{"example.com/selected/user", "example.com/selected/lib"},
		},
		{
			name:     "global initialization code that names a declaration the build selects fails the functions that name what it fills",
			report:   describe,
			packages: []string{"example.com/selected/initialized"},
		},
	}
	reports := map[string]reporter{}
	var packages []string
	for _, tt := range tests {
		for _, pkg := range tt.packages {
			if _, ok := reports[pkg]; ok {
				t.Fatalf("%s is the fixture of two tests", pkg)
			}
			reports[pkg] = tt.report
			packages = append(packages, pkg)
		}
	}
	recorder := &errorRecorder{messages: nil}
	analysistest.Run(recorder, analysistest.TestData(), newProbe(t, reports), packages...)
	messages := map[string][]string{}
	for _, message := range recorder.messages {
		pkg := fixtureOf(message)
		if _, ok := reports[pkg]; !ok {
			t.Error(message)
			continue
		}
		messages[pkg] = append(messages[pkg], message)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for _, pkg := range tt.packages {
				for _, message := range messages[pkg] {
					t.Error(message)
				}
			}
		})
	}
}

// errorRecorder is the analysistest.Testing that keeps the errors reported to
// it, so that each can fail the subtest whose fixture it is about. It has
// only Errorf: it isn't a testing.TB, which a type outside package testing
// can be only by embedding one.
type errorRecorder struct {
	messages []string
}

// Errorf keeps the error.
func (r *errorRecorder) Errorf(format string, args ...any) {
	r.messages = append(r.messages, fmt.Sprintf(format, args...))
}

// fixtureOf returns the import path of the fixture that an error of
// analysistest's is about: the directory of the file it starts with, as in
// example.com/basic/basic.go:3:6. It is empty for an error about no file.
func fixtureOf(message string) string {
	file, _, ok := strings.Cut(message, ".go:")
	if !ok {
		return ""
	}
	return path.Dir(file)
}

func TestTheCauseThatStandsForAFailureIsTheSameInEveryRun(t *testing.T) {
	t.Parallel()
	reports := map[string]reporter{"example.com/stable": detail}
	for range 3 {
		analysistest.Run(t, analysistest.TestData(), newProbe(t, reports), "example.com/stable")
	}
}

// The fixture is a module of its own, so that the package it imports
// belongs to a dependency: a module at a version.
func TestADeclarationADependencySelectsByBuildIsNoAmbientRead(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(analysistest.TestData(), "versioned")
	reports := map[string]reporter{"example.com/project": describe}
	analysistest.Run(t, dir, newProbe(t, reports), "example.com/project")
}

func TestTheVerdictOnACatalogedOperationComesFromItsEntry(t *testing.T) {
	t.Parallel()
	provenpurityAnalyzer, err := provenpurity.NewAnalyzer()
	if err != nil {
		t.Fatal(err)
	}
	probe := &analysis.Analyzer{
		Name:             "vettedprobe",
		Doc:              "reports the verdicts on the functions the package takes as values",
		Requires:         []*analysis.Analyzer{provenpurityAnalyzer},
		URL:              "",
		Flags:            *flag.NewFlagSet("vettedprobe", flag.ContinueOnError),
		RunDespiteErrors: false,
		ResultType:       nil,
		FactTypes:        nil,
		Run: func(pass *analysis.Pass) (any, error) {
			res, ok := pass.ResultOf[provenpurityAnalyzer].(provenpurity.Result)
			if !ok {
				return nil, errors.New("no provenpurity result")
			}
			for id, obj := range pass.TypesInfo.Uses {
				if fn, ok := obj.(*types.Func); ok {
					pass.Reportf(id.Pos(), "%s", describe(res, fn))
				}
			}
			return nil, nil
		},
	}
	analysistest.Run(t, analysistest.TestData(), probe, "example.com/vetted")
}
