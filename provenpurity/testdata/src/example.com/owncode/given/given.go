// Package given runs code of what a func value or a method that its caller
// supplied gives back. That code is the caller's, so the function that
// passes the func value answers for it.
package given

import (
	"errors"
	"fmt"
)

type T struct{ n int }

type Setter interface{ Set(t *T) }

type Maker interface{ Make() any }

type Plain struct{ k int }

func (p Plain) Set(t *T) { t.n = p.k } // want `Set: fails argument-changing\(t\)`

// Calm changes nothing.
type Calm struct{ k int }

func (Calm) Set(t *T) {} // want `Set: proven`

func show(v any, t *T) { v.(Setter).Set(t) } // want `show: proven; runs code through v`

// What runs the code of what it is given.

func run(f func() any, t *T) { f().(Setter).Set(t) } // want `run: proven; runs code through f`

func runCopied(f func() any, t *T) { g := f; v := g(); v.(Setter).Set(t) } // want `runCopied: proven; runs code through f`

func runSecond(f func() (int, any), t *T) { _, v := f(); v.(Setter).Set(t) } // want `runSecond: proven; runs code through f`

func runTwice(f func() func() any, t *T) { f()().(Setter).Set(t) } // want `runTwice: proven; runs code through f`

func runMethod(m Maker, t *T) { m.Make().(Setter).Set(t) } // want `runMethod: proven; runs code through m`

func runThrough(f func() any, t *T) { run(f, t) } // want `runThrough: proven; runs code through f`

func runShown(f func() any, t *T) { show(f(), t) } // want `runShown: proven; runs code through f`

func runGeneric[S any](f func() S, t *T) { any(f()).(Setter).Set(t) } // want `runGeneric: proven; runs code through f`

func runFunc(f func() func(*T), t *T) { f()(t) } // want `runFunc: proven; runs code through f`

func runField(h Holder, t *T) { h.F().(Setter).Set(t) } // want `runField: proven; runs code through h`

type Holder struct{ F func() any }

// What only hands on what it is given.

func keep(f func() any, t *T) (any, int) { return f(), t.n } // want `keep: proven; runs code through f`

func keepGeneric[S any](f func() S, t *T) (S, int) { return f(), t.n } // want `keepGeneric: proven; runs code through f`

// The code passed gives a Plain, which changes what it is passed.

func makePlain() any { return Plain{1} } // want `makePlain: proven`

func makeThrough() any { return makePlain() } // want `makeThrough: proven`

func makeNamed() (v any) { v = Plain{1}; return } // want `makeNamed: proven`

func makeSecond() (int, any) { return 1, Plain{1} } // want `makeSecond: proven`

func makeMaker() func() any { return makePlain } // want `makeMaker: proven`

func makeConcrete() Plain { return Plain{1} } // want `makeConcrete: proven`

func makeFunc() func(*T) { return func(t *T) { t.n = 1 } } // want `makeFunc: proven`

type PlainMaker struct{ k int }

func (PlainMaker) Make() any { return Plain{1} } // want `Make: proven`

func Declared(t *T) { run(makePlain, t) } // want `Declared: fails argument-changing\(t\), identity-reading\(t\)`

func Through(t *T) { run(makeThrough, t) } // want `Through: fails argument-changing\(t\), identity-reading\(t\)`

func Named(t *T) { run(makeNamed, t) } // want `Named: fails argument-changing\(t\), identity-reading\(t\)`

func Literal(t *T) { run(func() any { return Plain{1} }, t) } // want `Literal: fails argument-changing\(t\)`

func LiteralCalls(t *T) { run(func() any { return makePlain() }, t) } // want `LiteralCalls: fails argument-changing\(t\), identity-reading\(t\)`

func Copied(t *T) { runCopied(makePlain, t) } // want `Copied: fails argument-changing\(t\), identity-reading\(t\)`

func Second(t *T) { runSecond(makeSecond, t) } // want `Second: fails argument-changing\(t\), identity-reading\(t\)`

func Twice(t *T) { runTwice(makeMaker, t) } // want `Twice: fails argument-changing\(t\), identity-reading\(t\)`

func TwiceLiteral(t *T) { runTwice(func() func() any { return func() any { return Plain{1} } }, t) } // want `TwiceLiteral: fails argument-changing\(t\)`

func Method(t *T) { runMethod(PlainMaker{1}, t) } // want `Method: fails argument-changing\(t\), identity-reading\(t\)`

func MethodValue(t *T) { run(PlainMaker{1}.Make, t) } // want `MethodValue: fails argument-changing\(t\), identity-reading\(t\)`

func MethodOfParameter(m PlainMaker, t *T) { runMethod(m, t) } // want `MethodOfParameter: fails argument-changing\(t\), identity-reading\(t\)`

func PassedOn(t *T) { runThrough(makePlain, t) } // want `PassedOn: fails argument-changing\(t\), identity-reading\(t\)`

func Shown(t *T) { runShown(makePlain, t) } // want `Shown: fails argument-changing\(t\), identity-reading\(t\)`

func Generic(t *T) { runGeneric(makeConcrete, t) } // want `Generic: fails argument-changing\(t\)`

