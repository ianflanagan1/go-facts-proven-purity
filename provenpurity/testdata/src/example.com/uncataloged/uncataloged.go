// Package uncataloged calls functions of the standard library that the
// operation-catalog has no entry for, which the check judges by their
// bodies.
package uncataloged

import (
	"runtime"
	"syscall"
	"time"

	"example.com/uncataloged/lib"
)

func Direct() int { return runtime.NumGoroutine() } // want `Direct: through runtime\.NumGoroutine alone`

func Indirect() int { return Direct() } // want `Indirect: through runtime\.NumGoroutine alone`

func Imported() int { return lib.Roll() } // want `Imported: through runtime\.NumCPU alone`

func NoBody() int { return syscall.Getpagesize() } // want `NoBody: through syscall\.Getpagesize alone`

func Cataloged() int64 { return time.Now().Unix() } // want `Cataloged: through nothing`

func Own(p *int) { *p = 1 } // want `Own: through nothing`

func Proven(a, b int) int { return a + b } // want `Proven: through nothing`

// Two fails through two functions the catalog has no entry for.
func Two() int { return runtime.NumGoroutine() + runtime.NumCPU() } // want `Two: through runtime\.NumCPU, runtime\.NumGoroutine alone`

// Outer reaches both through Two, whose failures of one aspect it takes as
// one failure, which names both.
func Outer() int { return Two() } // want `Outer: through runtime\.NumCPU, runtime\.NumGoroutine alone`

func now() int64 { return time.Now().Unix() } // want `now: through nothing`

func later() int64 { return now() } // want `later: through nothing`

// Mixed fails through a function the catalog has no entry for and, further
// from it, through one the catalog has.
func Mixed() int64 { return int64(runtime.NumGoroutine()) + later() } // want `Mixed: through runtime\.NumGoroutine among others`

func Wrapped() int64 { return Mixed() } // want `Wrapped: through runtime\.NumGoroutine among others`

// Far takes Wrapped's failures of one aspect as two: those that go through
// a function the catalog has no entry for, and those that don't. So an
// entry for runtime.NumGoroutine isn't taken to be all that Far lacks.
func Far() int64 { return Wrapped() } // want `Far: through runtime\.NumGoroutine among others`
