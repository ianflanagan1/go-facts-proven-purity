// Package constants declares its sentinel errors as constants of a string
// type, which no code can assign and which compare by their type and text.
package constants

import (
	"errors"
	"fmt"
	"slices"
)

type sentinelError string

func (e sentinelError) Error() string { return string(e) } // want `Error: proven`

const ErrMissing = sentinelError("missing")

const errUnnamed = sentinelError("unnamed")

func Return() error { return ErrMissing } // want `Return: proven`

func ReturnUnexported() error { return errUnnamed } // want `ReturnUnexported: proven`

func Compare(err error) bool { return err == ErrMissing } // want `Compare: proven`

func CompareReversed(err error) bool { return ErrMissing != err } // want `CompareReversed: proven`

func Switch(err error) bool { // want `Switch: proven`
	switch err {
	case ErrMissing, errUnnamed:
		return true
	default:
		return false
	}
}

func Is(err error) bool { return errors.Is(err, ErrMissing) } // want `Is: proven; runs code through err`

func IsOneOf(err error, target sentinelError) bool { return errors.Is(err, target) } // want `IsOneOf: proven; runs code through err`

func parse(s string) (int, error) { // want `parse: proven`
	if s == "" {
		return 0, ErrMissing
	}
	return len(s), nil
}

func OfItsOwnCall(s string) bool { // want `OfItsOwnCall: proven`
	_, err := parse(s)
	return errors.Is(err, ErrMissing)
}

// fmt's reading of an error it wraps is all that fails this one.
func Wrap(s string) error { return fmt.Errorf("%s: %w", s, ErrMissing) } // want `Wrap: fails ambient-read`

// A target or an operand that can hold a pointer is compared by identity.

type pointerError struct{ inner *int }

func (e pointerError) Error() string { return "pointer" } // want `Error: proven`

func IsAny(err, target error) bool { return errors.Is(err, target) } // want `IsAny: fails identity-reading\(err\), identity-reading\(target\); runs code through err`

func IsHolding(err error, target pointerError) bool { return errors.Is(err, target) } // want `IsHolding: fails identity-reading\(err\), identity-reading\(target\); runs code through err`

func CompareHolding(err error, with pointerError) bool { return err == with } // want `CompareHolding: fails identity-reading\(err\), identity-reading\(with\)`

// A function taken as a value is judged for every call.

func Taken() func(error, error) bool { return errors.Is } // want `Taken: proven`

func Elements(xs []string, x string) bool { return slices.Contains(xs, x) } // want `Elements: proven`

func Pointers(xs []*int, x *int) bool { return slices.Contains(xs, x) } // want `Pointers: fails identity-reading\(x\), identity-reading\(xs\)`

func Generic[T comparable](xs []T, x T) bool { return slices.Contains(xs, x) } // want `Generic: fails identity-reading\(x\), identity-reading\(xs\)`
