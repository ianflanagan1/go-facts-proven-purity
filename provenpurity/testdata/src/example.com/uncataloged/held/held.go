// Package held reaches methods of the standard library that the
// operation-catalog has no entry for: some by calling them or taking them as
// values, and others only because code that can run any method of what it is
// passed is passed a value that has them.
package held

import (
	"fmt"
	"text/tabwriter"
)

func Printed(w *tabwriter.Writer) string { return fmt.Sprint(w) } // want `Printed: through \(\*text/tabwriter\.Writer\)\.Flush held, \(\*text/tabwriter\.Writer\)\.Init held, \(\*text/tabwriter\.Writer\)\.Write held among others`

// Outer reaches them as Printed does, whose own failures it takes.
func Outer(w *tabwriter.Writer) string { return Printed(w) } // want `Outer: through \(\*text/tabwriter\.Writer\)\.Flush held, .*`

func Called(w *tabwriter.Writer) error { return w.Flush() } // want `Called: through \(\*text/tabwriter\.Writer\)\.Flush alone`

func Taken(w *tabwriter.Writer) func() error { return w.Flush } // want `Taken: through \(\*text/tabwriter\.Writer\)\.Flush alone`

// Both lists Flush once for each way it reaches it.
func Both(w *tabwriter.Writer) (string, error) { return fmt.Sprint(w), w.Flush() } // want `Both: through \(\*text/tabwriter\.Writer\)\.Flush, \(\*text/tabwriter\.Writer\)\.Flush held, \(\*text/tabwriter\.Writer\)\.Init held, .*`
