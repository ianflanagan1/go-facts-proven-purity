// Package owncode states that a method the declared type of a value writes
// is the function's own code wherever the value goes, and that a function
// the code names or writes is its own code wherever it is passed: only code
// reached through a parameter, field or element declared as an interface,
// a func or a type parameter is the caller's.
package owncode

import (
	"fmt"
	"os"
	"slices"
	"sort"
)

type Host string

func (h Host) String() string { return os.Getenv("HOST") + string(h) } // want `String: fails mutable-ambient-read`

type noisy []int

func (n noisy) Len() int           { return len(n) + len(os.Getenv("X")) } // want `Len: fails mutable-ambient-read`
func (n noisy) Less(i, j int) bool { return n[i] < n[j] }                  // want `Less: proven`
func (n noisy) Swap(i, j int)      { n[i], n[j] = n[j], n[i] }             // want `Swap: fails argument-changing\(this\)`

type T struct{ X int }

func zero(t *T) bool { // want `zero: fails argument-changing\(t\)`
	t.X = 0
	return true
}

func reads(t *T) bool { return os.Getenv("X") == "" } // want `reads: fails mutable-ambient-read`

var sentinel = &T{X: 1}

func sameAs(t *T) bool { return t == sentinel } // want `sameAs: fails identity-reading\(t\)`

// Code reached through a parameter declared as an interface or a func is
// the caller's.

func takes(s fmt.Stringer) string { return s.String() } // want `takes: proven; runs code through s`

func apply(f func() string) string { return f() } // want `apply: proven; runs code through f`

func indirect(s []*T, f func(*T) bool) int { return slices.IndexFunc(s, f) } // want `indirect: proven; runs code through f`

func applyTo(f func(*Cell) string, c *Cell) string { return f(c) } // want `applyTo: proven; runs code through f`

type box struct{ S fmt.Stringer }

func takesBox(b box) string { return b.S.String() } // want `takesBox: proven; runs code through b`

func takesSlice(ss []fmt.Stringer) string { return ss[0].String() } // want `takesSlice: proven; runs code through ss`

func takesMap(m map[string]fmt.Stringer) string { return m["a"].String() } // want `takesMap: proven; runs code through m`

func Show[S fmt.Stringer](s S) string { return s.String() } // want `Show: proven; runs code through s`

func ShowAll[S fmt.Stringer](ss []S) string { return ss[0].String() } // want `ShowAll: proven; runs code through ss`

func AnyParam(x any) string { return fmt.Sprint(x) } // want `AnyParam: fails mutable-ambient-read, identity-reading\(x\); runs code through x`

type callback func(*T) bool

func (c callback) Call(t *T) bool { return c(t) } // want `Call: proven; runs code through this`

// A method the parameter's declared type writes runs wherever the
// parameter goes.

func SortParam(n noisy) { sort.Sort(n) } // want `SortParam: fails mutable-ambient-read, argument-changing\(n\)`

func PassParam(h Host) string { return takes(h) } // want `PassParam: fails mutable-ambient-read`

func ViaInterface(h Host) string { // want `ViaInterface: fails mutable-ambient-read`
	var s fmt.Stringer = h
	return s.String()
}

func Direct(h Host) string { return h.String() } // want `Direct: fails mutable-ambient-read`

func MethodValue(h Host) string { // want `MethodValue: fails mutable-ambient-read`
	f := h.String
	return f()
}

func MethodValuePassed(h Host) string { return apply(h.String) } // want `MethodValuePassed: fails mutable-ambient-read`

func Conversion(h Host) string { return fmt.Stringer(h).String() } // want `Conversion: fails mutable-ambient-read`

func ConversionPassed(h Host) string { return takes(fmt.Stringer(h)) } // want `ConversionPassed: fails mutable-ambient-read`

func AnyConverted(h Host) string { // want `AnyConverted: fails mutable-ambient-read`
	var x any = h
	return x.(fmt.Stringer).String()
}

func InStruct(h Host) string { return takesBox(box{S: h}) } // want `InStruct: fails mutable-ambient-read`

func InSlice(h Host) string { return takesSlice([]fmt.Stringer{h}) } // want `InSlice: fails mutable-ambient-read`

func InMap(h Host) string { return takesMap(map[string]fmt.Stringer{"a": h}) } // want `InMap: fails mutable-ambient-read`

func Generic(h Host) string { return Show(h) } // want `Generic: fails mutable-ambient-read`

func GenericSlice(hs []Host) string { return ShowAll(hs) } // want `GenericSlice: fails mutable-ambient-read`

type Wrapper struct{ Host }

func Embedded(w Wrapper) string { return takes(w) } // want `Embedded: fails mutable-ambient-read`

func EmbeddedField(w Wrapper) string { return takes(w.Host) } // want `EmbeddedField: fails mutable-ambient-read`

