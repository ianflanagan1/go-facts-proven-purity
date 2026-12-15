// Package forwarded calls interfaces whose values forward the call to what
// they hold, of a type that has too few methods to be such a value itself.
package forwarded

type T struct{ N int }

func (t *T) Inc() { t.N++ } // want `Inc: fails argument-changing\(this\)`

type incer interface{ Inc() }

type fooer interface{ Foo() }

type both interface {
	Inc()
	Foo()
}

// Holder has Inc from what it embeds.
type Holder struct{ incer }

func (Holder) Foo() {} // want `Foo: proven`

func Assigned(h Holder, t *T) { // want `Assigned: fails argument-changing\(h\), argument-changing\(t\).*`
	h.incer = t
	var b both = h
	b.Inc()
}

func Built(t *T) { // want `Built: fails argument-changing\(t\).*`
	var b both = Holder{t}
	b.Inc()
}

func Declared(t *T) { // want `Declared: fails argument-changing\(t\).*`
	var h Holder
	h.incer = t
	var b both = h
	b.Inc()
}

func NewBoth(i incer) both { return Holder{i} } // want `NewBoth: proven.*`

func BuiltByCallee(t *T) { NewBoth(t).Inc() } // want `BuiltByCallee: fails argument-changing\(t\).*`

func CallBoth(b both) { b.Inc() } // want `CallBoth: proven; runs code through b`

func Passed(t *T) { // want `Passed: fails argument-changing\(t\).*`
	var b both = Holder{t}
	CallBoth(b)
}

func Bound(t *T) func() { // want `Bound: fails argument-changing\(t\).*`
	var b both = Holder{t}
	return b.Inc
}

type Outer struct{ both }

func (Outer) Bar() {} // want `Bar: proven`

type all interface {
	both
	Bar()
}

func Twice(t *T) { // want `Twice: fails argument-changing\(t\).*`
	var a all = Outer{Holder{t}}
	a.Inc()
}

// Caller calls what it holds in a method of another name.
type Caller struct{ Held incer }

func (c Caller) Foo() { c.Held.Inc() } // want `Foo: proven; runs code through this`

func AssignedToCaller(c Caller, t *T) { // want `AssignedToCaller: fails argument-changing\(c\), argument-changing\(t\).*`
	c.Held = t
	var f fooer = c
	f.Foo()
}

func DeclaredCaller(t *T) { // want `DeclaredCaller: fails argument-changing\(t\).*`
	var c Caller
	c.Held = t
	var f fooer = c
	f.Foo()
}

// What a value holds that has no method of the interface's, or one of
// another type, can't be what the call is forwarded to.

type Other struct{ N int }

func (o *Other) Set() { o.N = 1 } // want `Set: fails argument-changing\(this\)`

func (o *Other) Foo(n int) { o.N = n } // want `Foo: fails argument-changing\(this\)`

type Keeper struct{ Kept *Other }

func (Keeper) Inc() {} // want `Inc: proven`

func (Keeper) Foo() {} // want `Foo: proven`

func Kept(o *Other) { // want `Kept: proven`
	var b both = Keeper{o}
	b.Foo()
}

// A holder carries what it holds to code that asks for another interface.

func Asserts(f fooer) { // want `Asserts: proven; runs code through f`
	if i, ok := f.(incer); ok {
		i.Inc()
	}
}

func Asserted(t *T) { // want `Asserted: fails argument-changing\(t\).*`
	var f fooer = Holder{t}
	Asserts(f)
}