func GenericLiteral(t *T) { runGeneric(func() Plain { return Plain{1} }, t) } // want `GenericLiteral: fails argument-changing\(t\)`

func GenericAny(t *T) { runGeneric(makePlain, t) } // want `GenericAny: fails argument-changing\(t\), identity-reading\(t\)`

func Func(t *T) { runFunc(makeFunc, t) } // want `Func: fails argument-changing\(t\), identity-reading\(t\)`

func FuncLiteral(t *T) { runFunc(func() func(*T) { return func(u *T) { u.n = 1 } }, t) } // want `FuncLiteral: fails argument-changing\(t\)`

func Field(t *T) { runField(Holder{makePlain}, t) } // want `Field: fails argument-changing\(t\), identity-reading\(t\)`

func Value(t *T) { f := run; f(makePlain, t) } // want `Value: fails argument-changing\(t\), identity-reading\(t\)`

// A method that gives what the value holds gives what that one does.

type Wrapped struct{ m Maker }

func (w Wrapped) Make() any { return w.m.Make() } // want `Make: proven; runs code through this`

func Wraps(t *T) { runMethod(Wrapped{PlainMaker{1}}, t) } // want `Wraps: fails argument-changing\(t\), identity-reading\(t\)`

func WrapsParameter(m Maker, t *T) { runMethod(Wrapped{m}, t) } // want `WrapsParameter: proven; runs code through m`

// What the code passed gives can store what it is passed.

type Kept struct{ p *T }

type Storer interface{ Store(k *Kept, t *T) }

type Storing struct{ k int }

func (Storing) Store(k *Kept, t *T) { k.p = t } // want `Store: fails argument-changing\(k\)`

func makeStoring() any { return Storing{1} } // want `makeStoring: proven`

func runStorer(f func() any, k *Kept, t *T) { f().(Storer).Store(k, t) } // want `runStorer: proven; runs code through f`

func Stores(t *T) { k := &Kept{}; runStorer(makeStoring, k, t); k.p.n = 1 } // want `Stores: fails argument-changing\(t\), identity-reading\(t\)`

// The caller supplied the code, or what it gives.

func Parameter(f func() any, t *T) { run(f, t) } // want `Parameter: proven; runs code through f`

func ParameterInLiteral(f func() any, t *T) { run(func() any { return f() }, t) } // want `ParameterInLiteral: proven; runs code through f`

func ParameterGiven(v any, t *T) { run(func() any { return v }, t) } // want `ParameterGiven: proven; runs code through v`

// What the code passed gives does nothing to what it is passed.

func makeCalm() any { return Calm{1} } // want `makeCalm: proven`

func CalmDeclared(t *T) { run(makeCalm, t) } // want `CalmDeclared: proven`

func CalmLiteral(t *T) { run(func() any { return Calm{1} }, t) } // want `CalmLiteral: proven`

func CalmGeneric(t *T) { runGeneric(func() Calm { return Calm{1} }, t) } // want `CalmGeneric: proven`

// Nothing runs the code of what the code passed gives.

func Keeps(t *T) (any, int) { return keep(makePlain, t) } // want `Keeps: proven`

func KeepsGeneric(t *T) (Plain, int) { return keepGeneric(makeConcrete, t) } // want `KeepsGeneric: proven`

// An error that errors.New or fmt.Errorf builds does nothing to anything.

type Config struct{ n int }

func parse(text string) (Config, error) { // want `parse: proven`
	if text == "" {
		return Config{}, errors.New("empty")
	}
	return Config{1}, nil
}

func parseWrapped(text string) (Config, error) { // want `parseWrapped: proven`
	config, err := parse(text)
	if err != nil {
		return Config{}, fmt.Errorf("parsing: %w", err)
	}
	return config, nil
}

type setError struct{ k int }

func (setError) Error() string { return "set" } // want `Error: proven`

func (e setError) Set(t *T) { t.n = e.k } // want `Set: fails argument-changing\(t\)`

func parseBadly(text string) (Config, error) { return Config{}, setError{1} } // want `parseBadly: proven`

func runError(f func(string) (Config, error), t *T) { _, err := f(""); show(err, t) } // want `runError: proven; runs code through f`

func Parses(t *T) { runError(parse, t) } // want `Parses: proven`

func ParsesWrapped(t *T) { runError(parseWrapped, t) } // want `ParsesWrapped: proven`

func ParsesBadly(t *T) { runError(parseBadly, t) } // want `ParsesBadly: fails argument-changing\(t\), identity-reading\(t\)`

// fmt runs no code of what the methods of a value give.

type chain struct{ inner error }

func (chain) Error() string { return "chain" } // want `Error: proven`

func (c chain) Unwrap() error { return setError{1} } // want `Unwrap: proven`

func Prints(t *T) (int, error) { return t.n, fmt.Errorf("%v: %w", t.n, chain{nil}) } // want `Prints: proven`

// A variable takes only the results that Go lets the code assign it.

func several() (Plain, error) { return Plain{1}, nil } // want `several: proven`

func TakesFirst(t *T) { v, _ := several(); show(v, t) } // want `TakesFirst: fails argument-changing\(t\)`

func TakesSecond(t *T) { _, err := several(); show(err, t) } // want `TakesSecond: fails argument-changing\(t\), identity-reading\(t\)`
