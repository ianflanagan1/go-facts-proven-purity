// Package filled puts values into structs that other functions built, then
// calls the structs' methods through interfaces.
package filled

type T struct{ N int }

func (t *T) Inc() { t.N++ } // want `Inc: fails argument-changing\(this\)`

func (t *T) Get() int { return t.N } // want `Get: proven`

type incer interface{ Inc() }

type fooer interface{ Foo() }

type both interface {
	Inc()
	Foo()
}

type C struct{ P *T }

func (c C) Foo() { c.P.Inc() } // want `Foo: fails argument-changing\(this\)`

func newC() C { return C{nil} } // want `newC: proven`

func newPointer() *C { return &C{nil} } // want `newPointer: proven`

func Field(t *T) { // want `Field: fails argument-changing\(t\).*`
	c := newC()
	c.P = t
	var f fooer = c
	f.Foo()
}

func ThroughPointer(t *T) { // want `ThroughPointer: fails argument-changing\(t\).*`
	c := newPointer()
	c.P = t
	var f fooer = c
	f.Foo()
}

func fill(c *C, t *T) { c.P = t } // want `fill: fails argument-changing\(c\)`

func ByCallee(t *T) { // want `ByCallee: fails argument-changing\(t\).*`
	c := newC()
	fill(&c, t)
	var f fooer = c
	f.Foo()
}

type Outer struct{ Inner C }

func newOuter() Outer { return Outer{C{nil}} } // want `newOuter: proven`

func Nested(t *T) { // want `Nested: fails argument-changing\(t\).*`
	o := newOuter()
	o.Inner.P = t
	var f fooer = o.Inner
	f.Foo()
}

func newAny() any { return &C{nil} } // want `newAny: proven`

func ThroughAssertion(t *T) { // want `ThroughAssertion: fails argument-changing\(t\).*`
	a := newAny()
	a.(*C).P = t
	a.(fooer).Foo()
}

func asFooer(c C) fooer { return c } // want `asFooer: proven`

func ConvertedByCallee(t *T) { // want `ConvertedByCallee: fails argument-changing\(t\).*`
	c := newC()
	c.P = t
	asFooer(c).Foo()
}

func callFoo(f fooer) { f.Foo() } // want `callFoo: proven; runs code through f`

func Passed(t *T) { // want `Passed: fails argument-changing\(t\).*`
	c := newC()
	c.P = t
	var f fooer = c
	callFoo(f)
}

// Holder has Inc from what it embeds.
type Holder struct{ incer }

func (Holder) Foo() {} // want `Foo: proven`

func newHolder() Holder { return Holder{nil} } // want `newHolder: proven`

func Embedded(t *T) { // want `Embedded: fails argument-changing\(t\).*`
	h := newHolder()
	h.incer = t
	var b both = h
	b.Inc()
}

func newHolderPointer() *Holder { return &Holder{nil} } // want `newHolderPointer: proven`

func EmbeddedThroughPointer(t *T) { // want `EmbeddedThroughPointer: fails argument-changing\(t\).*`
	h := newHolderPointer()
	h.incer = t
	var b both = h
	b.Inc()
}

func callHolder(h *Holder) { h.Inc() } // want `callHolder: proven; runs code through h`

func PassedPointer(t *T) { // want `PassedPointer: fails argument-changing\(t\).*`
	h := newHolderPointer()
	h.incer = t
	callHolder(h)
}

// The function that fills a struct answers for its methods, as one that
// builds it with what it holds does, whoever calls them.

func Returned(t *T) fooer { // want `Returned: fails argument-changing\(t\).*`
	c := newC()
	c.P = t
	return c
}

func Element(t *T) []C { // want `Element: fails argument-changing\(t\).*`
	cs := []C{newC()}
	cs[0].P = t
	return cs
}

type Pointer struct{ *C }

func newEmbedded() Pointer { return Pointer{newPointer()} } // want `newEmbedded: proven`

func EmbeddedPointer(t *T) { // want `EmbeddedPointer: fails argument-changing\(t\).*`
	p := newEmbedded()
	p.P = t
	var f fooer = p
	f.Foo()
}

type Reader struct {
	P *T
	N int
}

func (r Reader) Read() int { return r.P.Get() } // want `Read: proven`

func newReader() *Reader { return &Reader{nil, 0} } // want `newReader: proven`

func ReadFilled(t *T) int { // want `ReadFilled: proven`
	r := newReader()
	r.P = t
	var i interface{ Read() int } = r
	return i.Read()
}

// Assigning a field what reaches nothing a caller passed puts nothing in
// the struct for its methods to change. Filling a copy of a parameter is
// filling a value that another function built: nothing tells a caller that
// the copy holds more than it passed, so the function that fills it answers.

func newFrom(t *T) C { return C{t} } // want `newFrom: fails argument-changing\(t\)`

type Options struct {
	Names []string
	P     *T
}

func (o *Options) Clear() { o.Names[0] = "" } // want `Clear: fails argument-changing\(this\)`

func newOptions() *Options { return &Options{nil, nil} } // want `newOptions: proven`

func Emptied() *Options { // want `Emptied: proven`
	o := newOptions()
	o.Names = []string{"a"}
	return o
}

func (o Options) With(t *T) Options { // want `With: fails argument-changing\(t\)`
	o.P = t
	return o
}
