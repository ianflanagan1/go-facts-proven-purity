//go:build !provenpurityomit

package selected

const wordSize = 8

var limit = 3

type handle struct{ N int }

func separator() string { return "/" } // want `separator: proven`

func (p plain) Tagged() int { return p.N } // want `Tagged: proven`

func callsItsNeighbour() string { return separator() } // want `callsItsNeighbour: fails mutable-ambient-read`
