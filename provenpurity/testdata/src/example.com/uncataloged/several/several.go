// Package several has global initialization code that fails through two
// functions of the standard library that the operation-catalog has no
// entry for, and through one it has.
package several

import (
	"math/rand"
	"time"
)

var sum int64

func init() { sum = int64(rand.Int()) + int64(rand.Intn(6)) + time.Now().Unix() } // want `init: no verdict`

func Sum() int64 { return sum } // want `Sum: through math/rand\.Int, math/rand\.Intn among others`

func Add(a, b int) int { return a + b } // want `Add: through nothing`
