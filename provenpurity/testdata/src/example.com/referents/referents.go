// Package referents states that an operation of the syntax or a
// predeclared function changes, or reads the identity of, only what its
// operand is: a callee given a variable can change what the variable
// reaches, but only an assignment of the variable, or a pointer to it, can
// change which value it is.
package referents

type T struct{ X int }

type holder struct{ P *T }

func put(h *holder, p *T) { h.P = p } // want `put: fails argument-changing\(h\)`

func setPtr(pp **T, p *T) { *pp = p } // want `setPtr: fails argument-changing\(pp\)`

// What the code changes is a new array or value that only holds what a
// parameter reaches.

func AppendsHolding(p *T) []*T { // want `AppendsHolding: proven`
	out := make([]*T, 0, 1)
	out = append(out, p)
	return out
}

func WritesHolding(p *T) []*T { // want `WritesHolding: proven`
	out := make([]*T, 1)
	out[0] = p
	return out
}

// What the code changes can be what a parameter is, or what it reaches.

func Resliced(s []int) { // want `Resliced: fails argument-changing\(s\)`
	t := s[1:]
	t[0] = 1
}

func AppendedInPlace(s []int) []int { // want `AppendedInPlace: fails argument-changing\(s\)`
	t := append(s[:0], 1)
	t[0] = 2
	return t
}

func Reached(p *T) { // want `Reached: fails argument-changing\(p\)`
	h := &holder{P: nil}
	put(h, p)
	h.P.X = 1
}

func SetThroughPointer(p *T) { // want `SetThroughPointer: fails argument-changing\(p\)`
	var q *T
	setPtr(&q, p)
	q.X = 1
}

func SetInClosure(p *T) { // want `SetInClosure: fails argument-changing\(p\)`
	var q *T
	set := func() { q = p }
	set()
	q.X = 1
}

type list []*T

func (l *list) use(s []*T) { *l = s } // want `use: fails argument-changing\(this\)`

func SetByPointerMethod(s []*T) { // want `SetByPointerMethod: fails argument-changing\(s\)`
	var l list
	l.use(s)
	l[0] = nil
}
