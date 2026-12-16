// Package compared stands in for a package of the standard library that
// compares an error with a sentinel of its own.
package compared

import "errors"

var ErrDone = errors.New("done")

func IsDone(err error) bool { return err == ErrDone }
