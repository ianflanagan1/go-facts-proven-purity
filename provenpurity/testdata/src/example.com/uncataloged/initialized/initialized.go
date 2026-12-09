// Package initialized has global initialization code that calls a function
// of the standard library that the operation-catalog has no entry for.
package initialized

import "math/rand"

var seed = rand.Int()

func Seed() int { return seed } // want `Seed: through math/rand\.Int alone`

func Add(a, b int) int { return a + b } // want `Add: through math/rand\.Int alone`
