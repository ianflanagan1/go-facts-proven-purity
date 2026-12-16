// Package standard compares errors with the standard library's sentinel
// errors, variables that hold values another error can equal in type and
// text without being one.
package standard

import (
	"errors"
	"flag"
	"io"
	"os"
)

func Return() error { return io.EOF } // want `Return: proven`

func Compare(err error) bool { return err == io.EOF } // want `Compare: fails identity-reading\(err\)$`

func IsEOF(err error) bool { return errors.Is(err, io.EOF) } // want `IsEOF: fails identity-reading\(err\); runs code through err$`

func IsMissing(err error) bool { return errors.Is(err, os.ErrNotExist) } // want `IsMissing: fails identity-reading\(err\); runs code through err$`

func IsHelp(err error) bool { return errors.Is(err, flag.ErrHelp) } // want `IsHelp: fails identity-reading\(err\); runs code through err$`

func IsEOFLater(err error) bool { return IsEOF(err) } // want `IsEOFLater: fails identity-reading\(err\); runs code through err$`

// A caller that says which error it passes has the same outcome each time.

func read(s string) error { // want `read: proven`
	if s == "" {
		return io.EOF
	}
	return nil
}

func OfItsOwnCall(s string) bool { return IsEOF(read(s)) } // want `OfItsOwnCall: proven`
