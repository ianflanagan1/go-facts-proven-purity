// Package shared stores a parameter in storage the function builds, through
// one of the names the code has for that storage, and changes what the
// parameter is bound to through another.
package shared

type inner struct{ N int }

type outer struct {
	T *inner
	N int
}

type cell struct{ T *inner }

func (c *cell) set(p *inner) { c.T = p } // want `set: fails argument-changing\(this\)`

func link(o *outer, p *inner) { o.T = p } // want `link: fails argument-changing\(o\)`

func same(o *outer) *outer { return o } // want `same: proven`

func setter(o *outer) func(*inner) { // want `setter: fails argument-changing\(o\)`
	return func(p *inner) { o.T = p }
}

func getter(o *outer) func() *outer { // want `getter: proven`
	return func() *outer { return o }
}

func fill(o *outer, f func() *inner) { o.T = f() } // want `fill: fails argument-changing\(o\); runs code through f`

func build(f func() *inner) *outer { return &outer{T: f(), N: 0} } // want `build: proven; runs code through f`

// Two names for one pointer, slice, map or variable.

func Pointer(p *inner) { // want `Pointer: fails argument-changing\(p\)`
	a := &outer{T: nil, N: 0}
	b := a
	b.T = p
	a.T.N = 1
}

func New(p *inner) { // want `New: fails argument-changing\(p\)`
	a := new(outer)
	b := a
	b.T = p
	a.T.N = 1
}

func Slice(p *inner) { // want `Slice: fails argument-changing\(p\)`
	a := make([]*inner, 1)
	b := a
	b[0] = p
	a[0].N = 1
}

func SliceOfSlices(p *inner) { // want `SliceOfSlices: fails argument-changing\(p\)`
	a := [][]*inner{{nil}}
	b := a[0]
	b[0] = p
	a[0][0].N = 1
}

func Map(p *inner) { // want `Map: fails argument-changing\(p\)`
	a := map[int]*inner{}
	b := a
	b[0] = p
	a[0].N = 1
}

func MapKey(p *inner) { // want `MapKey: fails mutable-ambient-read, argument-changing\(p\), identity-reading\(p\)`
	m := map[*inner]bool{}
	m[p] = true
	for k := range m {
		k.N = 1
	}
}

func MapLiteralKey(p *inner) { // want `MapLiteralKey: fails mutable-ambient-read, argument-changing\(p\)$`
	for k := range map[*inner]bool{p: true} {
		k.N = 1
	}
}

func MapKeyCounted(p *inner) { // want `MapKeyCounted: fails mutable-ambient-read, argument-changing\(p\), identity-reading\(p\)`
	m := map[*inner]int{}
	m[p]++
	for k := range m {
		k.N = 1
	}
}

func Channel(p *inner) { // want `Channel: fails mutable-ambient-read, ambient-write, argument-changing\(p\)`
	a := make(chan *inner, 1)
	b := a
	b <- p
	(<-a).N = 1
}

func Address(p *inner) { // want `Address: fails argument-changing\(p\)`
	var a outer
	b := &a
	b.T = p
	a.T.N = 1
}

func AddressOfPointer(p *inner) { // want `AddressOfPointer: fails argument-changing\(p\)`
	a := &inner{N: 0}
	b := &a
	*b = p
	a.N = 1
}

func SliceOfArray(p *inner) { // want `SliceOfArray: fails argument-changing\(p\)`
	var a [1]*inner
	b := a[:]
	b[0] = p
	a[0].N = 1
}

func Ranged(p *inner) { // want `Ranged: fails argument-changing\(p\)`
	a := []*outer{{T: nil, N: 0}}
	for _, b := range a {
		b.T = p
	}
	a[0].T.N = 1
}

func Interface(p *inner) { // want `Interface: fails argument-changing\(p\)`
	a := &outer{T: nil, N: 0}
	var b any = a
	b.(*outer).T = p
	a.T.N = 1
}

func TypeSwitch(p *inner) { // want `TypeSwitch: fails argument-changing\(p\)`
	a := &outer{T: nil, N: 0}
	var i any = a
	switch b := i.(type) {
	case *outer:
		b.T = p
	}
	a.T.N = 1
}

func Field(p *inner) { // want `Field: fails argument-changing\(p\)`
	a := &outer{T: nil, N: 0}
	b := struct{ O *outer }{a}
	b.O.T = p
	a.T.N = 1
}

