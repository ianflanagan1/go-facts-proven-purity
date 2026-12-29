// Package unnamed runs methods of the type that a type parameter stands for
// and that its constraint doesn't name. On a value that the function made,
// they are its own code, which it can't know; on one that its caller passed,
// they are the caller's.
package unnamed

import "fmt"

type T struct{ n int }

type Setter interface{ Set(t *T) }

type Other interface{ Other(t *T) }

func applyOther(s any, t *T) { s.(Other).Other(t) } // want `applyOther: proven; runs code through s`

type Plain struct{ k int }

func (p Plain) Set(t *T) { t.n = p.k } // want `Set: fails argument-changing\(t\)`

func (p Plain) Other(t *T) { t.n = p.k } // want `Other: fails argument-changing\(t\)`

// Calm changes nothing.
type Calm struct{}

func (Calm) Set(t *T) {} // want `Set: proven`

// The function made the value.

func Zero[S any](t *T) { var s S; any(s).(Setter).Set(t) } // want `Zero: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

func CallsZero(t *T) { Zero[Plain](t) } // want `CallsZero: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

func OtherThanNamed[S Setter](t *T) { var s S; any(s).(Other).Other(t) } // want `OtherThanNamed: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

func Passes[S any](t *T) { var s S; applyOther(s, t) } // want `Passes: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

func New[S any](t *T) { any(*new(S)).(Setter).Set(t) } // want `New: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

func Pointer[S any](t *T) { any(new(S)).(Setter).Set(t) } // want `Pointer: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

func Made[S any](t *T) { any(make([]S, 1)[0]).(Setter).Set(t) } // want `Made: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

func Closed[S any](t *T) { c := make(chan S); close(c); any(<-c).(Setter).Set(t) } // want `Closed: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

func Key[K comparable](t *T) { // want `Key: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`
	for k := range map[K]int{*new(K): 1} {
		any(k).(Setter).Set(t)
	}
}

func Asserted[S any](x any, t *T) { s, _ := x.(S); any(s).(Setter).Set(t) } // want `Asserted: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance; runs code through x`

func Switched[S any](t *T) { // want `Switched: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`
	var s S
	switch x := any(s).(type) {
	case Setter:
		x.Set(t)
	}
}

func Named[S any](t *T) (s S) { any(s).(Setter).Set(t); return s } // want `Named: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

func Value[S any](t *T) { var s S; set := any(s).(Setter).Set; set(t) } // want `Value: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

func Literal[S any](t *T) { // want `Literal: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`
	set := func(s S) { any(s).(Setter).Set(t) }
	var s S
	set(s)
}

func Anonymous[S any](t *T) { var b struct{ v S }; any(b.v).(Setter).Set(t) } // want `Anonymous: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

// The caller passed the value, so it answers for its methods.

func Passed[S any](s S, t *T) { any(s).(Setter).Set(t) } // want `Passed: proven; runs code through s`

func PassedElement[S any](ss []S, t *T) { any(ss[0]).(Setter).Set(t) } // want `PassedElement: proven; runs code through ss`

func PassedSlice[L ~[]E, E any](l L, t *T) { any(l[0]).(Setter).Set(t) } // want `PassedSlice: proven; runs code through l`

func PassedFunc[S any](f func() S, t *T) { any(f()).(Setter).Set(t) } // want `PassedFunc: proven; runs code through f`

func CallsPassed(t *T) { Passed(Plain{1}, t) } // want `CallsPassed: fails argument-changing\(t\)`

func CallsPassedCalm(t *T) { Passed(Calm{}, t) } // want `CallsPassedCalm: proven`

func PassesZero[S any](t *T) { var s S; Passed(s, t) } // want `PassesZero: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

// A missing key gives a zero value, of a type that only the call's type
// argument shows where the map is nil.

func Index[S any](m map[string]S, t *T) { any(m["x"]).(Setter).Set(t) } // want `Index: proven; runs code through m`

func IndexOfNil(t *T) { Index[Plain](nil, t) } // want `IndexOfNil: fails argument-changing\(t\)`

func IndexOfNilCalm(t *T) { Index[Calm](nil, t) } // want `IndexOfNilCalm: proven`

// The constraint names the method, or allows no type that has one.

func Bound[S Setter](t *T) { var s S; Setter(s).Set(t) } // want `Bound: proven`

func PointerBound[S any, P interface { // want `PointerBound: proven`
	*S
	Setter
}](t *T) {
	var s S
	P(&s).Set(t)
	any(&s).(Setter).Set(t)
}

func CallsPointerBound(t *T) { PointerBound[Plain](t) } // want `CallsPointerBound: fails argument-changing\(t\)`

type pointerTo[S any] interface{ *S }

func NestedPointerBound[S any, P interface { // want `NestedPointerBound: proven`
	pointerTo[S]
	Setter
}](t *T) {
	var s S
	any(&s).(Setter).Set(t)
}

// Where P can be another type, its caller answers for the method of that one
// and not for that of S.

func EitherPointerBound[S any, P interface { // want `EitherPointerBound: fails mutable-ambient-read.*`
	*S | *Calm
	Setter
}](t *T) {
	var s S
	any(&s).(Setter).Set(t)
}

func CallsEitherPointerBound(t *T) { EitherPointerBound[Plain, *Calm](t) } // want `CallsEitherPointerBound: fails mutable-ambient-read.*`

func OtherThanPointerBound[S any, P interface { // want `OtherThanPointerBound: fails mutable-ambient-read.*`
	*S
	Setter
}](t *T) {
	any(P(new(S))).(Other).Other(t)
}

func Basic[S int | string]() string { var s S; return show(s) } // want `Basic: proven`

func show(x any) string { // want `show: proven; runs code through x`
	if s, ok := x.(fmt.Stringer); ok {
		return s.String()
	}
	return ""
}

func Returned[S any]() S { var s S; return s } // want `Returned: proven`

func Tested[S any]() bool { var s S; _, ok := any(s).(Setter); return ok } // want `Tested: proven`

// Box holds a value of a type parameter.
type Box[S any] struct{ v S }

func (b Box[S]) Set(t *T) { any(b.v).(Other).Other(t) } // want `Set: proven; runs code through this`

// A value that a method of the caller's gives is the caller's too.

type Maker interface{ Make() Setter }

func PassedMaker[S any](s S, t *T) { any(s).(Maker).Make().Set(t) } // want `PassedMaker: proven; runs code through s`

func ZeroMaker[S any](t *T) { var s S; any(s).(Maker).Make().Set(t) } // want `ZeroMaker: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

func ZeroBox[S any](t *T) { var b Box[S]; b.Set(t) } // want `ZeroBox: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`

// OnlyOther has no Set, which Bound names.
type OnlyOther struct{}

func (OnlyOther) Other(t *T) { t.n = 1 } // want `Other: fails argument-changing\(t\)`

func BoundBox(t *T) { Bound[Box[OnlyOther]](t) } // want `BoundBox: fails argument-changing\(t\)`

func BoundAnyBox[S any](t *T) { Bound[Box[S]](t) } // want `BoundAnyBox: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\), within-run-platform-variance`
