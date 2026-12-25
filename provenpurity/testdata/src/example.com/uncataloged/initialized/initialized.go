// Package initialized has global initialization code that calls a function
// of the standard library that the operation-catalog has no entry for.
package initialized

import "runtime"

var seed = runtime.NumGoroutine()

func Seed() int { return seed } // want `Seed: through runtime\.NumGoroutine alone`

func Add(a, b int) int { return a + b } // want `Add: through nothing`
