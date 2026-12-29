// Package typesets states that code on a value of a type parameter is judged
// by every type that the parameter's constraint allows, however the
// constraint is written: directly, through constraints it embeds, at any
// depth and as terms of a union, or as several elements that it takes the
// types common to. Each function is judged as the same code is where the
// constraint is written directly, or where the type is no parameter.
package typesets

import (
	"time"
	"unsafe"
)

type T struct{ N int }

type ms interface{ ~map[*T]bool }

type ms2 interface{ ms }

type ms3 interface{ map[*T]bool }

type deep interface{ ms2 }

type either interface{ ms | ms3 }

type both interface {
	~map[*T]bool | ~map[string]bool | ~[]bool
	ms2
}

type narrowed interface {
	ms2
	named | ~[]bool
}

type named map[*T]bool

type withMethod interface {
	ms2
	Len() int
}

type byString interface{ ~map[string]bool }

type byString2 interface{ byString }

// Reading an element of a map.

func Direct[M ms](m M, q *T) bool { return m[q] } // want `Direct: fails identity-reading\(m\), identity-reading\(q\)$`

func Nested[M ms2](m M, q *T) bool { return m[q] } // want `Nested: fails identity-reading\(m\), identity-reading\(q\)$`

func Deep[M deep](m M, q *T) bool { return m[q] } // want `Deep: fails identity-reading\(m\), identity-reading\(q\)$`

func Either[M either](m M, q *T) bool { return m[q] } // want `Either: fails identity-reading\(m\), identity-reading\(q\)$`

func Both[M both](m M, q *T) bool { return m[q] } // want `Both: fails identity-reading\(m\), identity-reading\(q\)$`

func Narrowed[M narrowed](m M, q *T) bool { return m[q] } // want `Narrowed: fails identity-reading\(m\), identity-reading\(q\)$`

func WithMethod[M withMethod](m M, q *T) bool { return m[q] } // want `WithMethod: fails identity-reading\(m\), identity-reading\(q\)$`

type setOf[E comparable] interface{ ~map[E]bool }

func Instantiated[M setOf[*T]](m M, q *T) bool { return m[q] } // want `Instantiated: fails identity-reading\(m\), identity-reading\(q\)$`

func NestedInstantiated[M interface{ setOf[E] }, E comparable](m M, q E) bool { return m[q] } // want `NestedInstantiated: fails identity-reading\(m\), identity-reading\(q\)$`

func NestedWithOk[M ms2](m M, q *T) bool { // want `NestedWithOk: fails identity-reading\(m\), identity-reading\(q\)$`
	_, ok := m[q]
	return ok
}

func NestedByString[M byString2](m M, q string) bool { return m[q] } // want `NestedByString: proven$`

// Reading an element of anything else compares nothing, and what is written
// as an index can also name an instance of a generic function.

type sequence interface {
	~[]*T | ~[2]*T | ~*[2]*T
}

type sequence2 interface{ sequence }

type text interface{ ~string | ~[]byte }

func Slice(s []*T, i int) *T { return s[i] } // want `Slice: proven$`

func Array(a [2]*T, i int) *T { return a[i] } // want `Array: proven$`

func ArrayPointer(a *[2]*T, i int) *T { return a[i] } // want `ArrayPointer: proven$`

func String(s string, i int) byte { return s[i] } // want `String: proven$`

func Sequence[S sequence2](s S, i int) *T { return s[i] } // want `Sequence: proven$`

func Text[S text](s S, i int) byte { return s[i] } // want `Text: proven$`

func same[X any](x X) X { return x } // want `same: proven$`

func first[X any, Y any](x X, _ Y) X { return x } // want `first: proven$`

func Instance(n int) int { // want `Instance: proven$`
	f := same[int]
	g := first[int, string]
	return f(n) + same[int](n) + g(n, "")
}

// Writing one.

func NestedWrite[M ms2](m M, q *T) { m[q] = true } // want `NestedWrite: fails argument-changing\(m\), identity-reading\(m\), identity-reading\(q\)$`

func NestedWriteToSlice[S interface{ interface{ ~[]int } }](s S) { s[0] = 1 } // want `NestedWriteToSlice: fails argument-changing\(s\)$`

func NestedWriteToOwnArray[A interface{ interface{ ~[2]int } }](a A) int { // want `NestedWriteToOwnArray: proven$`
	a[0] = 1
	return a[0]
}

// The key that a write stores in a map is reached through the map.

