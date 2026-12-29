// Package printed passes errors to fmt, which prints one by its Error
// method under some verbs and by what it holds, an address among it, under
// the others.
package printed

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
)

// An error that is a parameter can be of any type, and one that a call
// gives back is of a type the check doesn't follow.

func Wrap(err error) error { return fmt.Errorf("x: %w", err) } // want `Wrap: proven; runs code through err`

func Port(s string) (int, error) { // want `Port: proven`
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("port: %w", err)
	}
	return n, nil
}

func Text(s string) error { return fmt.Errorf("bad value %s", s) } // want `Text: proven`

func Message(err error) string { return err.Error() } // want `Message: proven; runs code through err`

func Made() error { return fmt.Errorf("outer: %w", errors.New("inner")) } // want `Made: proven`

func WrapOfWrap(err error) error { return fmt.Errorf("y: %w", Wrap(err)) } // want `WrapOfWrap: proven; runs code through err`

func Several(name string, n int, first, second error) error { // want `Several: proven; runs code through first, second`
	return fmt.Errorf("%s %d: %w, %w", name, n, first, second)
}

func Nil() string { return fmt.Sprintf("%v", error(nil)) } // want `Nil: proven`

// The verbs that print an error by its Error method, with the flags, width
// and precision that leave it so.

func Verbs(err error) string { // want `Verbs: proven; runs code through err`
	return fmt.Sprintf("%v %s %q %x %X", err, err, err, err, err)
}

func Flags(err error) string { // want `Flags: proven; runs code through err`
	return fmt.Sprintf("%+v % x %-010s %12.3v %.s", err, err, err, err, err)
}

func Percent(err error) string { return fmt.Sprintf("100%% %5% %v", err) } // want `Percent: proven; runs code through err`

func Printed(err error) string { return fmt.Sprint("failed: ", err) } // want `Printed: proven; runs code through err`

func PrintedLine(err error) string { return fmt.Sprintln(err) } // want `PrintedLine: proven; runs code through err`

func Appended(b []byte, err error) []byte { return fmt.Appendf(nil, "%v", err) } // want `Appended: proven; runs code through err`

// fmt prints an operand that no verb names as %v does, after the rest.

func Surplus(err error) string { return fmt.Sprintf("failed", err) } // want `Surplus: proven; runs code through err`

func SurplusAfterCutShort(err error) string { return fmt.Sprintf("failed %", err) } // want `SurplusAfterCutShort: proven; runs code through err`

func Missing(err error) string { return fmt.Sprintf("%v %v", err) } // want `Missing: proven; runs code through err`

const format = "opening: %w"

func NamedFormat(err error) error { return fmt.Errorf(format+".", err) } // want `NamedFormat: proven; runs code through err`

// Every other verb prints what the error holds.

func Integer(err error) string { return fmt.Sprintf("%d", err) } // want `Integer: fails mutable-ambient-read, identity-reading\(err\); runs code through err`

func Address(err error) string { return fmt.Sprintf("%p", err) } // want `Address: fails mutable-ambient-read, identity-reading\(err\); runs code through err`

func Syntax(err error) string { return fmt.Sprintf("%#v", err) } // want `Syntax: fails mutable-ambient-read, identity-reading\(err\); runs code through err`

func SyntaxWrapped(err error) error { return fmt.Errorf("%#w", err) } // want `SyntaxWrapped: fails mutable-ambient-read, identity-reading\(err\); runs code through err`

func Unknown(err error) string { return fmt.Sprintf("%z", err) } // want `Unknown: fails mutable-ambient-read, identity-reading\(err\); runs code through err`

func EndsWithPoint(err error) string { return fmt.Sprintf("%.", err) } // want `EndsWithPoint: fails mutable-ambient-read, identity-reading\(err\); runs code through err`

func NotASCII(err error) string { return fmt.Sprintf("%é", err) } // want `NotASCII: fails mutable-ambient-read, identity-reading\(err\); runs code through err`

// Only Errorf takes %w.

func WrapVerbElsewhere(err error) string { return fmt.Sprintf("%w", err) } // want `WrapVerbElsewhere: fails mutable-ambient-read, identity-reading\(err\); runs code through err`

func SecondVerb(first, second error) string { // want `SecondVerb: fails mutable-ambient-read, identity-reading\(first\), identity-reading\(second\); runs code through first, second`
	return fmt.Sprintf("%v %d", first, second)
}

// A format that moves between operands, or that the code doesn't fix, isn't
// followed.

func Indexed(err error) string { return fmt.Sprintf("%[1]v", err) } // want `Indexed: fails mutable-ambient-read, identity-reading\(err\); runs code through err`

func Starred(width int, err error) string { return fmt.Sprintf("%*v", width, err) } // want `Starred: fails mutable-ambient-read, identity-reading\(err\); runs code through err`

