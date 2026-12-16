// Package refilled puts values into what other functions built, under names
// of other types than what they built has, or where it is a struct itself
// rather than a pointer to one, and then calls its methods or gives it out.
package refilled

import (
	"errors"
	"fmt"
)

type T struct{ N int }

type fooer interface{ Foo() }

type C struct{ P *T }

func (c *C) Foo() { c.P.N++ } // want `Foo: fails argument-changing\(this\)`

func newP() *C { return &C{nil} } // want `newP: proven`

func newF() fooer { return &C{nil} } // want `newF: proven`

// A conversion, the address of a field and a slice of an array each name the
// storage of the value under another type.

type D struct{ P *T }

func Converted(t *T) { // want `Converted: fails argument-changing\(t\).*`
	c := newP()
	d := (*D)(c)
	d.P = t
	var f fooer = c
	f.Foo()
}

func ConvertedReturned(t *T) fooer { // want `ConvertedReturned: fails argument-changing\(t\).*`
	c := newP()
	d := (*D)(c)
	d.P = t
	return c
}

func FieldAddress(t *T) fooer { // want `FieldAddress: fails argument-changing\(t\).*`
	c := newP()
	p := &c.P
	*p = t
	return c
}

type Inner struct{ P *T }

type Outer struct{ I Inner }

func (o *Outer) Foo() { o.I.P.N++ } // want `Foo: fails argument-changing\(this\)`

func newOuter() *Outer { return &Outer{Inner{nil}} } // want `newOuter: proven`

func InnerAddress(t *T) { // want `InnerAddress: fails argument-changing\(t\).*`
	o := newOuter()
	i := &o.I
	i.P = t
	var f fooer = o
	f.Foo()
}

func InnerAddressReturned(t *T) fooer { // want `InnerAddressReturned: fails argument-changing\(t\).*`
	o := newOuter()
	i := &o.I
	i.P = t
	return o
}

type Array struct{ A [2]*T }

func (a *Array) Foo() { a.A[0].N++ } // want `Foo: fails argument-changing\(this\)`

func newArray() *Array { return &Array{[2]*T{}} } // want `newArray: proven`

func ArraySlice(t *T) fooer { // want `ArraySlice: fails argument-changing\(t\).*`
	a := newArray()
	s := a.A[:]
	s[0] = t
	return a
}

func ArrayCopy(t *T) fooer { // want `ArrayCopy: fails argument-changing\(t\).*`
	a := newArray()
	copy(a.A[:], []*T{t})
	return a
}

// A struct that a call gives is filled where the code puts it: in a
// variable, or in a slice, an array or another struct.

type V struct{ P *T }

func (v V) Foo() { v.P.N++ } // want `Foo: fails argument-changing\(this\)`

func newV() V { return V{nil} } // want `newV: proven`

type VV struct{ Inner V }

func LitField(t *T) fooer { // want `LitField: fails argument-changing\(t\).*`
	x := &VV{newV()}
	x.Inner.P = t
	return x.Inner
}

func LitMap(t *T) map[int]*V { // want `LitMap: fails argument-changing\(t\).*`
	v := newV()
	m := map[int]*V{0: &v}
	m[0].P = t
	return m
}

func LitNested(t *T) [][]V { // want `LitNested: fails argument-changing\(t\).*`
	x := [][]V{{newV()}}
	x[0][0].P = t
	return x
}

func LitArray(t *T) [1]V { // want `LitArray: fails argument-changing\(t\).*`
	x := [1]V{newV()}
	x[0].P = t
	return x
}

func Appended(t *T) []V { // want `Appended: fails argument-changing\(t\).*`
	var x []V
	x = append(x, newV())
	x[0].P = t
	return x
}

// A copy of what a caller supplies is filled as any other value is, so what
// calls its methods later, or gives them something to run on, needs no
// account of what the copy was filled with.

func ByFunc(mk func() V, t *T) fooer { // want `ByFunc: fails argument-changing\(t\); runs code through mk`
	v := mk()
	v.P = t
	return v
}