func NestedKeyStored[M ms2](p *T) bool { // want `NestedKeyStored: fails identity-reading\(p\)$`
	m := M{}
	m[p] = true
	return m[&T{N: 1}]
}

// The function that stores a key in a map whose keys are interfaces answers
// for what the methods of the key's type reach.

type clock struct{}

func (clock) Now() int64 { return time.Now().Unix() } // want `Now: fails mutable-ambient-read$`

type byAny interface{ ~map[any]bool }

type byAny2 interface{ byAny }

func ByAny[M byAny]() M { // want `ByAny: fails mutable-ambient-read$`
	m := M{}
	m[clock{}] = true
	return m
}

func NestedByAny[M byAny2]() M { // want `NestedByAny: fails mutable-ambient-read$`
	m := M{}
	m[clock{}] = true
	return m
}

// Finding an element to delete compares the keys that the map holds, and the
// types of the elements can differ there.

func Delete(p *T, q *T) { delete(map[*T]bool{p: true}, q) } // want `Delete: fails identity-reading\(p\), identity-reading\(q\)$`

func NestedDelete[M ms2](p *T, q *T) { delete(M{p: true}, q) } // want `NestedDelete: fails identity-reading\(p\), identity-reading\(q\)$`

func DeleteFromEither[M interface{ map[*T]int | map[*T]string }](p *T, q *T) { // want `DeleteFromEither: fails identity-reading\(p\), identity-reading\(q\)$`
	if m, ok := any(map[*T]int{p: 1}).(M); ok {
		delete(m, q)
	}
}

// A literal of a map compares its keys with each other.

func NestedLiteral[M ms2](p *T, q *T) int { return len(M{p: true, q: true}) } // want `NestedLiteral: fails identity-reading\(p\), identity-reading\(q\)$`

func NestedLiteralOfStruct[S interface{ interface{ struct{ X *T } } }](p *T) S { return S{X: p} } // want `NestedLiteralOfStruct: proven$`

// Arithmetic on floating-point numbers.

type float interface{ ~float32 | ~float64 }

type float2 interface{ float }

type number interface{ ~int | float2 }

func Add[F float](a F, b F) F { return a + b } // want `Add: fails within-run-platform-variance$`

func NestedAdd[F float2](a F, b F) F { return a + b } // want `NestedAdd: fails within-run-platform-variance$`

func NumberAdd[N number](a N, b N) N { return a + b } // want `NumberAdd: fails within-run-platform-variance$`

func NestedNegate[F float2](a F) F { return -a } // want `NestedNegate: fails within-run-platform-variance$`

func NestedAddTo[F float2](a F, b F) F { // want `NestedAddTo: fails within-run-platform-variance$`
	a += b
	return a
}

type onlyInt interface {
	number
	~int | ~string
}

func AddNarrowedToInt[N onlyInt](a N, b N) N { return a + b } // want `AddNarrowedToInt: proven$`

// A range over a map takes its elements in an order that the runtime
// chooses, and one over a function gives what the function passes on. A
// function of a type parameter's type that the code makes can have methods,
// so ranging over it fails as running code the check can't tell too.

func Range[M ms](m M) int { // want `Range: fails mutable-ambient-read$`
	n := 0
	for range m {
		n++
	}
	return n
}

func NestedRange[M ms2](m M) int { // want `NestedRange: fails mutable-ambient-read$`
	n := 0
	for range m {
		n++
	}
	return n
}

func NestedRangeOverSlice[S interface{ interface{ ~[]int } }](s S) int { // want `NestedRangeOverSlice: proven$`
	n := 0
	for _, x := range s {
		n += x
	}
	return n
}

type seq interface{ ~func(yield func(*T) bool) }

type seq2 interface{ seq }

func RangeOverFunc[S seq](p *T) { // want `RangeOverFunc: fails mutable-ambient-read, ambient-write, argument-changing\(p\), within-run-platform-variance$`
	for x := range S(func(yield func(*T) bool) { yield(p) }) {
		x.N = 1
	}
}

func NestedRangeOverFunc[S seq2](p *T) { // want `NestedRangeOverFunc: fails mutable-ambient-read, ambient-write, argument-changing\(p\), within-run-platform-variance$`
	for x := range S(func(yield func(*T) bool) { yield(p) }) {
		x.N = 1
	}
}

// The address of an array's element is in the variable that holds the array,
// and that of a slice's in what the slice refers to.

