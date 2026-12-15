// Package named calls interfaces' methods where other methods, of the same
// values or of what lies beside them, change what they are called on.
package named

type T struct{ N int }

func (t *T) Inc() { t.N++ } // want `Inc: fails argument-changing\(this\)`

type Quiet struct{ N int }

func (q *Quiet) Inc() {} // want `Inc: proven`

func (q *Quiet) Reset() { q.N = 0 } // want `Reset: fails argument-changing\(this\)`

type incer interface{ Inc() }

type S struct{ incer }

// A call of an interface's method runs that method of the value it holds,
// and no other.

func CallQuiet(q *Quiet) { // want `CallQuiet: proven`
	var i incer = q
	i.Inc()
}

func CallT(t *T) { // want `CallT: fails argument-changing\(t\)`
	var i incer = t
	i.Inc()
}

type Own struct {
	incer
	N *int
}

func (o Own) Set() { *o.N = 1 } // want `Set: fails argument-changing\(this\)`

func CallOwn(o Own) { o.Inc() } // want `CallOwn: proven; runs code through o`

func CallOwnField(o Own) { o.incer.Inc() } // want `CallOwnField: proven; runs code through o`

func BoundOwn(o Own) func() { return o.Inc } // want `BoundOwn: proven; runs code through o`

func UseCallOwn(t *T) { CallOwn(Own{t, nil}) } // want `UseCallOwn: fails argument-changing\(t\)`

// An interface that a parameter holds holds what the caller gave it, unless
// the code can have assigned it.

type Side struct {
	incer
	Beside *T
}

func CallSide(s Side) { s.Inc() } // want `CallSide: proven; runs code through s`

func CallSideField(s Side) { s.incer.Inc() } // want `CallSideField: proven; runs code through s`

func CallBeside(s Side) { // want `CallBeside: fails argument-changing\(s\).*`
	var i incer = s.Beside
	i.Inc()
}

func Assign(s Side) { // want `Assign: fails argument-changing\(s\).*`
	s.incer = s.Beside
	s.Inc()
}

func AssignInLiteral(s Side) { // want `AssignInLiteral: fails argument-changing\(s\).*`
	func() { s.incer = s.Beside }()
	s.Inc()
}

func AssignThroughAddress(s Side) { // want `AssignThroughAddress: fails argument-changing\(s\).*`
	i := &s.incer
	*i = s.Beside
	s.Inc()
}

func (s *Side) Swap() { s.incer = s.Beside } // want `Swap: fails argument-changing\(this\)`

func AssignInMethod(s Side) { // want `AssignInMethod: fails argument-changing\(s\).*`
	s.Swap()
	s.Inc()
}

type Pointer struct {
	*Side
	Other *T
}

func AssignThroughPointer(p Pointer) { // want `AssignThroughPointer: fails argument-changing\(p\).*`
	s := p.Side
	s.incer = p.Other
	p.Inc()
}

// A method expression of an interface's method, wherever it is stored or
// passed, runs the method of what it is called with.

func Stored(s S) { // want `Stored: proven; runs code through s`
	inc := S.Inc
	inc(s)
}

func StoredOwn(o Own) { // want `StoredOwn: proven; runs code through o`
	inc := Own.Inc
	inc(o)
}

func StoredInterface(i incer) { // want `StoredInterface: proven; runs code through i`
	inc := incer.Inc
	inc(i)
}

func StoredParameter[X incer](x X) { // want `StoredParameter: proven; runs code through x`
	inc := X.Inc
	inc(x)
}

func each(ss []S, f func(S)) { // want `each: proven; runs code through f`
	for _, s := range ss {
		f(s)
	}
}

func Each(ss []S) { each(ss, S.Inc) } // want `Each: proven; runs code through ss`

func UseStored(t *T) { Stored(S{t}) } // want `UseStored: fails argument-changing\(t\)`

func UseStoredParameter(t *T) { StoredParameter(t) } // want `UseStoredParameter: fails argument-changing\(t\)`

func UseEach(t *T) { Each([]S{{t}}) } // want `UseEach: fails argument-changing\(t\)`

func StoredBeside(s Side) { // want `StoredBeside: fails argument-changing\(s\).*`
	inc := incer.Inc
	inc(s.Beside)
}
