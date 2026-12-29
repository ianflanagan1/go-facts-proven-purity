// Package causes reads package-level variables that code can change, each
// for another reason, and sentinel errors that it holds in variables.
package causes

import (
	"errors"
	"fmt"
	"io"

	"stdlike/compared"
)

var Exported = 1

func ReadExported() int { return Exported } // want `ReadExported: mutable-ambient-read: package-variable-read of example\.com/globals/causes\.Exported reads global-state, since code outside its package can assign it$`

var changed = 1

func Change() { // want `Change: ambient-write: package-variable-assignment of example\.com/globals/causes\.changed writes global-state$`
	changed = 2
}

func ReadChanged() int { return changed } // want `ReadChanged: mutable-ambient-read: package-variable-read of example\.com/globals/causes\.changed reads global-state, since code changes what it holds at causes\.go:20$`

var letOut = []int{1}

func LetOut() []int { // want `LetOut: mutable-ambient-read: package-variable-read of example\.com/globals/causes\.letOut reads global-state, since what it holds is let out at causes\.go:28, to code that can change it$`
	return letOut
}

var sharing = letOut

func ReadSharing() int { return sharing[0] } // want `ReadSharing: mutable-ambient-read: package-variable-read of example\.com/globals/causes\.sharing reads global-state, since it can hold the same value as example\.com/globals/causes\.letOut, and what that holds is let out at causes\.go:28, to code that can change it$`

var run func()

func Run() { run() } // want `Run: .*ambient-write: func-value-call runs code through its f, from what example\.com/globals/causes\.run holds, which the check can't trace; .*`

// Where the variable is a sentinel error, the cause says how to declare it
// instead.

var ErrExported = errors.New("exported")

func ReturnExported() error { return ErrExported } // want `ReturnExported: mutable-ambient-read: package-variable-read of example\.com/globals/causes\.ErrExported reads global-state, since code outside its package can assign it; declare ErrExported as a constant of a string type that has an Error method, as const ErrExported = sentinelError\("\.\.\."\)$`

var errReturned = errors.New("returned")

func ReturnUnexported() error { // want `ReturnUnexported: mutable-ambient-read: package-variable-read of example\.com/globals/causes\.errReturned reads global-state, since what it holds is let out at causes\.go:49, to code that can change it; declare errReturned as a constant of a string type that has an Error method, as const errReturned = sentinelError\("\.\.\."\)$`
	return errReturned
}

var errCompared = errors.New("compared")

func Compare(err error) bool { return err == errCompared } // want `Compare: identity-reading\(err\): interface-comparison reads the identity of its x; declare errCompared as a constant of a string type that has an Error method, as const errCompared = sentinelError\("\.\.\."\)$`

func CompareReversed(err error) bool { return errCompared == err } // want `CompareReversed: identity-reading\(err\): interface-comparison reads the identity of its y; declare errCompared as a constant.*`

var errAsked = errors.New("asked")

func Is(err error) bool { return errors.Is(err, errAsked) } // want `Is: mutable-ambient-read: package-variable-read of example\.com/globals/causes\.errAsked reads global-state, since what it holds is let out at causes\.go:60, to code that can change it; declare errAsked as a constant.*; identity-reading\(err\): errors\.Is reads the identity of its err; declare errAsked as a constant of a string type that has an Error method, as const errAsked = sentinelError\("\.\.\."\) via errors\.Is$`

var errWrapped = errors.New("wrapped")

func Wrap() error { return fmt.Errorf("wrapping: %w", errWrapped) } // want `Wrap: .*mutable-ambient-read: fmt\.Errorf runs code through its a, from what example\.com/globals/causes\.errWrapped holds, which the check can't trace; declare errWrapped as a constant.*`

// A variable that is no sentinel of the package's own gets no such advice.

var last error

func Keep() { // want `Keep: ambient-write: package-variable-assignment of example\.com/globals/causes\.last writes global-state$`
	last = nil
}

func Last() bool { return last == nil } // want `Last: mutable-ambient-read: package-variable-read of example\.com/globals/causes\.last reads global-state, since code changes what it holds at causes\.go:71$`

// Nothing can declare a sentinel of the standard library's otherwise, so the
// cause says where to compare with it.

func IsEOF(err error) bool { return errors.Is(err, io.EOF) } // want `IsEOF: identity-reading\(err\): errors\.Is reads the identity of its err; compare with io\.EOF in the shell, where the error arrives, and pass on a value of your own via errors\.Is$`

func CompareEOF(err error) bool { return err == io.EOF } // want `CompareEOF: identity-reading\(err\): interface-comparison reads the identity of its x; compare with io\.EOF in the shell, where the error arrives, and pass on a value of your own$`

func IsStandardDone(err error) bool { return compared.IsDone(err) } // want `IsStandardDone: identity-reading\(err\): interface-comparison reads the identity of its x via stdlike/compared\.IsDone$`

func WrapEOF() error { return fmt.Errorf("wrapping: %w", io.EOF) } // want `WrapEOF: .*mutable-ambient-read: fmt\.Errorf runs code through its a, from what io\.EOF holds, which the check can't trace; ambient-write: .*`