func UseByFunc(t *T) { // want `UseByFunc: fails argument-changing\(t\).*`
	ByFunc(func() V { return V{nil} }, t).Foo()
}

func CopyOut(t *T) fooer { // want `CopyOut: fails argument-changing\(t\).*`
	p := &VV{newV()}
	v := p.Inner
	v.P = t
	return v
}

func FromParam(v V, t *T) fooer { // want `FromParam: fails argument-changing\(t\)`
	v.P = t
	return v
}

func UseFromParam(t *T) { // want `UseFromParam: fails argument-changing\(t\).*`
	FromParam(V{nil}, t).Foo()
}

func UseByFuncDecl(t *T) { // want `UseByFuncDecl: fails argument-changing\(t\).*`
	ByFunc(newV, t).Foo()
}

func UseFromParamCall(t *T) { // want `UseFromParamCall: fails argument-changing\(t\).*`
	FromParam(newV(), t).Foo()
}

func Ret(t *T) fooer { return FromParam(newV(), t) } // want `Ret: fails argument-changing\(t\)`

func UseRet(t *T) { Ret(t).Foo() } // want `UseRet: fails argument-changing\(t\).*`

func RetByFunc(t *T) fooer { return ByFunc(newV, t) } // want `RetByFunc: fails argument-changing\(t\).*`

func callFoo(f fooer) { f.Foo() } // want `callFoo: proven; runs code through f`

func UseRetByFunc(t *T) { callFoo(RetByFunc(t)) } // want `UseRetByFunc: fails argument-changing\(t\).*`

func UseRetByFuncVar(t *T) { // want `UseRetByFuncVar: fails argument-changing\(t\).*`
	f := RetByFunc(t)
	callFoo(f)
}

func Fills(v V, t *T) V { v.P = t; return v } // want `Fills: fails argument-changing\(t\)`

func UseFills(t *T) { // want `UseFills: fails argument-changing\(t\).*`
	var f fooer = Fills(newV(), t)
	f.Foo()
}

func UseFillsTyped(t *T) { // want `UseFillsTyped: fails argument-changing\(t\).*`
	f := Fills(newV(), t)
	f.Foo()
}

// What a call gives may hold what it was passed, and the function that built
// it answered for that. So passing it on, to code that runs its methods or
// not, or assigning a part of it what reaches nothing outside, stores
// nothing for its methods to change.

type Settings struct {
	P     *T
	Count int
}

func (s *Settings) Clear() { s.P.N = 0 } // want `Clear: fails argument-changing\(this\)`

func parse(t *T) (int, error) { // want `parse: proven`
	if t == nil {
		return 0, errors.New("none")
	}
	return t.N, nil
}

func WrapsWhatACallGives(t *T) (int, error) { // want `WrapsWhatACallGives: proven`
	n, err := parse(t)
	if err != nil {
		return 0, fmt.Errorf("parsing: %w", err)
	}
	return n, nil
}

func CountsInACopy(s Settings) Settings { // want `CountsInACopy: proven`
	s.Count++
	s.Count = 2
	return s
}

func CountsInACopyOfWhatAPointerHolds(s *Settings) Settings { // want `CountsInACopyOfWhatAPointerHolds: proven`
	c := *s
	c.Count = 2
	return c
}

func newSettings() *Settings { return &Settings{nil, 0} } // want `newSettings: proven`

func CountsInAResult(t *T) (*Settings, int) { // want `CountsInAResult: proven`
	s := newSettings()
	s.Count = t.N
	return s, t.N
}

func KeyOfAMap(t *T) Set { // want `KeyOfAMap: fails .*argument-changing\(t\).*`
	s := newSet()
	s[t] = true
	return s
}

type Set map[*T]bool

func (s Set) Foo() { // want `Foo: fails .*argument-changing\(this\).*`
	for t := range s {
		t.N++
	}
}

func newSet() Set { return Set{} } // want `newSet: fails ambient-read`
