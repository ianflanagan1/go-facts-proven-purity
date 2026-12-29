// Package constants builds values of a type with a method from constants.
package constants

import (
	"errors"
	"os"
	"time"
)

type loud string

func (e loud) Error() string { // want `Error: fails mutable-ambient-read, ambient-write`
	_, _ = os.Stderr.WriteString(string(e))
	return string(e)
}

type quiet string

func (e quiet) Error() string { return string(e) } // want `Error: proven`

const (
	errLoud  = loud("loud")
	errQuiet = quiet("quiet")
)

func Named() error { return errLoud } // want `Named: fails mutable-ambient-read, ambient-write`

func Converted() error { return loud("converted") } // want `Converted: fails mutable-ambient-read, ambient-write`

func Untyped() loud { return "untyped" } // want `Untyped: proven`

func Held() []error { return []error{errLoud} } // want `Held: fails mutable-ambient-read, ambient-write`

func Element() []loud { return []loud{"element"} } // want `Element: proven`

func Matched(err error) bool { return errors.Is(err, errLoud) } // want `Matched: fails mutable-ambient-read, ambient-write; runs code through err`

func NamedQuiet() error { return errQuiet } // want `NamedQuiet: proven`

func ConvertedQuiet() error { return quiet("converted") } // want `ConvertedQuiet: proven`

func Standard() time.Duration { return 2 * time.Second } // want `Standard: proven`

// A constant that is only an operand of a constant expression is no value
// the code builds: the compiler gives the expression's own.
func Text() string { return string(errLoud) } // want `Text: proven`

func Length() int { return len(errLoud) } // want `Length: proven`
