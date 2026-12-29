// Package user changes what another package's variables hold, through what
// that package's functions return.
package user

import "example.com/globals/returned"

func Change() { returned.Direct().N = 3 } // want `Change: fails mutable-ambient-read`

func pass() *returned.Table { return returned.Direct() } // want `pass: fails mutable-ambient-read`

func ChangePassed() { pass().N = 3 } // want `ChangePassed: fails mutable-ambient-read`

// kept holds what another package's variable holds.
var kept = returned.Direct()

func ReadKept() int { return kept.N } // want `ReadKept: fails mutable-ambient-read`

func ChangeFresh() int { // want `ChangeFresh: proven`
	t := returned.Fresh()
	t.N = 3
	return t.N
}