func StarredPrecision(width int, err error) string { // want `StarredPrecision: fails mutable-ambient-read, identity-reading\(err\); runs code through err`
	return fmt.Sprintf("%.*v", width, err)
}

func TooWide(err error) string { return fmt.Sprintf("%99999999v %d", err) } // want `TooWide: fails mutable-ambient-read, identity-reading\(err\); runs code through err`

func GivenFormat(format string, err error) string { return fmt.Sprintf(format, err) } // want `GivenFormat: fails mutable-ambient-read, identity-reading\(err\); runs code through err`

// An operand beside the error is judged for itself.

func BesidePointer(err error, p *int) string { // want `BesidePointer: fails mutable-ambient-read, identity-reading\(err\), identity-reading\(p\); runs code through err`
	return fmt.Sprintf("%v %v", err, p)
}

func BesideNumbers(err error, n int) string { return fmt.Sprintf("%v %p %z", err, n, n) } // want `BesideNumbers: proven; runs code through err`

// An error by its static type, of whatever kind.

type notFound struct {
	Path string
	At   *int
}

func (e *notFound) Error() string { return e.Path + " not found" } // want `Error: proven`

func Pointer(e *notFound) error { return fmt.Errorf("x: %w", e) } // want `Pointer: proven`

func Built(path string) error { return fmt.Errorf("x: %w", &notFound{Path: path, At: nil}) } // want `Built: proven`

// A notFound isn't an error, only a pointer to one is.
func NotAnError(e notFound) string { return fmt.Sprintf("%v", e) } // want `NotAnError: fails mutable-ambient-read, identity-reading\(e\)`

type timeout interface {
	error
	Timeout() bool
}

func WiderInterface(err timeout) error { return fmt.Errorf("x: %w", err) } // want `WiderInterface: proven; runs code through err`

func TypeParameter[E error](err E) error { return fmt.Errorf("x: %w", err) } // want `TypeParameter: proven; runs code through err`

type embeds struct{ error }

func Embedding(e embeds) error { return fmt.Errorf("x: %w", e) } // want `Embedding: proven; runs code through e`

// fmt looks inside a reflect.Value rather than call its String method, and a
// fmt.Stringer can hold one.

func Reflected(v reflect.Value) string { return fmt.Sprint(v) } // want `Reflected: fails mutable-ambient-read, .*identity-reading\(v\)`

func Stringer(s fmt.Stringer) string { return fmt.Sprint(s) } // want `Stringer: fails mutable-ambient-read, identity-reading\(s\); runs code through s`

func Any(v any) string { return fmt.Sprint(v) } // want `Any: fails mutable-ambient-read, identity-reading\(v\); runs code through v`

// fmt prints the elements of a slice that a call spreads, not the slice.

type errs []any

func (es errs) Error() string { return "several" } // want `Error: proven`

func Unspread(es errs) string { return fmt.Sprintf("%v", es) } // want `Unspread: proven; runs code through es`

func Spread(es errs) string { return fmt.Sprintf("%v", es...) } // want `Spread: fails mutable-ambient-read, identity-reading\(es\); runs code through es`

func SpreadPrinted(es errs) string { return fmt.Sprint(es...) } // want `SpreadPrinted: fails mutable-ambient-read, identity-reading\(es\); runs code through es`

// Nor is a call that gives a function all its operands followed.

func formatAndPointer(p *int) (string, *int) { return "%v", p } // want `formatAndPointer: proven`

func Passed(p *int) string { return fmt.Sprintf(formatAndPointer(p)) } // want `Passed: fails mutable-ambient-read, .*identity-reading\(p\)`

func formatAndError(err error) (string, error) { return "%v", err } // want `formatAndError: proven`

func PassedError(err error) string { return fmt.Sprintf(formatAndError(err)) } // want `PassedError: fails mutable-ambient-read, .*identity-reading\(err\); runs code through err`

func ToWriter(w io.Writer, err error) { // want `ToWriter: proven; runs code through err, w`
	_, _ = fmt.Fprintf(w, "failed: %v", err)
}

// What printing to a stream does besides stays.
func ToStream(err error) { fmt.Println("failed:", err) } // want `ToStream: fails mutable-ambient-read, ambient-write.*`

func Value() func(string, ...any) error { return fmt.Errorf } // want `Value: fails mutable-ambient-read`

// fmt catches what an Error method panics with and prints it, an address
// where it is a pointer. The check takes it that no program has such a
// method, so it proves Weird, which a program with one breaks.

type weird struct{}

func (weird) Error() string { panic(new(int)) } // want `Error: proven`

func Weird() error { return Wrap(weird{}) } // want `Weird: proven`
