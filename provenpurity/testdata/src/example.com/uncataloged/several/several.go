// Package several has global initialization code that fails through two
// functions of the standard library that the operation-catalog has no
// entry for, and through one it has.
package several

import (
	"runtime"
	"time"
)

var sum int64

func init() { sum = int64(runtime.NumGoroutine()) + int64(runtime.NumCPU()) + time.Now().Unix() } // want `init: no verdict`

func Sum() int64 { return sum } // want `Sum: through runtime\.NumCPU, runtime\.NumGoroutine among others`

func Add(a, b int) int { return a + b } // want `Add: through nothing`