type array interface{ ~[2]*T }

type array2 interface{ array }

func ElementAddress[A array](p *T) { // want `ElementAddress: fails argument-changing\(p\)$`
	var a A
	at := &a[0]
	*at = p
	a[1].N = 2
}

func NestedElementAddress[A array2](p *T) { // want `NestedElementAddress: fails argument-changing\(p\)$`
	var a A
	at := &a[0]
	*at = p
	a[1].N = 2
}

func OwnElementAddress[A interface{ interface{ ~[2]int } }](a A) int { // want `OwnElementAddress: proven$`
	at := &a[0]
	*at = 1
	return a[1]
}

func EitherElementAddress[A interface{ ~[2]int | ~[]int }](a A) { // want `EitherElementAddress: fails argument-changing\(a\)$`
	at := &a[0]
	*at = 1
}

// An array is no reference, so assigning an element changes the variable that
// holds it, and slicing it takes that variable's address.

func EqualArrays[A array](p *T, b A) bool { // want `EqualArrays: fails identity-reading\(b\), identity-reading\(p\)$`
	var a A
	a[0] = p
	return a == b
}

func NestedEqualArrays[A array2](p *T, b A) bool { // want `NestedEqualArrays: fails identity-reading\(b\), identity-reading\(p\)$`
	var a A
	a[0] = p
	return a == b
}

func SliceOfArray[A array](p *T) { // want `SliceOfArray: fails argument-changing\(p\)$`
	var a A
	s := a[:]
	s[0] = p
	a[1].N = 2
}

// What code stores in a value answers for what the methods of the value's
// type do to it, whichever type of those allowed the value is.

type cell struct{ P *T }

func (c *cell) Is(q *T) bool { return c.P == q } // want `Is: fails identity-reading\(q\), identity-reading\(this\)$`

type iser interface{ Is(q *T) bool }

type cells interface{ ~[]cell }

type cells2 interface{ cells }

func Stored(p *T) iser { // want `Stored: fails .*identity-reading\(p\)$`
	s := make([]cell, 1)
	at := &s[0]
	at.P = p
	return at
}

func NestedStored[S cells2](p *T) iser { // want `NestedStored: fails .*identity-reading\(p\)$`
	s := make(S, 1)
	at := &s[0]
	at.P = p
	return at
}

func EitherStored[S interface{ ~[]cell | ~[2]cell }](p *T) iser { // want `EitherStored: fails .*identity-reading\(p\)$`
	var s S
	at := &s[0]
	at.P = p
	return at
}

// Comparing values of a type parameter.

type pointer interface{ *T }

type pointer2 interface{ pointer }

func Equal[K comparable](a K, b K) bool { return a == b } // want `Equal: fails identity-reading\(a\), identity-reading\(b\)$`

func NestedEqual[K interface{ interface{ comparable } }](a K, b K) bool { return a == b } // want `NestedEqual: fails identity-reading\(a\), identity-reading\(b\)$`

func EqualWithMethod[K interface { // want `EqualWithMethod: fails identity-reading\(a\), identity-reading\(b\)$`
	comparable
	Len() int
}](a K, b K) bool {
	return a == b
}

func EqualInStruct[K comparable](a struct{ X K }, b struct{ X K }) bool { return a == b } // want `EqualInStruct: fails identity-reading\(a\), identity-reading\(b\)$`

func SwitchOn[K comparable](a K, b K) bool { // want `SwitchOn: fails identity-reading\(a\), identity-reading\(b\)$`
	switch a {
	case b:
		return true
	}
	return false
}

func EqualPointers[P pointer](a P, b P) bool { return a == b } // want `EqualPointers: fails identity-reading\(a\), identity-reading\(b\)$`

func NestedEqualPointers[P pointer2](a P, b P) bool { return a == b } // want `NestedEqualPointers: fails identity-reading\(a\), identity-reading\(b\)$`

func EqualOrPointers[P interface{ ~int | pointer2 }](a P, b P) bool { return a == b } // want `EqualOrPointers: fails identity-reading\(a\), identity-reading\(b\)$`

func NestedEqualNumbers[N number](a N, b N) bool { return a == b } // want `NestedEqualNumbers: proven$`

// Of the types listed beside comparable, only those that can be compared
// are allowed.

type comparableOnly interface {
	comparable
	~int | ~[]*T | ~string
}

func EqualComparableOnly[K comparableOnly](a K, b K) bool { return a == b } // want `EqualComparableOnly: proven$`

