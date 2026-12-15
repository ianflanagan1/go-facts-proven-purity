// Package partial calls functions of packages of the standard library that
// the operation-catalog has an entry for some functions of, each of which
// has an entry.
package partial

import (
	"reflect"
	"regexp"
)

// Global initialization code that calls only such functions loads nothing
// that fails.
var (
	intType = reflect.TypeOf(0)
	word    = regexp.MustCompile("[a-z]+")
)

func Add(a, b int) int { return a + b } // want `Add: proven`

func TypeOfInt() reflect.Type { return reflect.TypeOf(0) } // want `TypeOfInt: proven`

func TypeForInt() reflect.Type { return reflect.TypeFor[int]() } // want `TypeForInt: proven`

func Compiled(expr string) (*regexp.Regexp, error) { return regexp.Compile(expr) } // want `Compiled: proven`

func HasIntType() bool { return intType != nil } // want `HasIntType: proven`

func HasWord() bool { return word != nil } // want `HasWord: proven`
