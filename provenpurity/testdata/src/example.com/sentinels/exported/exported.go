// Package exported declares its sentinel error as an exported variable,
// which any package can assign, and whose value is a pointer.
package exported

import (
	"errors"
	"fmt"
)

var ErrMissing = errors.New("missing")

func Return() error { return ErrMissing } // want `Return: fails ambient-read`

func Compare(err error) bool { return err == ErrMissing } // want `Compare: fails ambient-read, identity-reading\(err\)`

func Is(err error) bool { return errors.Is(err, ErrMissing) } // want `Is: fails ambient-read, ambient-write, argument-changing\(err\), identity-reading\(err\), within-run-platform-variance`

func Wrap(s string) error { return fmt.Errorf("%s: %w", s, ErrMissing) } // want `Wrap: fails ambient-read, ambient-write, within-run-platform-variance`
