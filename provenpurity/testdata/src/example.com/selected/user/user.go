package user

import "example.com/selected/lib"

func Calls() string { return lib.Separator() } // want `Calls: fails mutable-ambient-read`

func ReadsConstant() int { return lib.WordSize } // want `ReadsConstant: fails mutable-ambient-read`

func ReadsDerivedConstant() int { return lib.Doubled } // want `ReadsDerivedConstant: fails mutable-ambient-read`

func NamesType(h lib.Handle) int { return h.N } // want `NamesType: fails mutable-ambient-read`

func Builds() int { return lib.Plain{N: 1}.N } // want `Builds: proven`

func Boxes() any { return lib.Plain{N: 1} } // want `Boxes: fails mutable-ambient-read`

func CallsFree() int { return lib.Free() } // want `CallsFree: proven`
