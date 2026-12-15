// Package constants builds values of a type with a method from constants.
package constants

import (
	"errors"
	"os"
	"time"
)

type loud string

func (e loud) Error() string { // want `Error: fails ambient-read, ambient-write`
	_, _ = os.Stderr.WriteString(string(e))
	return string(e)
}

type quiet string

func (e quiet) Error() string { return string(e) } // want `Error: proven`

const (
	errLoud  = loud("loud")
	errQuiet = quiet("quiet")
)

func Named() error { return errLoud } // want `Named: fails ambient-read, ambient-write`

func Converted() error { return loud("converted") } // want `Converted: fails ambient-read, ambient-write`

func Untyped() loud { return "untyped" } // want `Untyped: fails ambient-read, ambient-write`

func Held() []error { return []error{errLoud} } // want `Held: fails ambient-read, ambient-write`

func Element() []loud { return []loud{"element"} } // want `Element: fails ambient-read, ambient-write`

func Matched(err error) bool { return errors.Is(err, errLoud) } // want `Matched: fails ambient-read, ambient-write; runs code through err`

func NamedQuiet() error { return errQuiet } // want `NamedQuiet: proven`

func ConvertedQuiet() error { return quiet("converted") } // want `ConvertedQuiet: proven`

func Standard() time.Duration { return 2 * time.Second } // want `Standard: proven`

// A constant that is only an operand of a constant expression is no value
// the code builds: the compiler gives the expression's own.
func Text() string { return string(errLoud) } // want `Text: proven`

func Length() int { return len(errLoud) } // want `Length: proven`