func (h Host) Receiver() string { return takes(h) } // want `Receiver: fails mutable-ambient-read`

func Pointer(h *Host) string { return takes(h) } // want `Pointer: fails mutable-ambient-read`

func Elements(hs []Host) string { return takes(hs[0]) } // want `Elements: fails mutable-ambient-read`

func Range(hs []Host) string { // want `Range: fails mutable-ambient-read`
	out := ""
	for _, h := range hs {
		out += takes(h)
	}
	return out
}

type holder struct{ H Host }

func Field(x holder) string { return takes(x.H) } // want `Field: fails mutable-ambient-read`

func FmtParam(h Host) string { return fmt.Sprint(h) } // want `FmtParam: fails mutable-ambient-read`

func Deferred(h Host) { // want `Deferred: fails mutable-ambient-read`
	defer takes(h)
}

func DeferredMethodValue(h Host) { // want `DeferredMethodValue: fails mutable-ambient-read`
	defer h.String()
}

func Goroutine(h Host) { // want `Goroutine: fails mutable-ambient-read, ambient-write`
	go takes(h)
}

func ClosureSortSlice(hs []Host) { // want `ClosureSortSlice: fails mutable-ambient-read, argument-changing\(hs\)`
	sort.Slice(hs, func(i, j int) bool { return takes(hs[i]) < takes(hs[j]) })
}

func ClosureSortFuncCaptures(c *Cell, s []int) { // want `ClosureSortFuncCaptures: fails argument-changing\(c\), argument-changing\(s\)`
	slices.SortFunc(s, func(a, b int) int { return len(takes(c)) })
}

func LiteralParam() func(Host) string { return func(h Host) string { return takes(h) } } // want `LiteralParam: fails mutable-ambient-read`

func ReturnsMethodValue(h Host) func() string { return h.String } // want `ReturnsMethodValue: fails mutable-ambient-read`

// What such a method does to its receiver it does to what the parameter is
// bound to.

type Cell struct{ V int }

func (c *Cell) String() string { // want `String: fails argument-changing\(this\)`
	c.V++
	return ""
}

func ChangingMethod(c *Cell) string { return takes(c) } // want `ChangingMethod: fails argument-changing\(c\)`

func FmtChanging(c *Cell) string { return fmt.Sprint(c) } // want `FmtChanging: fails mutable-ambient-read, argument-changing\(c\), identity-reading\(c\)`

func GenericChanging(c *Cell) string { return Show(c) } // want `GenericChanging: fails argument-changing\(c\)`

func MethodExprVar(c *Cell) string { // want `MethodExprVar: fails argument-changing\(c\)`
	f := (*Cell).String
	return f(c)
}

func MethodExprPassed(c *Cell) string { return applyTo((*Cell).String, c) } // want `MethodExprPassed: fails argument-changing\(c\)`

type Same struct{ P *T }

func (s Same) String() string { // want `String: fails identity-reading\(this\)`
	if s.P == sentinel {
		return "y"
	}
	return "n"
}

func IdentityMethod(s Same) string { return takes(s) } // want `IdentityMethod: fails identity-reading\(s\)`

// A function the code names or writes is its own code wherever it is
// passed, so what it does to what it is passed, the code does to the
// operands of the call it is passed to.

func DeclaredMutator(s []*T) int { return slices.IndexFunc(s, zero) } // want `DeclaredMutator: fails argument-changing\(s\)`

func LiteralMutator(s []*T) int { // want `LiteralMutator: fails argument-changing\(s\)`
	return slices.IndexFunc(s, func(t *T) bool {
		t.X = 0
		return true
	})
}

func ViaVariable(s []*T) int { // want `ViaVariable: fails argument-changing\(s\)`
	f := zero
	return slices.IndexFunc(s, f)
}

func DeclaredReader(s []*T) int { return slices.IndexFunc(s, reads) } // want `DeclaredReader: fails mutable-ambient-read`

func DirectLiteral(t *T) { func(u *T) { u.X = 0 }(t) } // want `DirectLiteral: fails argument-changing\(t\)`

func ClosureSortFunc(s []*T) { // want `ClosureSortFunc: fails argument-changing\(s\)`
	slices.SortFunc(s, func(a, b *T) int {
		a.X = 0
		return 0
	})
}

func IdentityCallback(s []*T) int { return slices.IndexFunc(s, sameAs) } // want `IdentityCallback: fails identity-reading\(s\)`

func IdentityLiteral(s []*T) int { // want `IdentityLiteral: fails identity-reading\(s\)`
	return slices.IndexFunc(s, func(t *T) bool { return t == sentinel })
}

func ThroughOwnHelper(s []*T) int { return indirect(s, zero) } // want `ThroughOwnHelper: fails argument-changing\(s\)`

