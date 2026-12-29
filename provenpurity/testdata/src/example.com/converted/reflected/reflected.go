// Package reflected hands reflection values that lead to a time.Time only by
// what their functions and methods take and return.
package reflected

import (
	"reflect"
	"time"
)

func zero() (t time.Time) { return } // want `zero: proven`

func takes(time.Time) {} // want `takes: proven`

type record struct{}

func (record) At() time.Time { return zero() } // want `At: proven`

func (record) Set(time.Time) {} // want `Set: proven`

type timer func() time.Time

type holder struct{ F func() time.Time }

// A call through reflection gives what a function returns in an interface.

func Function() any { return zero } // want `Function: fails mutable-ambient-read`

func NamedFunction() any { return timer(zero) } // want `NamedFunction: fails mutable-ambient-read`

func Parameter() any { return takes } // want `Parameter: fails mutable-ambient-read`

func Method() any { return record{} } // want `Method: fails mutable-ambient-read`

func Field() any { return holder{F: zero} } // want `Field: fails mutable-ambient-read`

func Type() reflect.Type { return reflect.TypeFor[time.Time]() } // want `Type: fails mutable-ambient-read`

// The same values, as their own types, lead to nothing.

func OwnFunction() func() time.Time { return zero } // want `OwnFunction: proven`

func OwnMethod() record { return record{} } // want `OwnMethod: proven`
