// Package user loads packages whose global initialization code is impure,
// or builds values with impure methods.
package user

import (
	"example.com/loaded/clock"
	"example.com/loaded/dirty"
	"example.com/loaded/registry"
	"example.com/loaded/variables"
)

func G() int { return dirty.F() } // want `G: proven`

func H() int { return 2 } // want `H: proven`

func Start() int64 { return dirty.Start() } // want `Start: fails mutable-ambient-read`

func Adds(a int) int { return variables.Add(a, a) } // want `Adds: proven`

// Each of these runs a method that reads the clock through an interface, on
// what another package's variable holds.

func ThroughPointer() int64 { // want `ThroughPointer: fails .*`
	var n clock.Nower = variables.Pointer()
	return n.Now()
}

func ThroughUninitialized() int64 { // want `ThroughUninitialized: fails .*`
	var n clock.Nower = variables.Uninitialized()
	return n.Now()
}

func ThroughNil() int64 { // want `ThroughNil: fails .*`
	var n clock.Nower = variables.Nil()
	return n.Now()
}

func ThroughInterface() int64 { return variables.Interface().Now() } // want `ThroughInterface: fails .*`

func ThroughExported() int64 { // want `ThroughExported: fails .*`
	var n clock.Nower = &variables.Exported
	return n.Now()
}

func ThroughFunction() int64 { return variables.MethodValue()() } // want `ThroughFunction: fails .*`

func ThroughFilled() int64 { // want `ThroughFilled: fails .*`
	var n clock.Nower
	variables.Fill(&n)
	return n.Now()
}

func ThroughRegistry() int64 { return registry.First().Now() } // want `ThroughRegistry: fails .*`
