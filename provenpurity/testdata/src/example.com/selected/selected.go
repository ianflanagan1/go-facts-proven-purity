package selected

func Calls() string { return separator() } // want `Calls: fails ambient-read`

func Takes() func() string { return separator } // want `Takes: fails ambient-read`

func ReadsVariable() int { return limit } // want `ReadsVariable: fails ambient-read`

func ReadsConstant() int { return wordSize } // want `ReadsConstant: fails ambient-read`

func NamesTypeInBody() int { return handle{N: 1}.N } // want `NamesTypeInBody: fails ambient-read`

func NamesTypeInSignature(h handle) int { return h.N } // want `NamesTypeInSignature: fails ambient-read`

func InLiteral() func() string { // want `InLiteral: fails ambient-read`
	return func() string { return separator() }
}

func Indirect() string { return Calls() } // want `Indirect: fails ambient-read`

func Unrelated(a, b int) int { return a + b } // want `Unrelated: proven`

const doubled = wordSize * 2

func ReadsDerivedConstant() int { return doubled } // want `ReadsDerivedConstant: fails ambient-read`

const quadrupled = doubled * 2

func ReadsTwiceDerivedConstant() int { return quadrupled } // want `ReadsTwiceDerivedConstant: fails ambient-read`

const (
	first = wordSize + iota
	second
)

func ReadsRepeatedConstant() int { return second } // want `ReadsRepeatedConstant: fails ambient-read`

type table [wordSize]int

func NamesDerivedType(t table) int { return t[0] } // want `NamesDerivedType: fails ambient-read`

type wrapper struct{ H handle }

func NamesWrapper(w wrapper) int { return 1 } // want `NamesWrapper: fails ambient-read`

var held handle

func ReadsHeld() int { return held.N } // want `ReadsHeld: fails ambient-read`

type plain struct{ N int }

func (p plain) Value() int { return p.N } // want `Value: proven`

func Builds() int { return plain{N: 1}.N } // want `Builds: proven`

func Boxes() any { return plain{N: 1} } // want `Boxes: fails ambient-read`

func CallsLegacy() int { return legacy() } // want `CallsLegacy: fails ambient-read`
