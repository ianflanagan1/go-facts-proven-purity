// Package variables declares variables that its global initialization code
// fills with impure values, or from impure code. A function that names one
// fails what filling it fails, and no other function does.
package variables

import (
	"os"
	"sync"
	"time"

	"example.com/loaded/clock"
	"example.com/loaded/registry"
)

func Add(a, b int) int { return a + b } // want `Add: proven`

// A pool nothing takes from is no cost to the package.
var pool = sync.Pool{New: func() any { return new(int) }}

func Pooled() any { return pool.Get() } // want `Pooled: fails mutable-ambient-read.*`

func Pool() *sync.Pool { return &pool } // want `Pool: fails mutable-ambient-read.*`

var shared = clock.Clock{Zone: "UTC"}

func Pointer() *clock.Clock { return &shared } // want `Pointer: fails mutable-ambient-read`

// Reading a part of a variable is naming it.
func Zone() string { return shared.Zone } // want `Zone: fails mutable-ambient-read`

var Exported = clock.Clock{Zone: "UTC"}

// A variable declared with a type holds a value of it, initialized or not.
var uninitialized clock.Clock

func Uninitialized() *clock.Clock { return &uninitialized } // want `Uninitialized: fails mutable-ambient-read`

var none *clock.Clock = nil

func Nil() *clock.Clock { return none } // want `Nil: fails mutable-ambient-read`

var nower clock.Nower = &clock.Clock{Zone: "UTC"}

func Interface() clock.Nower { return nower } // want `Interface: fails mutable-ambient-read`

func Fill(dst *clock.Nower) { *dst = nower } // want `Fill: fails argument-changing\(dst\), mutable-ambient-read|Fill: fails mutable-ambient-read, argument-changing\(dst\)`

var method = shared.Now

func MethodValue() func() int64 { return method } // want `MethodValue: fails mutable-ambient-read`

var literal = func() int64 { return time.Now().Unix() }

func Literal() func() int64 { return literal } // want `Literal: fails mutable-ambient-read`

// A value a function of the package makes comes with what that function
// fails: nothing where it gives the value as its own type, and what the
// value's methods reach where it puts it in an interface.
func newClock() *clock.Clock { return &clock.Clock{Zone: "UTC"} } // want `newClock: proven`

var built = newClock()

func Built() string { return built.Zone } // want `Built: proven`

func newBoxedClock() any { return newClock() } // want `newBoxedClock: fails mutable-ambient-read`

var boxed = newBoxedClock()

func Boxed() bool { return boxed != nil } // want `Boxed: fails mutable-ambient-read`

// Code that fills one variable can reach another through it.
var number = new(int64)

var alias = number

func init() { *alias = time.Now().Unix() } // want `init: no verdict`

func Number() int64 { return *number } // want `Number: fails mutable-ambient-read`

// Nor need the code that fills a variable name it: a function it calls can.
var cells = map[string]string{}

func table() map[string]string { return cells } // want `table: fails mutable-ambient-read`

func init() { table()["home"] = os.Getenv("HOME") } // want `init: no verdict`

func Home() string { return cells["home"] } // want `Home: fails mutable-ambient-read`

// An init function that writes outside the program while it fills a
// variable, as one that reads does, decides what the variable holds.
var removed bool

func init() { removed = os.Remove("/nonexistent") == nil } // want `init: no verdict`

func Removed() bool { return removed } // want `Removed: fails mutable-ambient-read, ambient-write`

// An init function that fills no variable of the package costs none.
func init() { registry.Register(&clock.Clock{Zone: "UTC"}) } // want `init: no verdict`

// A type argument's methods run on a value the generic function builds.
type stamper struct{}

func (stamper) Now() int64 { return time.Now().Unix() } // want `Now: fails mutable-ambient-read`

func zero[T clock.Nower]() int64 { // want `zero: proven.*`
	var t T
	return t.Now()
}

var stamped = zero[stamper]()

func Stamped() int64 { return stamped } // want `Stamped: fails mutable-ambient-read`

// Pure initialization costs the functions that read it nothing.
var squares = squaresTo(3)

func squaresTo(n int) []int { // want `squaresTo: proven`
	var out []int
	for i := range n {
		out = append(out, i*i)
	}
	return out
}

func Square(i int) int { return squares[i] } // want `Square: proven`
