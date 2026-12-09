// Package lib is a package outside the standard library that another
// imports.
package lib

import "math/rand"

func Roll() int { return rand.Intn(6) } // want `Roll: through math/rand\.Intn alone`
