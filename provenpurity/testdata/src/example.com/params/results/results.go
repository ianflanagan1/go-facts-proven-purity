// Package results states that a return statement assigns what it gives to the
// function's named results, so code that runs after it, such as a deferred
// function literal, reaches that through them.
package results

import (
	"errors"
	"fmt"
)

type T struct{ N int }

// A deferred function literal runs after the return.

func Write(q *T) (p *T) { // want `Write: fails argument-changing\(q\)$`
	defer func() { p.N = 1 }()
	return q
}

func Compare(q *T, r *T) (p *T, same bool) { // want `Compare: fails identity-reading\(q\), identity-reading\(r\)$`
	defer func() { same = p == r }()
	return q, false
}

func WriteInner(q *T) (p *T) { // want `WriteInner: fails argument-changing\(q\)$`
	defer func() {
		func() { p.N = 1 }()
	}()
	return q
}

func WriteSecond(q *T, r *T) (_ *T, p *T) { // want `WriteSecond: fails argument-changing\(r\)$`
	defer func() { p.N = 1 }()
	return q, r
}

func OneOfTwo(q *T, r *T, c bool) (p *T) { // want `OneOfTwo: fails argument-changing\(q\), argument-changing\(r\)$`
	defer func() { p.N = 1 }()
	if c {
		return q
	}
	return r
}

// So does one that the function gives, and code that has the result's address.

func Later(q *T) (p *T, change func()) { // want `Later: fails argument-changing\(q\)$`
	return q, func() { p.N = 1 }
}

func set(p **T) { (*p).N = 1 } // want `set: fails argument-changing\(p\)$`

func ByAddress(q *T) (p *T) { // want `ByAddress: fails argument-changing\(q\)$`
	defer set(&p)
	return q
}

// A call with several results gives one to each.

func two(q *T) (*T, error) { return q, nil } // want `two: proven$`

func Several(q *T) (p *T, err error) { // want `Several: fails argument-changing\(q\)$`
	defer func() { p.N = 1 }()
	return two(q)
}

// A function literal has named results too.

func InLiteral(q *T) { // want `InLiteral: fails argument-changing\(q\)$`
	func() (p *T) {
		defer func() { p.N = 1 }()
		return q
	}()
}

var written = func(q *T) (p *T) {
	defer func() { p.N = 1 }()
	return q
}

func InVariable(q *T) { written(q) } // want `InVariable: fails .*argument-changing\(q\)`

// What the function made is its own to change.

func Fresh() (p *T) { // want `Fresh: proven$`
	defer func() { p.N = 1 }()
	return &T{N: 0}
}

func Wrapped(n int) (m int, err error) { // want `Wrapped: proven$`
	defer func() {
		if err != nil {
			err = fmt.Errorf("parsing: %w", err)
		}
	}()
	if n < 0 {
		return 0, errors.New("negative")
	}
	return n, nil
}

// Where only the function's own code names the result, nothing reads it after
// the return.

func Before(q *T) (p *T) { // want `Before: proven$`
	p = &T{N: 0}
	p.N = 1
	return q
}