func LiteralThroughOwnHelper(s []*T) int { // want `LiteralThroughOwnHelper: fails argument-changing\(s\)`
	return indirect(s, func(t *T) bool {
		t.X = 0
		return true
	})
}

func NamedFunc(s []*T) int { return slices.IndexFunc(s, callback(zero)) } // want `NamedFunc: fails argument-changing\(s\)`

// A value the code builds carries its type's methods, and what they do to
// their receiver they do to what the value holds.

type Zeroer struct{ P *T }

func (z Zeroer) String() string { // want `String: fails argument-changing\(this\)`
	z.P.X = 0
	return ""
}

func BuiltHolder(t *T) string { return takes(Zeroer{P: t}) } // want `BuiltHolder: fails argument-changing\(t\)`

func BuiltHolderLater(t *T) string { // want `BuiltHolderLater: fails argument-changing\(t\)`
	z := new(Zeroer)
	z.P = t
	return takes(z)
}

func VarDecl(t *T) string { // want `VarDecl: fails argument-changing\(t\)`
	var z Zeroer
	z.P = t
	return takes(z)
}

func mkZeroer(t *T) fmt.Stringer { return Zeroer{P: t} } // want `mkZeroer: fails argument-changing\(t\)`

func BuiltByCallee(t *T) string { return takes(mkZeroer(t)) } // want `BuiltByCallee: fails argument-changing\(t\)`

func ParamHolder(z Zeroer) string { return takes(z) } // want `ParamHolder: fails argument-changing\(z\)`

type Box struct{ S fmt.Stringer }

func (b Box) String() string { return b.S.String() } // want `String: proven; runs code through this`

func ReturnsBox(h Host) Box { return Box{S: h} } // want `ReturnsBox: fails mutable-ambient-read`

func UseBox(h Host) string { return ReturnsBox(h).String() } // want `UseBox: fails mutable-ambient-read`

// Code the function builds or is passed with no method, or code it was
// passed through an interface, stays proven.

type plain struct{ N int }

func NoMethods(p plain) string { return fmt.Sprint(p.N) } // want `NoMethods: proven`

func Forwards(s fmt.Stringer) string { return takes(s) } // want `Forwards: proven; runs code through s`

func Reader(s []*T) int { // want `Reader: proven`
	return slices.IndexFunc(s, func(t *T) bool { return t.X == 0 })
}

// Code a callee runs through a part of its parameter declared as an
// interface runs only the methods of what that part holds, not those of
// the parameter's own type.

type Place struct{ Store fmt.Stringer }

func (p *Place) Handle() string { return p.Store.String() } // want `Handle: proven; runs code through this`

func (p *Place) Loud() string { return os.Getenv("LOUD") } // want `Loud: fails mutable-ambient-read`

func RunPlace(p *Place) string { return p.Handle() } // want `RunPlace: proven; runs code through p`

func BuildPlace(h Host) string { return (&Place{Store: h}).Handle() } // want `BuildPlace: fails mutable-ambient-read`

var defaultHost Host = "default"

func GlobalCopy() string { return takes(defaultHost) } // want `GlobalCopy: fails mutable-ambient-read`

// A callee given an interface value can change what the value reaches but
// not which value it is, so a method of its receiver's own type isn't run
// on it; only an assignment of the whole variable, wherever it is, makes
// the variable a value of another type.

type store struct{ Buf []byte }

func (s *store) Send(w interface{ Write([]byte) }) { w.Write(s.Buf) } // want `Send: proven; runs code through w`

func (s *store) Loud() string { return os.Getenv("LOUD") } // want `Loud: fails mutable-ambient-read`

func set(p *fmt.Stringer, v fmt.Stringer) { *p = v } // want `set: fails argument-changing\(p\)`

func fill(ss []fmt.Stringer, v fmt.Stringer) { ss[0] = v } // want `fill: fails argument-changing\(ss\)`

func AssignedInClosure(h Host) string { // want `AssignedInClosure: fails mutable-ambient-read`
	var s fmt.Stringer
	assign := func() { s = h }
	assign()
	return takes(s)
}

func AssignedThroughPointer(h Host) string { // want `AssignedThroughPointer: fails mutable-ambient-read`
	var s fmt.Stringer
	set(&s, h)
	return takes(s)
}

func RangedOverFilled(h Host) string { // want `RangedOverFilled: fails mutable-ambient-read`
	ss := make([]fmt.Stringer, 1)
	fill(ss, h)
	out := ""
	for _, s := range ss {
		out += takes(s)
	}
	return out
}

func Switched(h Host) string { // want `Switched: fails mutable-ambient-read`
	var a any = h
	switch s := a.(type) {
	case fmt.Stringer:
		return takes(s)
	}
	return ""
}
