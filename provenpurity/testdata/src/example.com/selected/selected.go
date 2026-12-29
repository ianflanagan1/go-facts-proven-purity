package selected

func Calls() string { return separator() } // want `Calls: fails mutable-ambient-read`

func Takes() func() string { return separator } // want `Takes: fails mutable-ambient-read`

func ReadsVariable() int { return limit } // want `ReadsVariable: fails mutable-ambient-read`

func ReadsConstant() int { return wordSize } // want `ReadsConstant: fails mutable-ambient-read`

func NamesTypeInBody() int { return handle{N: 1}.N } // want `NamesTypeInBody: fails mutable-ambient-read`

func NamesTypeInSignature(h handle) int { return h.N } // want `NamesTypeInSignature: fails mutable-ambient-read`

func InLiteral() func() string { // want `InLiteral: fails mutable-ambient-read`
	return func() string { return separator() }
}

func Indirect() string { return Calls() } // want `Indirect: fails mutable-ambient-read`

func Unrelated(a, b int) int { return a + b } // want `Unrelated: proven`

const doubled = wordSize * 2

func ReadsDerivedConstant() int { return doubled } // want `ReadsDerivedConstant: fails mutable-ambient-read`

const quadrupled = doubled * 2

func ReadsTwiceDerivedConstant() int { return quadrupled } // want `ReadsTwiceDerivedConstant: fails mutable-ambient-read`

const (
	first = wordSize + iota
	second
)

func ReadsRepeatedConstant() int { return second } // want `ReadsRepeatedConstant: fails mutable-ambient-read`

type table [wordSize]int

func NamesDerivedType(t table) int { return t[0] } // want `NamesDerivedType: fails mutable-ambient-read`

type wrapper struct{ H handle }

func NamesWrapper(w wrapper) int { return 1 } // want `NamesWrapper: fails mutable-ambient-read`

var held handle

func ReadsHeld() int { return held.N } // want `ReadsHeld: fails mutable-ambient-read`

type plain struct{ N int }

func (p plain) Value() int { return p.N } // want `Value: proven`

func Builds() int { return plain{N: 1}.N } // want `Builds: proven`

func Boxes() any { return plain{N: 1} } // want `Boxes: fails mutable-ambient-read`

func CallsLegacy() int { return legacy() } // want `CallsLegacy: fails mutable-ambient-read`
