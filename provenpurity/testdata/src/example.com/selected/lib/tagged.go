//go:build !provenpurityomit

package lib

const WordSize = 8

type Handle struct{ N int }

func Separator() string { return "/" } // want `Separator: proven`

func (p Plain) Tagged() int { return p.N } // want `Tagged: proven`