func Held(p *inner) { // want `Held: fails argument-changing\(p\)`
	a := &outer{T: nil, N: 0}
	b := struct{ O *outer }{a}
	a.T = p
	b.O.T.N = 1
}

// A function literal or a call in between.

func Literal(p *inner) { // want `Literal: fails argument-changing\(p\)`
	a := &outer{T: nil, N: 0}
	func(b *outer) { b.T = p }(a)
	a.T.N = 1
}

func Captured(p *inner) { // want `Captured: fails argument-changing\(p\)`
	a := &outer{T: nil, N: 0}
	func() {
		b := a
		b.T = p
	}()
	a.T.N = 1
}

func Called(p *inner) { // want `Called: fails argument-changing\(p\)`
	a := &outer{T: nil, N: 0}
	b := a
	link(b, p)
	a.T.N = 1
}

func Method(p *inner) { // want `Method: fails argument-changing\(p\)`
	a := &cell{T: nil}
	b := a
	b.set(p)
	a.T.N = 1
}

func ThroughResult(p *inner) { // want `ThroughResult: fails argument-changing\(p\)`
	a := &outer{T: nil, N: 0}
	same(a).T = p
	a.T.N = 1
}

func ThroughSetter(p *inner) { // want `ThroughSetter: fails argument-changing\(p\), identity-reading\(p\)`
	a := &outer{T: nil, N: 0}
	b := setter(a)
	b(p)
	a.T.N = 1
}

func ThroughGetter(p *inner) { // want `ThroughGetter: fails argument-changing\(p\)`
	a := &outer{T: nil, N: 0}
	b := getter(a)
	b().T = p
	a.T.N = 1
}

func SuppliedToFill(p *inner) { // want `SuppliedToFill: fails argument-changing\(p\)`
	a := &outer{T: nil, N: 0}
	fill(a, func() *inner { return p })
	a.T.N = 1
}

func SuppliedToBuild(p *inner) { // want `SuppliedToBuild: fails argument-changing\(p\)`
	a := build(func() *inner { return p })
	a.T.N = 1
}

func Yielded(p *inner) { // want `Yielded: fails argument-changing\(p\)`
	for a := range func(yield func(*inner) bool) { yield(p) } {
		a.N = 1
	}
}

// Code the caller supplies can store what it captured.

func Lent(f func(*outer)) { // want `Lent: fails argument-changing\(f\); runs code through f`
	a := &outer{T: nil, N: 0}
	f(a)
	a.T.N = 1
}

// The array append writes in can be its slice's.

func Append(p *inner) { // want `Append: fails argument-changing\(p\)`
	a := make([]*inner, 1)
	b := append(a[:0], p)
	a[0].N = len(b)
}

func Copy(p *inner) { // want `Copy: fails argument-changing\(p\)`
	a := make([]*inner, 1)
	b := a
	copy(b, []*inner{p})
	a[0].N = 1
}

// What a parameter is bound to can hold another.

func Parameter(a *outer, p *inner) { // want `Parameter: fails argument-changing\(a\), argument-changing\(p\)`
	b := a
	b.T = p
	a.T.N = 1
}

// Changing storage the function builds changes nothing it holds.

func Builds(p *inner) *outer { // want `Builds: proven`
	a := &outer{T: nil, N: 0}
	a.T = p
	a.N = 1
	return a
}

func BuildsByTwoNames(p *inner) *outer { // want `BuildsByTwoNames: proven`
	a := outer{T: nil, N: 0}
	b := &a
	b.T = p
	b.N = 1
	n := &a.N
	*n = 2
	return b
}

func Collects(ps []*inner) []*inner { // want `Collects: proven`
	out := make([]*inner, 0, len(ps))
	for _, p := range ps {
		out = append(out, p)
	}
	out[0] = nil
	return out
}

func Fills(p *inner) map[string]*inner { // want `Fills: proven`
	m := map[string]*inner{}
	m["a"] = p
	m["b"] = nil
	return m
}

func Replaces(p *inner) *outer { // want `Replaces: proven`
	a := &outer{T: p, N: 0}
	b := a
	b.T = &inner{N: p.N}
	b.N = 1
	return a
}

func Apart(p *inner) int { // want `Apart: proven`
	a := &outer{T: nil, N: 0}
	b := &outer{T: &inner{N: 0}, N: 0}
	a.T = p
	b.T.N = 1
	return a.T.N
}
