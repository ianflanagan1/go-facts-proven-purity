// Package yielded passes function literals to functions that change, or read
// the identity of, what a call of one gives.
package yielded

type T struct{ N int }

func (t *T) Inc() { t.N++ } // want `Inc: fails argument-changing\(this\)`

func change(f func() *T) { f().Inc() } // want `change: fails argument-changing\(f\)`

func Changed(t *T) { // want `Changed: fails argument-changing\(t\)`
	change(func() *T { return t })
}

func changeInner(f func() func() *T) { change(f()) } // want `changeInner: fails argument-changing\(f\).*`

func ChangedInner(t *T) { // want `ChangedInner: fails argument-changing\(t\).*`
	changeInner(func() func() *T { return func() *T { return t } })
}

type getter struct{ Get func() *T }

func changeHeld(g getter) { change(g.Get) } // want `changeHeld: fails argument-changing\(g\)`

func ChangedHeld(t *T) { // want `ChangedHeld: fails argument-changing\(t\)`
	changeHeld(getter{Get: func() *T { return t }})
}

func setAndChange(set func(*T), get func() *T, t *T) { // want `setAndChange: fails argument-changing\(get\).*`
	set(t)
	get().Inc()
}

func ChangedLater(t *T) { // want `ChangedLater: fails argument-changing\(t\)`
	var last *T
	setAndChange(func(x *T) { last = x }, func() *T { return last }, t)
}

func same(f func() *T, u *T) bool { return f() == u } // want `same: fails identity-reading\(f\), identity-reading\(u\).*`

func Compared(t, u *T) bool { // want `Compared: fails identity-reading\(t\), identity-reading\(u\)`
	return same(func() *T { return t }, u)
}

func ChangedOwn() int { // want `ChangedOwn: proven`
	own := &T{N: 0}
	change(func() *T { return own })
	return own.N
}

func read(f func() *T) int { return f().N } // want `read: proven; runs code through f`

func Read(t *T) int { // want `Read: proven`
	return read(func() *T { return t })
}
