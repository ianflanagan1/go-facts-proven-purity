package user

import "example.com/loaded/dirty"

func G() int { return dirty.F() } // want `G: fails ambient-read`

func H() int { return 2 } // want `H: fails ambient-read`
