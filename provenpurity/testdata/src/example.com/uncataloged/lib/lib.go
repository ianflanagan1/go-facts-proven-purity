// Package lib is a package outside the standard library that another
// imports.
package lib

import "runtime"

func Roll() int { return runtime.NumCPU() } // want `Roll: through runtime\.NumCPU alone`
