// Package sink declares a type whose methods take code and values to change
// through parameters other than their receiver, and an unexported method
// that no code calls.
package sink

import (
	"fmt"
	"os"
)

type Sink struct{ N int }

// From runs the code its r supplies, and changes only its receiver.
func (s *Sink) From(r fmt.Stringer) { s.N = len(r.String()) }

// Write takes in p, and changes only its receiver.
func (s *Sink) Write(p []byte) { s.N += len(p) }

// Into changes what its dst points to, and not its receiver.
func (s Sink) Into(dst *int) { *dst = s.N }

func (s Sink) env() string { return os.Getenv("SINK") }
