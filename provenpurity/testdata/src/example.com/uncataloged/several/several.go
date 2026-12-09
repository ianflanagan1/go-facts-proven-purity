// Package several has global initialization code that fails through two
// functions of the standard library that the operation-catalog has no
// entry for, and through one it has.
package several

import (
	"math/rand"
	"time"
)

var seed = rand.Int()

var roll = rand.Intn(6)

var started = time.Now()

func Add(a, b int) int { return a + b } // want `Add: through math/rand\.Int, math/rand\.Intn among others`
