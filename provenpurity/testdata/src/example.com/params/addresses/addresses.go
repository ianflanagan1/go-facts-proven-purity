// Package addresses changes what a parameter is bound to through the address
// of a part of it.
package addresses

type level int

func (l *level) raise() { *l++ } // want `raise: fails argument-changing\(this\)`

func (l *level) get() int { return int(*l) } // want `get: proven`

type box struct {
	N      int
	Level  level
	Levels [2]level
	Inner  *box
}

func Field(b *box) { // want `Field: fails argument-changing\(b\)`
	p := &b.N
	*p = 3
}

func InnerField(b box) { // want `InnerField: fails argument-changing\(b\)`
	p := &b.Inner.N
	*p = 3
}

func Method(b *box) { b.Level.raise() } // want `Method: fails argument-changing\(b\)`

func ElementMethod(ls []level) { ls[0].raise() } // want `ElementMethod: fails argument-changing\(ls\)`

func Element(ns []int) { // want `Element: fails argument-changing\(ns\)`
	p := &ns[1]
	*p = 1
}

func ArrayElement(a *[3]int) { // want `ArrayElement: fails argument-changing\(a\)`
	p := &a[1]
	*p = 1
}

func SliceOfArray(b *box) { // want `SliceOfArray: fails argument-changing\(b\)`
	s := b.Levels[:]
	s[0] = 1
}

func Dereference(n *int) { // want `Dereference: fails argument-changing\(n\)`
	p := &*n
	*p = 1
}

func set(p *int) { *p = 2 } // want `set: fails argument-changing\(p\)`

func Passed(b *box) { set(&b.N) } // want `Passed: fails argument-changing\(b\)`

func Compared(b *box, p *int) bool { return &b.N == p } // want `Compared: fails identity-reading\(b\), identity-reading\(p\)`

// Taking an address, or calling a method on one, changes nothing itself.

func Reads(b *box) int { // want `Reads: proven`
	p := &b.N
	return *p + b.Level.get()
}

// The address of a part of a local variable, or of a parameter passed by
// value, is of a copy.

func Copies(b box, from *box) int { // want `Copies: proven`
	p := &b.N
	*p = 3
	b.Level.raise()
	local := from.Levels
	s := local[:]
	s[0] = 1
	return b.N
}
