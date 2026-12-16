// Package uncallable states which methods, of the types that a value
// reaches, code run on the value is charged with. An unexported one counts
// only where its package calls one of that name through an interface or a
// type parameter. One of a type of an internal package of the standard
// library, which the value holds only in an unexported field, counts not
// where code runs on the value but where code takes the held value out and
// converts it to an interface or a type parameter.
package uncallable

import (
	"stdlike/closed"
	"stdlike/hidden"
	"stdlike/opened/argued"
	"stdlike/opened/assigned"
	"stdlike/opened/called"
	"stdlike/opened/cased"
	"stdlike/opened/converted"
	"stdlike/opened/dug"
	"stdlike/opened/exported"
	"stdlike/opened/instanced"
	"stdlike/opened/passed"
	"stdlike/opened/typed"
	"stdlike/opened/wrapped"
)

type goer interface{ Go() }

func runs(x any) { // want `runs: proven; runs code through x`
	if g, ok := x.(goer); ok {
		g.Go()
	}
}

func Closed(b *closed.Box) { runs(b) } // want `Closed: proven`

func Converted(b converted.Box) { runs(b) } // want `Converted: fails argument-changing\(b\)`

func Assigned(b assigned.Box) { runs(b) } // want `Assigned: fails argument-changing\(b\)`

func Wrapped(b wrapped.Box) { runs(b) } // want `Wrapped: fails argument-changing\(b\)`

func Typed(b typed.Box) { runs(b) } // want `Typed: fails argument-changing\(b\)`

func Cased(b cased.Box) { runs(b) } // want `Cased: fails argument-changing\(b\)`

func Instanced(b instanced.Box) { runs(b) } // want `Instanced: fails argument-changing\(b\)`

// Exported gives what it holds to code that could convert it, and runs does
// not.
func Exported(b exported.Box) { runs(b) } // want `Exported: proven`

func ExportedConverted(b exported.Box) { runs(b.Inner()) } // want `ExportedConverted: fails argument-changing\(b\)`

func ExportedKept(b exported.Box) any { return b.Inner() } // want `ExportedKept: fails argument-changing\(b\)`

func ExportedTaken(b exported.Box) { exported.Take(b) } // want `ExportedTaken: fails argument-changing\(b\)`

type filler interface{ Fill(at any) }

type inner interface{ Inner() any }

func fills(x any, at any) { // want `fills: .*runs code through .*x`
	if b, ok := x.(inner); ok {
		if f, ok := b.Inner().(filler); ok {
			f.Fill(at)
		}
	}
}

// Argued has the held value's method change another argument of the call.
func Argued(b argued.Box, at *int) { fills(b, at) } // want `Argued: fails .*argument-changing\(at\)`

func Passed(b passed.Box) { runs(b) } // want `Passed: fails argument-changing\(b\)`

func Called(b called.Box) { runs(b) } // want `Called: fails .*argument-changing\(b\)`

func Dug(b dug.Box) { runs(b) } // want `Dug: fails argument-changing\(b\)`

func Turned(w *hidden.Wheel) { hidden.Turn(w) } // want `Turned: fails argument-changing\(w\)`

// TurnedThrough hands the wheel to the package that calls the method
// through code of another.
func TurnedThrough(w *hidden.Wheel) { forward(w) } // want `TurnedThrough: fails argument-changing\(w\)`

func forward(x any) { hidden.Turn(x) } // want `forward: proven; runs code through x`

func Spun(a *hidden.Axle) { hidden.SpinAny(a) } // want `Spun: fails argument-changing\(a\)`

func Wound(c *hidden.Crank) { hidden.Wind(c) } // want `Wound: fails argument-changing\(c\)`

func Rested(i *hidden.Idle) bool { return hidden.IsRester(i) } // want `Rested: proven`

func RestedRun(i *hidden.Idle) { runs(i) } // want `RestedRun: proven`

// own has an unexported method that this package's code can call.
type own struct{ n int }

func (o *own) change() { o.n++ } // want `change: fails argument-changing\(this\)`

func Own(o *own) { runs(o) } // want `Own: fails argument-changing\(o\)`
