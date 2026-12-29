// Package filled stores a parameter in a value after the value is built, and
// so after the code that builds it is charged with what its methods do.
package filled

import (
	"fmt"
	"os"
)

type inner struct{ N int }

type cell struct{ T *inner }

func (c *cell) bump() { c.T.N++ } // want `bump: fails argument-changing\(this\)`

type bumper interface{ bump() }

func run(b bumper) { b.bump() } // want `run: proven; runs code through b`

func newCell() *cell { return &cell{T: nil} } // want `newCell: proven`

func newCells() []*cell { return []*cell{{T: nil}} } // want `newCells: proven`

func newBumper() bumper { return &cell{T: nil} } // want `newBumper: proven`

func newError() error { return nil } // want `newError: proven`

func fill(b bumper, p *inner) { // want `fill: fails argument-changing\(b\)`
	if c, ok := b.(*cell); ok {
		c.T = p
	}
}

// Filled before or after it is converted, whatever names it.

func FillThenConvert(p *inner) { // want `FillThenConvert: fails argument-changing\(p\)`
	a := &cell{T: nil}
	a.T = p
	var b bumper = a
	run(b)
}

func ConvertThenFill(p *inner) { // want `ConvertThenFill: fails argument-changing\(p\)`
	a := &cell{T: nil}
	var b bumper = a
	a.T = p
	run(b)
}

func FillByAnotherName(p *inner) { // want `FillByAnotherName: fails argument-changing\(p\)`
	a := &cell{T: nil}
	b := a
	b.T = p
	var c bumper = a
	run(c)
}

func FillAVariable(p *inner) { // want `FillAVariable: fails argument-changing\(p\)`
	a := cell{T: nil}
	a.T = p
	var b bumper = &a
	run(b)
}

func FillACopy(from *cell, p *inner) { // want `FillACopy: fails argument-changing\(from\), argument-changing\(p\)`
	a := *from
	a.T = p
	var b bumper = &a
	run(b)
}

func Returned(p *inner) bumper { // want `Returned: fails argument-changing\(p\)`
	a := &cell{T: nil}
	a.T = p
	return a
}

// Built by another function.

func FillResult(p *inner) { // want `FillResult: fails argument-changing\(p\)`
	a := newCell()
	a.T = p
	var b bumper = a
	run(b)
}

func FillElementOfResult(p *inner) { // want `FillElementOfResult: fails argument-changing\(p\)`
	a := newCells()
	a[0].T = p
	var b bumper = a[0]
	run(b)
}

func FillAssertedResult(p *inner) { // want `FillAssertedResult: fails argument-changing\(p\), identity-reading\(p\)`
	a := newBumper()
	if c, ok := a.(*cell); ok {
		c.T = p
	}
	run(a)
}

func FillResultByCall(p *inner) { // want `FillResultByCall: fails argument-changing\(p\), identity-reading\(p\)`
	a := newBumper()
	fill(a, p)
	run(a)
}

func ReturnedResult(p *inner) bumper { // want `ReturnedResult: fails argument-changing\(p\)`
	a := newCell()
	a.T = p
	return a
}

// A value passed to code that changes nothing is filled with nothing.

func same(err error, p *inner) bool { return err == nil && p == nil } // want `same: proven`

func Passed(p *inner) (error, bool) { // want `Passed: proven`
	err := newError()
	return err, same(err, p)
}

// A copy of a parameter put in a slice, a map or a field carries its
// methods there.

type host string

func (h host) String() string { return os.Getenv(string(h)) } // want `String: fails mutable-ambient-read`

type box struct{ S fmt.Stringer }

func show(b *box) string { return b.S.String() } // want `show: proven; runs code through b`

func first(s []fmt.Stringer) string { return s[0].String() } // want `first: proven; runs code through s`

func put(s []fmt.Stringer, h host) { s[0] = h } // want `put: fails mutable-ambient-read, argument-changing\(s\)`

func InField(h host) string { // want `InField: fails mutable-ambient-read`
	b := &box{S: nil}
	b.S = h
	return show(b)
}

func InFieldByAnotherName(h host) string { // want `InFieldByAnotherName: fails mutable-ambient-read`
	b := &box{S: nil}
	c := b
	c.S = h
	return show(b)
}

func InElement(h host) string { // want `InElement: fails mutable-ambient-read`
	s := make([]fmt.Stringer, 1)
	s[0] = h
	return first(s)
}

func InElementByCall(h host) string { // want `InElementByCall: fails mutable-ambient-read`
	s := make([]fmt.Stringer, 1)
	put(s, h)
	return first(s)
}

func Appended(h host) string { // want `Appended: fails mutable-ambient-read`
	var s []fmt.Stringer
	s = append(s, h)
	return first(s)
}
