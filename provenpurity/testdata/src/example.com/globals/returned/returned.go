// Package returned returns what its package-level variables hold, which
// code that calls it can then change.
package returned

type Table struct {
	N     int
	Names []string
}

func (t *Table) Bump() { t.N++ } // want `Bump: fails argument-changing\(this\)`

var direct = &Table{N: 1, Names: nil}

func Direct() *Table { return direct } // want `Direct: fails ambient-read`

func ChangeDirect() { // want `ChangeDirect: fails ambient-read`
	t := Direct()
	t.N = 2
}

func ReadDirect() int { return direct.N } // want `ReadDirect: fails ambient-read`

var chained = []Table{{N: 1, Names: nil}}

func inner() []Table { return chained } // want `inner: fails ambient-read`

func outer() *Table { return &inner()[0] } // want `outer: fails ambient-read`

func ChangeChained() { outer().Bump() } // want `ChangeChained: fails ambient-read`

func ReadChained() int { return chained[0].N } // want `ReadChained: fails ambient-read`

var named = map[string]int{"a": 1}

func Named() (m map[string]int, ok bool) { // want `Named: fails ambient-read`
	m, ok = named, true
	return
}

func ReadNamed() int { return named["a"] } // want `ReadNamed: fails ambient-read`

var address = 1

func Address() *int { return &address } // want `Address: fails ambient-read`

func ReadAddress() int { return address } // want `ReadAddress: fails ambient-read`

var captured = &Table{N: 1, Names: nil}

func Captured() func() *Table { return func() *Table { return captured } } // want `Captured: fails ambient-read`

func ReadCaptured() int { return captured.N } // want `ReadCaptured: fails ambient-read`

var part = Table{N: 1, Names: []string{"a"}}

func Part() Table { return part } // want `Part: fails ambient-read`

func ReadPart() string { return part.Names[0] } // want `ReadPart: fails ambient-read`

var through = &Table{N: 1, Names: nil}

func same(t *Table) *Table { return t } // want `same: proven`

func Through() *Table { return same(through) } // want `Through: fails ambient-read`

func ReadThrough() int { return through.N } // want `ReadThrough: fails ambient-read`

var held = &Table{N: 1, Names: nil}

type holder struct{ Table *Table }

func Held() holder { // want `Held: fails ambient-read`
	h := holder{Table: held}
	return h
}

func ReadHeld() int { return held.N } // want `ReadHeld: fails ambient-read`

// A copy that reaches nothing of what the variable holds lets nothing out.

var counts = map[string]int{"a": 1}

func Count(k string) int { return counts[k] } // want `Count: proven`

var names = []string{"a", "b"}

func Names() []string { return append([]string{}, names...) } // want `Names: proven`

func First() string { return names[0] } // want `First: proven`

// What a function builds anew is no variable's.

func Fresh() *Table { return &Table{N: len(counts), Names: nil} } // want `Fresh: proven`

func ChangesFresh() int { // want `ChangesFresh: proven`
	t := Fresh()
	t.N = 3
	return t.N
}
