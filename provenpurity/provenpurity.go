// Package provenpurity judges, from the code, whether each Go function is
// proven-purity-preserving, as code-rulebook's vocabulary defines the term,
// and when it isn't, names each item of the definition it fails and what
// fails it. It reports nothing itself.
//
// A function is proven-purity-preserving exactly when all of these hold:
//
//  1. it is proven-mutable-ambient-read-free: no code it can reach reads an
//     ambient effect, and no package-level variable that code reads, outside
//     the standard library, is one that global initialization code fills by
//     an ambient operation or by foreign code;
//  2. it is proven-ambient-write-free: no code it can reach writes one;
//  3. each of its parameters, its receiver among them, is
//     (a) proven-argument-preserving: no code it can reach changes what the
//     parameter is bound to; and
//     (b) proven-identity-ignoring: no code it can reach compares what the
//     parameter is bound to by identity;
//  4. it is within-run-platform-variance-free: no code it can reach holds an
//     operation whose result the platform can change between two evaluations
//     in one run, such as a floating-point multiply and add the compiler
//     fuses at one call-site and not at another;
//  5. it is foreign-code-free: no code it can reach is written in another
//     language, such as a function with no Go body.
//
// The code a function can reach is its body, every function literal in it
// whether or not a call runs it, every function it calls or takes as a
// value, and every method that a value it puts in an interface lets code run
// that doesn't name the method's type: those of each type that the value is,
// holds or leads to. Where a generic function puts a value of a type
// parameter in one, whoever gives the type argument answers for that. A call
// to an operation that code-rulebook's Go operation-catalog records, such as
// time.Now or a map write, is judged by that entry, not by its body. A
// call-site the code doesn't settle is judged as if it could do anything,
// unless what it calls can only be code a caller supplied: a function value
// or an interface value the function was passed. Such code is the caller's,
// and the function is judged as running none of it.
//
// Only code reached through a parameter, field or element declared as an
// interface, a func or a type parameter is a caller's. A method of a type
// the code declares a value as is the function's own wherever the value
// goes: a value of a concrete type, a parameter or a copy of one among
// them, that reaches a call-site that runs code on it runs every method of
// its type and of the types it holds, or, where the call-site calls an
// interface's method, those of that name. It leaves out an unexported method
// of another package whose code calls none of that name through an interface
// or a type parameter, since no other code can, and the methods of a type of
// an internal package of the standard library that the value holds only in an
// unexported field: those are charged to the function that takes the held
// value out and converts it to an interface or a type parameter, which code
// must do to call one without naming it. A declared function, a method value
// or expression, or a function literal that reaches such a call-site can
// be run with any of its operands. A method value is judged as a function
// literal that calls the method on what it is bound to. A value the code
// builds carries its type's methods, charged for what they do on it as
// their receiver, and for nothing else they reach; code that runs one is charged with what the method does to
// the operands it runs it with. A method of the type that a type parameter
// stands for is the caller's only where the constraint names it or a
// parameter of the function gives the value: run on a value that the function
// made, such as a zero value, it is code the check can't settle.
//
// What runs while a package loads is the package's, not its functions'. A
// function answers for the package-level variables its code names: it fails
// what the global initialization code that fills one fails. The
// code that fills a variable is every initializer and init function that
// names it, or that names another variable such code names, directly or in
// a function of the package that it reaches. A function that names no such
// variable is judged as if loading did nothing, so a proven function says
// nothing of what loading its package does. The variables of the standard
// library are judged by code-rulebook's list of those that code can change.
//
// Reading a package-level variable outside the standard library reads
// global-state where code can change what it holds: where it is exported,
// where a function of its package assigns or changes it, or where code of its
// package lets out what it holds, where that refers to other storage, to
// code that can then change it: returns it, throws it, sends it, stores it
// anywhere but in a local variable, or passes it to code that can keep or
// change it. Variables that global initialization code can make hold one
// value are changed, and let out, together. So a function that changes what
// another returned, where a variable holds that, fails as the one that
// returned it does, by AspectMutableAmbientRead, and not by
// AspectAmbientWrite.
//
// An entry can give conditions on a call's arguments under which the
// operation makes no access by one of its ambient effects. A call fails on
// that effect unless the arguments' types show that it meets every one:
// that no argument can be a nil interface value (not-null), as panic needs
// to read no runtime setting; that none can reach a pointer, slice, map,
// channel or function (holds-no-identity); that no type among them has a
// method (supplies-no-code); and that each is an error, which prints by its
// Error method, or holds only strings, numbers, booleans and slices of them,
// with no method that fmt runs, as fmt's printing functions need to print no
// address (prints-no-identity). Where a format is given, an error prints so
// only under some verbs, such as %v and, in fmt.Errorf, %w, and a slice
// under every verb but %p, while under %T any value does, since only its
// type's name is printed (formats-no-identity). An entry gives conditions of the same kinds under
// which the operation reads no identity of a parameter: errors.Is reads none
// of its err where its target's type is one whose values hold none, as a
// constant sentinel's is.
//
// The catalog is complete for some packages of the standard library and
// partial for others. A function of a complete package is judged by its
// entry alone, and one of a partial package by its entry where it has one
// and by its body otherwise, as every function of a package the catalog
// doesn't list is. A failure that code outside the standard library reaches
// through a function judged by its body names that function, since a
// vetted entry for it would replace the reading; a failure that stands for
// several names each such function that any of them goes through.
//
// A name reads an ambient effect, the build's choice, where it denotes a
// declaration of the project's own that the build selects: one in a file
// with a build constraint, which is a //go:build or // +build line or a
// file name ending in an operating system or an architecture, or a
// constant, variable or type declared from one. Another build of the same
// source can hold another declaration of that name. The project's own is
// every package in a module with no version; what a dependency selects by
// build is a platform-variance, and fails nothing. The driver must give
// each package's module, as go vet does and go/packages does when asked
// for NeedModule: a package it gives none counts as the project's own.
//
// Go's code takes it that a string's bytes never change, so a string that
// shares the bytes of a slice, as a slice's storage reread as a string gives,
// is one only while nothing changes them. A function that makes one of bytes
// it built fails, as code the check can't settle, unless the check shows that
// every change to them comes first, and that no other code can reach them.
// Where the bytes are a parameter's, the caller can change them later, so the
// verdict names the parameter, and a caller answers for what it passes there
// as for a string it made itself. Such a function fails where code reaches it
// other than by a call that names it, since nothing there says whose bytes the
// string shares.
//
// The check is sound and not complete: every function it finds proven is
// purity-preserving, given the assumptions the vocabulary names (the catalog
// is right, the standard library is unchanged, the code read is the code
// run, calls are well-typed and race-free, no method that fmt runs panics
// with a value that prints an address), and some purity-preserving functions
// fail it. It reads one build, so it shows nothing of the code a
// dependency declares for another build, or of global initialization code
// in a file another build selects.
//
// The analyzer exports a fact on each function it reads, and on each
// declaration the build selects, so that the analyzers that require it can ask about any
// function through [Result].
package provenpurity

