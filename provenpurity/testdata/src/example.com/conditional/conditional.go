// Package conditional calls operations that the catalog records as of an
// ambient effect on some arguments only.
package conditional

import (
	"fmt"
	"io"
)

type Port int

type Host string

func (h Host) String() string { return string(h) } // want `String: proven`

type Pair struct {
	Name  string
	Count int
}

type Labelled struct {
	Host Host
}

type Boxed struct{ Inner *int }

// panic reads the runtime's settings only where its value is a nil
// interface value, which a value of any other type never converts to.

func PanicString(n int) int { // want `PanicString: proven`
	if n < 0 {
		panic("negative")
	}
	return n
}

func PanicFormatted(n int) { panic(fmt.Sprintf("bad %d", n)) } // want `PanicFormatted: proven`

func PanicStruct(p Pair) { panic(p) } // want `PanicStruct: proven`

func PanicPointer(p *Pair) { panic(p) } // want `PanicPointer: proven`

func PanicError(err error) { panic(err) } // want `PanicError: fails mutable-ambient-read; runs code through err`

func PanicAny(v any) { panic(v) } // want `PanicAny: fails mutable-ambient-read; runs code through v`

func PanicNil() { panic(nil) } // want `PanicNil: fails mutable-ambient-read`

func PanicTypeParameter[T any](v T) { panic(v) } // want `PanicTypeParameter: fails mutable-ambient-read; runs code through v`

// fmt prints no address the runtime chose for an operand that holds no
// value with an identity but slices, and no method that fmt runs, as package
// contents shows. It prints none for an error either, under some verbs, as
// package printed shows.

func Plain(name string, n int, ok bool, f float64) string { // want `Plain: proven`
	return fmt.Sprintf("%s %d %t %g", name, n, ok, f)
}

func Named(p Port) string { return fmt.Sprint(p) } // want `Named: proven`

func Struct(p Pair) error { return fmt.Errorf("pair %v", p) } // want `Struct: proven`

func Array(xs [2]int) string { return fmt.Sprintln(xs) } // want `Array: proven`

func NoOperands() error { return fmt.Errorf("fixed") } // want `NoOperands: proven`

func Writes(w io.Writer, n int) { _, _ = fmt.Fprintf(w, "%d\n", n) } // want `Writes: proven; runs code through w`

func Method(h Host) string { return fmt.Sprint(h) } // want `Method: fails mutable-ambient-read`

func HeldMethod(l Labelled) string { return fmt.Sprint(l) } // want `HeldMethod: fails mutable-ambient-read`

func Pointer(p *int) string { return fmt.Sprint(p) } // want `Pointer: fails mutable-ambient-read, identity-reading\(p\)`

func Holds(b Boxed) string { return fmt.Sprint(b) } // want `Holds: fails mutable-ambient-read, identity-reading\(b\)`

func Slice(xs []string) string { return fmt.Sprint(xs) } // want `Slice: proven`

func Wrapped(err error) error { return fmt.Errorf("wrap: %w", err) } // want `Wrapped: proven; runs code through err`

func Spread(args []any) string { return fmt.Sprint(args...) } // want `Spread: fails mutable-ambient-read, identity-reading\(args\); runs code through args`

func OneOfSeveral(name string, p *int) string { return fmt.Sprint(name, p) } // want `OneOfSeveral: fails mutable-ambient-read, identity-reading\(p\)`

func Value() func(string, ...any) string { return fmt.Sprintf } // want `Value: fails mutable-ambient-read`
