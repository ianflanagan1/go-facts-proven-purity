// Package promoted calls the methods of interface values that structs
// embed, and methods of interfaces by naming the type.
package promoted

type T struct{ N int }

func (t *T) Inc() { t.N++ } // want `Inc: fails argument-changing\(this\)`

func (t *T) Self() *T { return t } // want `Self: proven`

type incer interface {
	Inc()
	Self() *T
}

type S struct{ incer }

type Deep struct{ S }

type Pointer struct{ *S }

func Call(s S) { s.Inc() } // want `Call: proven; runs code through s`

func UseCall(t *T) { Call(S{t}) } // want `UseCall: fails argument-changing\(t\)`

func CallPointer(s *S) { s.Inc() } // want `CallPointer: proven; runs code through s`

func CallDeep(d Deep) { d.Inc() } // want `CallDeep: proven; runs code through d`

func UseCallDeep(t *T) { CallDeep(Deep{S{t}}) } // want `UseCallDeep: fails argument-changing\(t\)`

func CallEmbeddedPointer(p Pointer) { p.Inc() } // want `CallEmbeddedPointer: proven; runs code through p`

func CallBuilt(t *T) { // want `CallBuilt: fails argument-changing\(t\)`
	s := S{t}
	s.Inc()
}

func Literal(s S) func() { return func() { s.Inc() } } // want `Literal: proven; runs code through s`

func Bound(s S) func() { return s.Inc } // want `Bound: proven; runs code through s`

func UseBound(t *T) { Bound(S{t})() } // want `UseBound: fails argument-changing\(t\)`

func CallBound(s S) { // want `CallBound: proven; runs code through s`
	inc := s.Inc
	inc()
}

func ChangeResult(s S) { s.Self().N = 1 } // want `ChangeResult: fails argument-changing\(s\); runs code through s`

// A method expression names the method by its type, and its first argument
// is the value that supplies the code.

func ByStruct(s S) { S.Inc(s) } // want `ByStruct: proven; runs code through s`

func UseByStruct(t *T) { ByStruct(S{t}) } // want `UseByStruct: fails argument-changing\(t\)`

func ByInterface(i incer) { incer.Inc(i) } // want `ByInterface: proven; runs code through i`

func UseByInterface(t *T) { ByInterface(t) } // want `UseByInterface: fails argument-changing\(t\)`

func ByParameter[X incer](x X) { X.Inc(x) } // want `ByParameter: proven; runs code through x`

func UseByParameter(t *T) { ByParameter(t) } // want `UseByParameter: fails argument-changing\(t\)`

// What a package-level variable embeds can be any code.

var held = S{&T{N: 0}}

func CallHeld() { held.Inc() } // want `CallHeld: fails mutable-ambient-read, ambient-write.*`
