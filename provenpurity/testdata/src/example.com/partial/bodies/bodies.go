// Package bodies calls a function of a package of the standard library
// that the operation-catalog has an entry for some functions of, and none
// for this one, which the check judges by its body.
package bodies

import "regexp"

func Matches(re *regexp.Regexp, s string) bool { return re.MatchString(s) } // want `Matches: through \(\*regexp\.Regexp\)\.MatchString alone`

func Compiled() *regexp.Regexp { return regexp.MustCompile("a+") } // want `Compiled: through nothing`
