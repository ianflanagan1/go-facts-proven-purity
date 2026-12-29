// Package clock declares a type with a method that reads the clock.
package clock

import "time"

type Clock struct{ Zone string }

func (c *Clock) Now() int64 { return time.Now().Unix() } // want `Now: fails mutable-ambient-read`

type Nower interface{ Now() int64 }