import (
	"errors"
	"flag"
	"go/types"
	"reflect"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// Aspect is one item of proven-purity-preserving that a function fails.
type Aspect string

const (
	// AspectMutableAmbientRead is item (1): code the function can reach reads
	// an ambient effect, or reads a package-level variable that an ambient
	// operation or foreign code fills while its package loads.
	AspectMutableAmbientRead Aspect = "mutable-ambient-read"
	// AspectAmbientWrite is item (2): code the function can reach writes an
	// ambient effect.
	AspectAmbientWrite Aspect = "ambient-write"
	// AspectArgumentChanging is item (3)(a): code the function can reach
	// can change what a parameter is bound to.
	AspectArgumentChanging Aspect = "argument-changing"
	// AspectIdentityReading is item (3)(b): code the function can reach can
	// compare what a parameter is bound to by identity.
	AspectIdentityReading Aspect = "identity-reading"
	// AspectWithinRunPlatformVariance is item (4): code the function can
	// reach holds an operation whose result can differ within one run.
	AspectWithinRunPlatformVariance Aspect = "within-run-platform-variance"
	// AspectForeignCode is item (5): code the function can reach isn't Go.
	AspectForeignCode Aspect = "foreign-code"
)

// Failure is one reason a function fails an aspect.
type Failure struct {
	// Aspect is the item the function fails.
	Aspect Aspect
	// Parameter names the parameter that fails, for the argument-changing
	// and identity-reading aspects: "this" for the receiver, and the
	// parameter's name otherwise. It is empty for the other aspects.
	Parameter string
	// Cause says what fails it: the operation, the effect and, for a call
	// the code doesn't settle, why.
	Cause string
	// Position is where in the function's own code the failure starts: the
	// operation, or the call, the value taken or the value built that
	// reaches it.
	Position string
	// Via lists the functions, outermost first, through which the code at
	// Position reaches the operation that fails; empty when the operation
	// is the function's own.
	Via []string
	// Uncataloged names each function of the standard library
	// with no entry in the operation-catalog through which code outside the
	// standard library reaches the failure, or a failure it stands for, as
	// net/netip.ParseAddr: the check read that function's body, which an
	// entry for it would replace. A failure through a function the code
	// reaches stands for every failure of its aspect and parameter through
	// that function, apart from that function's own: for those that go
	// through a function named here, or for those that go through none,
	// never for both. It names none for a failure that goes through none.
	Uncataloged Uncataloged
}

// Verdict is what the analyzer finds of one function.
type Verdict struct {
	// Failures lists every failure it finds: the function's own
	// operations each, and for each aspect and parameter through each
	// function it reaches, one for the failures that go through a function
	// of the standard library with no catalog entry and one for those that
	// don't. The function is proven-purity-preserving exactly when there
	// are none.
	Failures []Failure
	// CodeRunningParameters names the parameters through which the
	// function can run code its caller supplies, by calling a function
	// value or an interface method on what the parameter is bound to, or by
	// passing it to a parameter that does: the parameters that aren't
	// proven-code-ignoring. A caller that passes a value its own code
	// doesn't settle to one of these can't be proven.
	CodeRunningParameters []string
	// ResultRunningParameters names those of the code-running parameters
	// where the function can also run code of what that code gives back, as
	// f().(Setter).Set(t) does. A caller that passes code to one answers for
	// the methods of what that code gives.
	ResultRunningParameters []string
	// ShallowChangedParameters names those of the argument-changing
	// parameters where the function changes only the storage that the
	// argument itself refers to: the elements of a slice, the fields of what a
	// pointer points to, the entries of a map, never what those refer to in
	// turn. A caller that passes a copy of a slice of pointers to one, as
	// slices.SortFunc is, changes none of what the original reaches.
	ShallowChangedParameters []string
	// ArgumentFilledParameters names those of the shallow-changed parameters
	// where every value that the function puts in the argument's storage
	// that can carry code is one that its arguments hold: never one that it
	// builds, or finds anywhere else. Sorting or reversing a slice only moves
	// what the slice already holds. A caller that passes a copy of a slice of
	// interfaces to one, as slices.SortFunc is, can find in the copy only code
	// that it passed, so running that code later runs nothing new.
	ArgumentFilledParameters []string
	// Gives is whether what the function gives can carry code, other than
	// what it was passed, that can do something to what that code is passed
	// in turn: change it, keep it, read its identity or run its code. For an
	// operation the catalog records, whose entry doesn't say, this is what
	// its body shows, as ResultRunningParameters is.
	Gives GivenCode
	// ConvertedTypeParameters names the type parameters, the receiver's
	// among them, whose values the function can put in an interface, where
	// code that doesn't name their type can run its methods, and every one
	// of an operation the catalog records. Whoever gives a type argument for
	// one answers for what the methods of that type reach.
	ConvertedTypeParameters []string
	// SharedParameters names the parameters whose bytes a string that the
	// function makes can share, as one that rereads a slice's storage as a
	// string does, so that a change to those bytes changes the string. The
	// function keeps them as they are once it has made the string, unless it
	// fails, and a caller that can change them after the call fails.
	SharedParameters []string
}

// Proven reports whether the function is proven-purity-preserving.
func (v Verdict) Proven() bool {
	return len(v.Failures) == 0
}

// Aspects lists the aspects the function fails, each once, in the order of
// the definition's items.
func (v Verdict) Aspects() []Aspect {
	var aspects []Aspect
	for _, a := range allAspects() {
		if slices.ContainsFunc(v.Failures, func(f Failure) bool { return f.Aspect == a }) {
			aspects = append(aspects, a)
		}
	}
	return aspects
}

// allAspects lists the aspects in the order of the definition's items.
func allAspects() []Aspect {
	return []Aspect{
		AspectMutableAmbientRead, AspectAmbientWrite, AspectArgumentChanging,
		AspectIdentityReading, AspectWithinRunPlatformVariance, AspectForeignCode,
	}
}

// Result is what the analyzer gives the analyzers that require it.
type Result struct {
	lookup func(fn *types.Func) (Verdict, bool)
}

// VerdictOf returns the verdict on fn: a function the package being
// analyzed declares, one another package declares that the analyzer read,
// or an operation the catalog records. It reports false for a function it
// has no verdict on, such as one with no Go body, which fails item (5) at
// every call.
func (r Result) VerdictOf(fn *types.Func) (Verdict, bool) {
	v, ok := r.lookup(fn)
	if !ok {
		return Verdict{Failures: nil, CodeRunningParameters: nil, ResultRunningParameters: nil, ShallowChangedParameters: nil, ArgumentFilledParameters: nil, Gives: GivesNoActingCode, ConvertedTypeParameters: nil, SharedParameters: nil}, false
	}
	return v, true
}

// functionFact records the verdict on one function.
type functionFact struct {
	Verdict Verdict
}

// AFact marks functionFact as a fact.
func (*functionFact) AFact() {}

// NewAnalyzer returns the analyzer. Its result is a [Result]. It fails when
// code-rulebook's Go operation-catalog can't be read, or records an effect
// of the syntax that the analyzer doesn't model.
func NewAnalyzer() (*analysis.Analyzer, error) {
	catalog, err := loadCatalog()
	if err != nil {
		return nil, err
	}
	return &analysis.Analyzer{
		Name:             "provenpurity",
		Doc:              "judges whether each function is proven-purity-preserving and names the items it fails; reports nothing",
		Requires:         nil,
		URL:              "",
		Flags:            *flag.NewFlagSet("provenpurity", flag.ContinueOnError),
		RunDespiteErrors: false,
		ResultType:       reflect.TypeFor[Result](),
		FactTypes: []analysis.Fact{
			&functionFact{Verdict: Verdict{Failures: nil, CodeRunningParameters: nil, ResultRunningParameters: nil, ShallowChangedParameters: nil, ArgumentFilledParameters: nil, Gives: GivesNoActingCode, ConvertedTypeParameters: nil, SharedParameters: nil}},
			&selectedFact{},
			&dynamicFact{Names: nil},
			&quietFact{},
		},
		Run: func(pass *analysis.Pass) (any, error) {
			if pass.TypesInfo == nil {
				return nil, errors.New("provenpurity: no type information")
			}
			res, err := runPackage(pass, catalog)
			if err != nil {
				return nil, err
			}
			return res, nil
		},
	}, nil
}

// GivenCode is whether what a function gives can carry code that acts, as
// Verdict.Gives says.
type GivenCode int

const (
	// GivesNoActingCode is that what the function gives carries no code,
	// other than what it was passed, that can do something to what that code
	// is passed.
	GivesNoActingCode GivenCode = iota
	// GivesActingCode is that what it gives can carry such code.
	GivesActingCode
)
