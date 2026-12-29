// Package other declares a variable that other packages assign.
package other

type Table struct{ N int }

var Keeper *Table

func Change() { Keeper.N = 2 } // want `Change: fails mutable-ambient-read, ambient-write`
