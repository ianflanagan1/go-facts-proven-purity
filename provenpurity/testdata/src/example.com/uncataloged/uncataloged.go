// Package uncataloged calls functions of the standard library that the
// operation-catalog has no entry for, which the check judges by their
// bodies.
package uncataloged

import (
	"math/rand"
	"sync/atomic"
	"time"

	"example.com/uncataloged/lib"
)

func Direct() int { return rand.Int() } // want `Direct: through math/rand\.Int alone`

func Indirect() int { return Direct() } // want `Indirect: through math/rand\.Int alone`

func Imported() int { return lib.Roll() } // want `Imported: through math/rand\.Intn alone`

func NoBody(p *int64) int64 { return atomic.AddInt64(p, 1) } // want `NoBody: through sync/atomic\.AddInt64 alone`

func Cataloged() int64 { return time.Now().Unix() } // want `Cataloged: through nothing`

func Own(p *int) { *p = 1 } // want `Own: through nothing`

func Proven(a, b int) int { return a + b } // want `Proven: through nothing`

// Two fails through two functions the catalog has no entry for.
func Two() int { return rand.Int() + rand.Intn(6) } // want `Two: through math/rand\.Int, math/rand\.Intn alone`

// Outer reaches both through Two, whose failures of one aspect it takes as
// one failure, which names both.
func Outer() int { return Two() } // want `Outer: through math/rand\.Int, math/rand\.Intn alone`

func now() int64 { return time.Now().Unix() } // want `now: through nothing`

func later() int64 { return now() } // want `later: through nothing`

// Mixed fails through a function the catalog has no entry for and, further
// from it, through one the catalog has.
func Mixed() int64 { return int64(rand.Int()) + later() } // want `Mixed: through math/rand\.Int among others`

func Wrapped() int64 { return Mixed() } // want `Wrapped: through math/rand\.Int among others`

// Far takes Wrapped's failures of one aspect as two: those that go through
// a function the catalog has no entry for, and those that don't. So an
// entry for math/rand.Int isn't taken to be all that Far lacks.
func Far() int64 { return Wrapped() } // want `Far: through math/rand\.Int among others`
