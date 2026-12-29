// Package letout lets what its package-level variables hold out to code
// that can change it, by each way but returning it.
package letout

import (
	"sort"

	"example.com/globals/letout/other"
)

type table struct{ N int }

func (t *table) get() int { return t.N } // want `get: proven`

type holder struct{ Table *table }

var stored = &table{N: 1}

func Store(h *holder) { h.Table = stored } // want `Store: fails mutable-ambient-read, argument-changing\(h\)`

func ReadStored() int { return stored.N } // want `ReadStored: fails mutable-ambient-read`

var storedLocally = &table{N: 1}

func StoreLocally() *holder { // want `StoreLocally: fails mutable-ambient-read`
	a := &holder{Table: nil}
	b := a
	b.Table = storedLocally
	return a
}

func ReadStoredLocally() int { return storedLocally.N } // want `ReadStoredLocally: fails mutable-ambient-read`

var keeper *table

var saved = &table{N: 1}

func Save() { keeper = saved } // want `Save: fails mutable-ambient-read, ambient-write`

func ChangeKeeper() { keeper.N = 2 } // want `ChangeKeeper: fails mutable-ambient-read, ambient-write`

func ReadSaved() int { return saved.N } // want `ReadSaved: fails mutable-ambient-read`

var abroad = &other.Table{N: 1}

func SaveAbroad() { other.Keeper = abroad } // want `SaveAbroad: fails mutable-ambient-read, ambient-write`

func ReadAbroad() int { return abroad.N } // want `ReadAbroad: fails mutable-ambient-read`

var sent = &table{N: 1}

func Send(c chan<- *table) { c <- sent } // want `Send: fails .*mutable-ambient-read.*`

func ReadSent() int { return sent.N } // want `ReadSent: fails mutable-ambient-read`

var thrown = &table{N: 1}

func Throw() { panic(thrown) } // want `Throw: fails mutable-ambient-read.*`

func ReadThrown() int { return thrown.N } // want `ReadThrown: fails mutable-ambient-read`

var called = &table{N: 1}

func With(f func(*table)) { f(called) } // want `With: fails mutable-ambient-read`

func ReadCalled() int { return called.N } // want `ReadCalled: fails mutable-ambient-read`

var yielded = []*table{{N: 1}}

func All() func(yield func(*table) bool) { // want `All: fails mutable-ambient-read`
	return func(yield func(*table) bool) {
		for _, t := range yielded {
			if !yield(t) {
				return
			}
		}
	}
}

func ReadYielded() int { return yielded[0].N } // want `ReadYielded: fails mutable-ambient-read`

var appended = &table{N: 1}

func Append(ts []*table) int { return len(append(ts, appended)) } // want `Append: fails mutable-ambient-read, argument-changing\(ts\)`

func ReadAppended() int { return appended.N } // want `ReadAppended: fails mutable-ambient-read`

var copied = []*table{{N: 1}}

func Copy(ts []*table) { copy(ts, copied) } // want `Copy: fails mutable-ambient-read, argument-changing\(ts\)`

func ReadCopied() int { return copied[0].N } // want `ReadCopied: fails mutable-ambient-read`

var filled = &table{N: 1}

func fill(h *holder, t *table) { h.Table = t } // want `fill: fails argument-changing\(h\)`

func Fill(h *holder) { fill(h, filled) } // want `Fill: fails mutable-ambient-read, ambient-write, argument-changing\(h\)`

func ReadFilled() int { return filled.N } // want `ReadFilled: fails mutable-ambient-read`

var registered = &table{N: 1}

var registry []*table

func register(t *table) { registry = append(registry, t) } // want `register: fails .*ambient-write.*`

func Register() { register(registered) } // want `Register: fails .*ambient-write.*`

func ReadRegistered() int { return registered.N } // want `ReadRegistered: fails mutable-ambient-read`

var sorted = []int{2, 1}

func Sort() { sort.Sort(sort.IntSlice(sorted)) } // want `Sort: fails .*ambient-write.*`

func ReadSorted() int { return sorted[0] } // want `ReadSorted: fails mutable-ambient-read`

type runner interface{ Run() }

type counter struct{ n int }

func (c *counter) Run() { c.n++ } // want `Run: fails argument-changing\(this\)`

var ran runner = &counter{n: 1}

func RunIt() { ran.Run() } // want `RunIt: fails .*ambient-write.*`

func ReadRan() bool { // want `ReadRan: fails mutable-ambient-read`
	c, ok := ran.(*counter)
	return ok && c.n == 1
}

var bound = &table{N: 1}

func Bound() func() int { return bound.get } // want `Bound: fails mutable-ambient-read`

func ReadBound() int { return bound.N } // want `ReadBound: fails mutable-ambient-read`

// Two variables can hold one value from initialization on.

var original = &table{N: 1}

var alias = original

func ChangeAlias() { alias.N = 2 } // want `ChangeAlias: fails mutable-ambient-read, ambient-write`

func ReadOriginal() int { return original.N } // want `ReadOriginal: fails mutable-ambient-read`

var listed = &table{N: 1}

var list = map[string]*table{}

func init() { list["a"] = listed } // want `init: no verdict`

func ChangeList() { list["a"].N = 2 } // want `ChangeList: fails mutable-ambient-read, ambient-write`

func ReadListed() int { return listed.N } // want `ReadListed: fails mutable-ambient-read`

var hidden = &table{N: 1}

// Shown holds what hidden does, for any package to change.
var Shown = holder{Table: hidden}

func ReadHidden() int { return hidden.N } // want `ReadHidden: fails mutable-ambient-read`

var pointee = 1

var pointer = &pointee

func ChangePointee() { *pointer = 2 } // want `ChangePointee: fails mutable-ambient-read, ambient-write`

func ReadPointee() int { return pointee } // want `ReadPointee: fails mutable-ambient-read`

// What stays inside the function, or goes only to code that lets nothing
// out, isn't let out.

var inside = &table{N: 1}

var limits = []int{1, 2}

func sum(ns []int) int { // want `sum: proven`
	total := 0
	for _, n := range ns {
		total += n
	}
	return total
}

func Inside() int { // want `Inside: proven`
	h := holder{Table: inside}
	t := h.Table
	read := func(t *table) int { return t.N }
	return t.N + inside.get() + read(t) + sum(limits)
}

func apply(t *table, f func(*table) int) int { return f(t) } // want `apply: proven`

func Applied() int { // want `Applied: proven`
	return apply(inside, func(t *table) int { return t.N })
}

func ReadInside() int { return inside.N + limits[0] } // want `ReadInside: proven`

var one = &table{N: 1}

var both = []*table{one}

func ReadBoth() int { return both[0].N + one.N } // want `ReadBoth: proven`

// A call can give append or copy all its arguments.

var givenToAppend = &table{N: 1}

func sliceAndElement(to []*table, element *table) ([]*table, *table) { return to, element } // want `sliceAndElement: proven`

func AppendGiven(to []*table) { _ = append(sliceAndElement(to, givenToAppend)) } // want `AppendGiven: fails mutable-ambient-read, .*argument-changing\(to\).*`

func ReadGivenToAppend() int { return givenToAppend.N } // want `ReadGivenToAppend: fails mutable-ambient-read`
