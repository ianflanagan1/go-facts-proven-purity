// Package unexported compares errors with an unexported variable, which no
// other package can assign, and whose value is a pointer.
package unexported

import "errors"

var errMissing = errors.New("missing")

func Compare(err error) bool { return err == errMissing } // want `Compare: fails identity-reading\(err\)`

func Switch(err error) bool { // want `Switch: fails identity-reading\(err\)`
	switch err {
	case errMissing:
		return true
	default:
		return false
	}
}