// A constraint can name the parameter that it constrains.

func EqualToItself[P interface{ [2]P }](a P, b P) bool { return a == b } // want `EqualToItself: proven$`

// Converting a pointer to its address.

type raw interface{ ~unsafe.Pointer }

type raw2 interface{ raw }

type address interface{ ~uintptr }

type address2 interface{ address }

func Address(p unsafe.Pointer) uintptr { return uintptr(p) } // want `Address: fails mutable-ambient-read, identity-reading\(p\)$`

func AddressOfRaw[P raw](p P) uintptr { return uintptr(p) } // want `AddressOfRaw: fails mutable-ambient-read, identity-reading\(p\)$`

func NestedAddressOfRaw[P raw2](p P) uintptr { return uintptr(p) } // want `NestedAddressOfRaw: fails mutable-ambient-read, identity-reading\(p\)$`

func AddressAs[U address](p unsafe.Pointer) U { return U(p) } // want `AddressAs: fails mutable-ambient-read, identity-reading\(p\)$`

func NestedAddressAs[U address2](p unsafe.Pointer) U { return U(p) } // want `NestedAddressAs: fails mutable-ambient-read, identity-reading\(p\)$`

func AddressOfRawAs[P raw2, U address2](p P) U { return U(p) } // want `AddressOfRawAs: fails mutable-ambient-read, identity-reading\(p\)$`

func AddressOfRawOrNumber[P interface{ address2 | raw2 }](p P) uintptr { return uintptr(p) } // want `AddressOfRawOrNumber: fails mutable-ambient-read, identity-reading\(p\)$`

func AddressAsRawOrNumber[U interface{ address2 | raw2 }](p unsafe.Pointer) U { return U(p) } // want `AddressAsRawOrNumber: fails mutable-ambient-read, identity-reading\(p\)$`

func NumberAs[P address2, U address2](p P) U { return U(p) } // want `NumberAs: proven$`

func RawAs[P raw2, U raw2](p P) U { return U(p) } // want `RawAs: proven$`

// Converting an address to a pointer to whatever lies there.

func Pointer(u uintptr) unsafe.Pointer { return unsafe.Pointer(u) } // want `Pointer: fails mutable-ambient-read$`

func PointerAsRaw[P raw](u uintptr) P { return P(u) } // want `PointerAsRaw: fails mutable-ambient-read$`

func NestedPointerAsRaw[P raw2](u uintptr) P { return P(u) } // want `NestedPointerAsRaw: fails mutable-ambient-read$`

func PointerOf[U address](u U) unsafe.Pointer { return unsafe.Pointer(u) } // want `PointerOf: fails mutable-ambient-read$`

func NestedPointerOf[U address2](u U) unsafe.Pointer { return unsafe.Pointer(u) } // want `NestedPointerOf: fails mutable-ambient-read$`

func PointerOfAsRaw[U address2, P raw2](u U) P { return P(u) } // want `PointerOfAsRaw: fails mutable-ambient-read$`

func PointerOfRawOrNumber[U interface{ address2 | raw2 }](u U) unsafe.Pointer { return unsafe.Pointer(u) } // want `PointerOfRawOrNumber: fails mutable-ambient-read$`

func PointerAsRawOrNumber[P interface{ address2 | raw2 }](u uintptr) P { return P(u) } // want `PointerAsRawOrNumber: fails mutable-ambient-read$`

func RawOrNumberAsRawOrNumber[U interface{ address2 | raw2 }, P interface{ address2 | raw2 }](u U) P { return P(u) } // want `RawOrNumberAsRawOrNumber: fails mutable-ambient-read, identity-reading\(u\)$`

func WriteThroughRaw[U address2, P raw2](u U) { *(*int)(unsafe.Pointer(P(u))) = 1 } // want `WriteThroughRaw: fails mutable-ambient-read, ambient-write`

func WriteThroughVariableOfRaw[P raw2](u uintptr) { // want `WriteThroughVariableOfRaw: fails mutable-ambient-read, ambient-write$`
	p := P(u)
	*(*int)(unsafe.Pointer(p)) = 1
}

// Converting a value to the type it has gives the value, whatever the type.

func AsItself[E any](x E) E { return E(x) } // want `AsItself: proven$`

func RawOrNumberAsItself[P interface{ address2 | raw2 }](p P) P { return P(p) } // want `RawOrNumberAsItself: proven$`
