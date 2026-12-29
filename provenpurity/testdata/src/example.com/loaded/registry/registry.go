// Package registry keeps what other packages hand it while they load.
package registry

import "example.com/loaded/clock"

var items []clock.Nower

func Register(n clock.Nower) { items = append(items, n) } // want `Register: fails mutable-ambient-read, ambient-write`

func First() clock.Nower { return items[0] } // want `First: fails mutable-ambient-read`

func Double(a int) int { return a * 2 } // want `Double: proven`
