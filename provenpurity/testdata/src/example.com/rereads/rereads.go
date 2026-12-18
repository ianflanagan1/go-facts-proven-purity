// Package rereads states that code which rereads storage as another type,
// through an unsafe.Pointer, is proven only where the check shows that both
// types lay the same kinds of value out at the same places: otherwise it can
// read an address as a number, follow a number as an address, or reach past
// what it was given.
package rereads

import (
	"reflect"
	"unsafe"
)

type T struct{ N int }

// A number's bytes are fixed by its value, so any other number can be read
// from them.

func Bits(f float64) uint64 { return *(*uint64)(unsafe.Pointer(&f)) } // want `Bits: proven$`

func FromBits(u uint64) float64 { return *(*float64)(unsafe.Pointer(&u)) } // want `FromBits: proven$`

func Signed(u uintptr) int { return *(*int)(unsafe.Pointer(&u)) } // want `Signed: proven$`

func Bytes(u uint64) [8]byte { return *(*[8]byte)(unsafe.Pointer(&u)) } // want `Bytes: proven$`

func Half(u uint64) uint32 { return *(*uint32)(unsafe.Pointer(&u)) } // want `Half: proven$`

func Parts(c complex128) [2]float64 { return *(*[2]float64)(unsafe.Pointer(&c)) } // want `Parts: proven$`

func FirstTwo(a [4]int) [2]int { return *(*[2]int)(unsafe.Pointer(&a)) } // want `FirstTwo: proven$`

func Large(p *[1 << 30]uint32) uint32 { return (*[1 << 29]uint32)(unsafe.Pointer(p))[0] } // want `Large: proven$`

type celsius float64

func Named(c celsius) uint64 { return *(*uint64)(unsafe.Pointer(&c)) } // want `Named: proven$`

func WriteBits(f float64) float64 { // want `WriteBits: proven$`
	*(*uint64)(unsafe.Pointer(&f)) = 1
	return f
}

func WriteParameter(p *float64) { *(*uint64)(unsafe.Pointer(p)) = 1 } // want `WriteParameter: fails argument-changing\(p\)$`

// The same type, or one that lays out the same, gives what is there.

func Same(p *T) T { return *(*T)(unsafe.Pointer(p)) } // want `Same: proven$`

func SamePointer(p *int) *int { return *(**int)(unsafe.Pointer(&p)) } // want `SamePointer: proven$`

type pair struct {
	P *int
	B bool
	S string
	N int32
	M int64
	X []int
	F func()
	I any
}

type twin struct {
	Q *int
	C bool
	R string
	U uint32
	V float64
	Y []int
	G func()
	J any
}

type first struct {
	P *int
	B bool
	S string
}

func Twin(p *pair) int64 { return int64((*twin)(unsafe.Pointer(p)).U) } // want `Twin: proven$`

func First(p *pair) string { return (*first)(unsafe.Pointer(p)).S } // want `First: proven$`

func WriteTwin(p *pair) { (*twin)(unsafe.Pointer(p)).U = 1 } // want `WriteTwin: fails argument-changing\(p\)$`

func WriteThroughTwin(p *pair) { *(*twin)(unsafe.Pointer(p)).Q = 1 } // want `WriteThroughTwin: fails argument-changing\(p\)$`

func Nothing() *T { return (*T)(unsafe.Pointer(nil)) } // want `Nothing: proven$`

// A number read as a pointer points to whatever the runtime put there.

func FromNumber(u uintptr) int { return **(**int)(unsafe.Pointer(&u)) } // want `FromNumber: fails ambient-read$`

func WriteFromNumber(u uintptr) { **(**int)(unsafe.Pointer(&u)) = 1 } // want `WriteFromNumber: fails ambient-read, ambient-write, argument-changing\(u\)$`

func SliceFromNumbers(a [3]uintptr) []int { return *(*[]int)(unsafe.Pointer(&a)) } // want `SliceFromNumbers: fails ambient-read$`

func FuncFromNumber(u uintptr) { (*(*func())(unsafe.Pointer(&u)))() } // want `FuncFromNumber: fails ambient-read, ambient-write`

func RawFromNumber(u uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&u)) } // want `RawFromNumber: fails ambient-read$`

// A pointer read as a number is the address that the runtime chose.

func Address(p *int) uintptr { return *(*uintptr)(unsafe.Pointer(&p)) } // want `Address: fails ambient-read, identity-reading\(p\)$`

func AddressBytes(p *int) [8]byte { return *(*[8]byte)(unsafe.Pointer(&p)) } // want `AddressBytes: fails ambient-read, identity-reading\(p\)$`

func RawAddress(p unsafe.Pointer) uintptr { return *(*uintptr)(unsafe.Pointer(&p)) } // want `RawAddress: fails ambient-read, identity-reading\(p\)$`

func FieldAddress(p pair) int { return (*struct{ N int })(unsafe.Pointer(&p)).N } // want `FieldAddress: fails ambient-read, identity-reading\(p\)$`

func MapAddress(m map[int]int) uintptr { return *(*uintptr)(unsafe.Pointer(&m)) } // want `MapAddress: fails ambient-read, identity-reading\(m\)$`

func FuncAddress(f func()) uintptr { return *(*uintptr)(unsafe.Pointer(&f)) } // want `FuncAddress: fails ambient-read, identity-reading\(f\)$`

func InterfaceWords(x any) [2]uintptr { return *(*[2]uintptr)(unsafe.Pointer(&x)) } // want `InterfaceWords: fails ambient-read, identity-reading\(x\)$`

func SliceData(s []int) uintptr { return (*reflect.SliceHeader)(unsafe.Pointer(&s)).Data } // want `SliceData: fails ambient-read, identity-reading\(s\)$`

func StringData(s string) uintptr { return (*reflect.StringHeader)(unsafe.Pointer(&s)).Data } // want `StringData: fails ambient-read, identity-reading\(s\)$`

func SetSliceData(s []int, u uintptr) []int { // want `SetSliceData: fails ambient-read, identity-reading\(s\)$`
	(*reflect.SliceHeader)(unsafe.Pointer(&s)).Data = u
	return s
}

// Reflection rereads storage through a pointer that it is given too.

func Reflected(p *int) uint64 { // want `Reflected: fails ambient-read`
	return reflect.NewAt(reflect.TypeFor[uintptr](), unsafe.Pointer(&p)).Elem().Uint()
}

// Writing a number over an address makes what the storage holds an address of
// anything, under whatever name the code reaches it.

func WriteThroughSetSlice(s []int, u uintptr) { // want `WriteThroughSetSlice: fails ambient-read, ambient-write, argument-changing\(s\), identity-reading\(s\)$`
	(*reflect.SliceHeader)(unsafe.Pointer(&s)).Data = u
	s[0] = 1
}

func WriteThroughSetPointer(u uintptr) { // want `WriteThroughSetPointer: fails ambient-read, ambient-write$`
	q := new(int)
	*(*uintptr)(unsafe.Pointer(&q)) = u
	*q = 1
}

func WriteThroughSetField(u uintptr) { // want `WriteThroughSetField: fails ambient-read, ambient-write$`
	h := struct{ P *int }{new(int)}
	at := unsafe.Pointer(&h)
	(*struct{ N uintptr })(at).N = u
	*h.P = 1
}

func SetPointer(p **int, u uintptr) { *(*uintptr)(unsafe.Pointer(p)) = u } // want `SetPointer: fails ambient-read, argument-changing\(p\), identity-reading\(p\)$`

func RunsSetFunc(u uintptr) { // want `RunsSetFunc: fails ambient-read, ambient-write, within-run-platform-variance$`
	f := func() {}
	*(*uintptr)(unsafe.Pointer(&f)) = u
	f()
}

// Writing past what is there can change anything.

func WriteLarger(p *int) { (*[4]int)(unsafe.Pointer(p))[3] = 1 } // want `WriteLarger: fails ambient-read, ambient-write, argument-changing\(p\)$`

func WriteLargerOfLocal(u uint32) { *(*uint64)(unsafe.Pointer(&u)) = 1 } // want `WriteLargerOfLocal: fails ambient-read, ambient-write$`

// A type can differ in both ways.

func AddressAndPast(p *int) [2]uintptr { return *(*[2]uintptr)(unsafe.Pointer(&p)) } // want `AddressAndPast: fails ambient-read, identity-reading\(p\)$`

// A pointer or a slice to another type is followed to what it is to, which
// must lay out the same there too.

func PointerToOther(p *int) uint { return **(**uint)(unsafe.Pointer(&p)) } // want `PointerToOther: proven$`

func SliceOfOther(s []celsius) []float64 { return *(*[]float64)(unsafe.Pointer(&s)) } // want `SliceOfOther: proven$`

func WriteSliceOfOther(s []celsius) { (*(*[]float64)(unsafe.Pointer(&s)))[0] = 1 } // want `WriteSliceOfOther: fails argument-changing\(s\)$`

func AssignSliceOfOther(s *[]celsius, t []float64) { *(*[]float64)(unsafe.Pointer(s)) = t } // want `AssignSliceOfOther: fails argument-changing\(s\)$`

func PointerToSliceOfOther(s *[]celsius) *[]float64 { return (*[]float64)(unsafe.Pointer(s)) } // want `PointerToSliceOfOther: proven$`

type node struct {
	N    int
	Next *node
	All  []node
}

type link struct {
	M    uint
	Next *link
	All  []link
}

type looseLink struct {
	M    uint
	Next *looseLink
	All  []*looseLink
}

func Linked(p *node) *link { return (*link)(unsafe.Pointer(p)) } // want `Linked: proven$`

func LinkedLoosely(p *node) *looseLink { return (*looseLink)(unsafe.Pointer(p)) } // want `LinkedLoosely: fails ambient-read`

func NumberThroughPointer(p **int) uintptr { return **(**uintptr)(unsafe.Pointer(&p)) } // want `NumberThroughPointer: fails ambient-read`

func NumbersThroughSlice(s []*int) []uintptr { return *(*[]uintptr)(unsafe.Pointer(&s)) } // want `NumbersThroughSlice: fails ambient-read`

func LargerThroughPointer(p *first) *pair { return *(**pair)(unsafe.Pointer(&p)) } // want `LargerThroughPointer: fails ambient-read`

func SliceOfLarger(s []uint32) []uint64 { return *(*[]uint64)(unsafe.Pointer(&s)) } // want `SliceOfLarger: fails ambient-read`

func SliceOfSmaller(s []uint64) []uint32 { return *(*[]uint32)(unsafe.Pointer(&s)) } // want `SliceOfSmaller: fails ambient-read`

type parts struct {
	P *int
	N int
	M int
}

func PartsAsSlice(p parts) []int { return *(*[]int)(unsafe.Pointer(&p)) } // want `PartsAsSlice: fails ambient-read`

func MapOfOther(m map[string]celsius) map[string]float64 { // want `MapOfOther: fails ambient-read`
	return *(*map[string]float64)(unsafe.Pointer(&m))
}

func RawInPlace(p unsafe.Pointer) *int { return *(**int)(unsafe.Pointer(&p)) } // want `RawInPlace: fails ambient-read`

// Code that only loads a pointer there can't leave one to less in its place,
// which code that uses the storage as its own type would reach past.

func SmallerThroughPointer(p *pair) *first { return *(**first)(unsafe.Pointer(&p)) } // want `SmallerThroughPointer: proven$`

func SmallerInPlace(p **pair) **first { return (**first)(unsafe.Pointer(p)) } // want `SmallerInPlace: fails ambient-read`

func AssignSmaller(p **pair, q *first) { *(**first)(unsafe.Pointer(p)) = q } // want `AssignSmaller: fails ambient-read`

// A type larger than what is there reaches past it.

func Larger(p *int) [4]int { return *(*[4]int)(unsafe.Pointer(p)) } // want `Larger: fails ambient-read$`

func LargerOfLocal(u uint32) uint64 { return *(*uint64)(unsafe.Pointer(&u)) } // want `LargerOfLocal: fails ambient-read$`

func WholeFromFirst(p *first) *pair { return (*pair)(unsafe.Pointer(p)) } // want `WholeFromFirst: fails ambient-read$`

// A type that asks for a stricter alignment can fault, or not, by the address
// that the runtime chose.

func Unaligned(a [8]byte) uint64 { return *(*uint64)(unsafe.Pointer(&a)) } // want `Unaligned: fails ambient-read$`

// Nothing says what the bytes between fields, or those of a blank field,
// hold, and a bool can be neither true nor false where its byte is neither 1
// nor 0, so code can read one as a number but can't write one there.

type padded struct {
	A int8
	B int64
}

type blank struct {
	A int64
	_ int64
}

func Padding(p padded) [2]int64 { return *(*[2]int64)(unsafe.Pointer(&p)) } // want `Padding: fails ambient-read$`

func OverPadding(a [2]int64) padded { return *(*padded)(unsafe.Pointer(&a)) } // want `OverPadding: fails ambient-read`

func Blank(b blank) [2]int64 { return *(*[2]int64)(unsafe.Pointer(&b)) } // want `Blank: fails ambient-read`

func SamePadding(p padded) uint64 { // want `SamePadding: proven$`
	return (*struct {
		A uint8
		B uint64
	})(unsafe.Pointer(&p)).B
}

func Bool(n uint8) bool { return *(*bool)(unsafe.Pointer(&n)) } // want `Bool: fails ambient-read`

func FromBool(b bool) uint8 { return *(*uint8)(unsafe.Pointer(&b)) } // want `FromBool: proven$`

type held struct{ B bool }

func FromBoolField(p *held) uint8 { return (*struct{ N uint8 })(unsafe.Pointer(p)).N } // want `FromBoolField: proven$`

func FromBools(b [4]bool) uint8 { return (*[4]uint8)(unsafe.Pointer(&b))[1] } // want `FromBools: proven$`

func WriteBool(b bool) bool { // want `WriteBool: fails ambient-read`
	*(*uint8)(unsafe.Pointer(&b)) = 2
	return b
}

func IncrementBool(b bool) bool { // want `IncrementBool: fails ambient-read`
	(*[1]uint8)(unsafe.Pointer(&b))[0]++
	return b
}

func RangeBool(b bool) bool { // want `RangeBool: fails ambient-read`
	for *(*uint8)(unsafe.Pointer(&b)) = range 3 {
	}
	return b
}

func SliceBool(b bool) []uint8 { return (*[1]uint8)(unsafe.Pointer(&b))[:] } // want `SliceBool: fails ambient-read`

type flag uint8

func (f *flag) Raise() { *f = 2 } // want `Raise: fails argument-changing\(this\)$`

func RaiseBool(b bool) bool { // want `RaiseBool: fails ambient-read`
	(*(*flag)(unsafe.Pointer(&b))).Raise()
	return b
}

func PointerToBool(b bool) uint8 { // want `PointerToBool: fails ambient-read`
	p := (*uint8)(unsafe.Pointer(&b))
	return *p
}

func SliceOfBools(b []bool) []uint8 { return *(*[]uint8)(unsafe.Pointer(&b)) } // want `SliceOfBools: fails ambient-read`

// Where the code doesn't show what the pointer was made from, it can be to
// anything.

func Unseen(p unsafe.Pointer) int { return *(*int)(p) } // want `Unseen: fails ambient-read, ambient-write, .*\(p\)`

type holder struct{ P unsafe.Pointer }

func UnseenField(h holder) int { return *(*int)(h.P) } // want `UnseenField: fails ambient-read`

func give(p *int) unsafe.Pointer { return unsafe.Pointer(p) } // want `give: proven$`

func UnseenResult(p *int) int { return *(*int)(give(p)) } // want `UnseenResult: fails ambient-read`

func UnseenInLiteral() func(unsafe.Pointer) int { // want `UnseenInLiteral: fails ambient-read`
	return func(p unsafe.Pointer) int { return *(*int)(p) }
}

func UnseenInterface(x any) int { return *(*int)(x.(unsafe.Pointer)) } // want `UnseenInterface: fails ambient-read`

// A local variable shows what each assignment of it was made from, unless
// code can assign it through a pointer.

func Variable(f float64) uint64 { // want `Variable: proven$`
	p := unsafe.Pointer(&f)
	return *(*uint64)(p)
}

func VariableOfVariable(f float64) uint64 { // want `VariableOfVariable: proven$`
	var p unsafe.Pointer
	p = unsafe.Pointer(&f)
	q := p
	p = q
	return *(*uint64)((unsafe.Pointer)((q)))
}

func Captured(f float64) uint64 { // want `Captured: proven$`
	p := unsafe.Pointer(&f)
	return func() uint64 { return *(*uint64)(p) }()
}

func VariableOfPointer(q *int) uintptr { // want `VariableOfPointer: fails ambient-read, identity-reading\(q\)$`
	p := unsafe.Pointer(&q)
	return *(*uintptr)(p)
}

func OneOfTwo(f float64, q *int, c bool) uint64 { // want `OneOfTwo: fails ambient-read, identity-reading\(f\), identity-reading\(q\)$`
	p := unsafe.Pointer(&f)
	if c {
		p = unsafe.Pointer(&q)
	}
	return *(*uint64)(p)
}

func Reassigned(p unsafe.Pointer, f float64, c bool) uint64 { // want `Reassigned: fails ambient-read`
	if c {
		p = unsafe.Pointer(&f)
	}
	return *(*uint64)(p)
}

func Addressed(f float64, q *int) uint64 { // want `Addressed: fails ambient-read`
	p := unsafe.Pointer(&f)
	at := &p
	*at = unsafe.Pointer(&q)
	return *(*uint64)(p)
}

// A return statement assigns the named results, which a deferred function
// literal then reads.

func NamedResult(f float64) (p unsafe.Pointer, n uint64) { // want `NamedResult: proven$`
	defer func() { n = *(*uint64)(p) }()
	return unsafe.Pointer(&f), 0
}

func NamedResultOfPointer(f float64, q *int) (p unsafe.Pointer, n uint64) { // want `NamedResultOfPointer: fails ambient-read, .*identity-reading\(q\)$`
	defer func() { n = *(*uint64)(p) }()
	p = unsafe.Pointer(&f)
	return unsafe.Pointer(&q), 0
}

func giveTwo(p *int) (unsafe.Pointer, uint64) { return unsafe.Pointer(p), 0 } // want `giveTwo: proven$`

func NamedResultOfCall(q *int) (p unsafe.Pointer, n uint64) { // want `NamedResultOfCall: fails ambient-read`
	defer func() { n = *(*uint64)(p) }()
	return giveTwo(q)
}

func Ranged(ps []unsafe.Pointer) int { // want `Ranged: fails ambient-read`
	n := 0
	for _, p := range ps {
		n += *(*int)(p)
	}
	return n
}

// What was read keeps the code that it brings.

type clock struct{ at *int }

func (c clock) Tick() { *c.at = 1 } // want `Tick: fails argument-changing\(this\)$`

type ticker interface{ Tick() }

type holds struct{ I ticker }

type alsoHolds struct{ J ticker }

func RunsHeld(p *int) { // want `RunsHeld: fails argument-changing\(p\)$`
	h := holds{clock{p}}
	(*alsoHolds)(unsafe.Pointer(&h)).J.Tick()
}

var count int

type counter struct{}

func (counter) Tick() { count++ } // want `Tick: fails ambient-read, ambient-write$`

func RunsHeldCounter() { // want `RunsHeldCounter: fails ambient-read, ambient-write$`
	h := holds{counter{}}
	(*alsoHolds)(unsafe.Pointer(&h)).J.Tick()
}

func RunsHeldInPlace() { // want `RunsHeldInPlace: fails ambient-read, ambient-write$`
	h := holds{counter{}}
	p := unsafe.Pointer(&h)
	(*holds)(p).I.Tick()
}

func RunsPassed(h holds) { (*alsoHolds)(unsafe.Pointer(&h)).J.Tick() } // want `RunsPassed: proven; runs code through h$`

// A package-level variable filled so holds what the runtime chose.

var one = 1

var pointerToOne = &one

var addressOfOne = *(*uintptr)(unsafe.Pointer(&pointerToOne))

func AddressOfOne() bool { return addressOfOne == 0 } // want `AddressOfOne: fails ambient-read$`

// A type parameter is judged by every type that its constraint allows.

type floating interface{ ~float64 }

type word interface{ ~int64 | ~float64 }

type reference interface{ ~*int }

type either interface{ ~uintptr | ~*int }

type raw interface{ ~unsafe.Pointer }

func BitsOf[F floating](f F) uint64 { return *(*uint64)(unsafe.Pointer(&f)) } // want `BitsOf: proven$`

func WordAs[F word, U word](f F) U { return *(*U)(unsafe.Pointer(&f)) } // want `WordAs: proven$`

func AsItself[E any](x E) E { return *(*E)(unsafe.Pointer(&x)) } // want `AsItself: proven$`

func SliceAsItself[E any](x []E) []E { return *(*[]E)(unsafe.Pointer(&x)) } // want `SliceAsItself: proven$`

func SliceOfFloating[F floating](x []F) []float64 { return *(*[]float64)(unsafe.Pointer(&x)) } // want `SliceOfFloating: proven$`

func SliceOfWord[W ~int32 | ~int64](x []W) []int64 { return *(*[]int64)(unsafe.Pointer(&x)) } // want `SliceOfWord: fails ambient-read`

func SliceAsOther[E, F any](x []E) []F { return *(*[]F)(unsafe.Pointer(&x)) } // want `SliceAsOther: fails ambient-read`

func AsOther[E, F any](x E) F { return *(*F)(unsafe.Pointer(&x)) } // want `AsOther: fails ambient-read`

func AddressOfAny[E any](x E) uintptr { return *(*uintptr)(unsafe.Pointer(&x)) } // want `AddressOfAny: fails ambient-read`

func AddressOf[P reference](p P) uintptr { return *(*uintptr)(unsafe.Pointer(&p)) } // want `AddressOf: fails ambient-read, identity-reading\(p\)$`

func AddressOfEither[P either](p P) uintptr { return *(*uintptr)(unsafe.Pointer(&p)) } // want `AddressOfEither: fails ambient-read, identity-reading\(p\)$`

func PointerFrom[P reference](u uintptr) P { return *(*P)(unsafe.Pointer(&u)) } // want `PointerFrom: fails ambient-read$`

func LargerOf[F ~int32 | ~int64](f F) int64 { return *(*int64)(unsafe.Pointer(&f)) } // want `LargerOf: fails ambient-read$`

func InArray[F floating](a [2]F) [2]uint64 { return *(*[2]uint64)(unsafe.Pointer(&a)) } // want `InArray: fails ambient-read`

func ToPointerType[P ~*uint64](f float64) uint64 { return *(*uint64)(P(unsafe.Pointer(&f))) } // want `ToPointerType: proven$`

func ToLargerPointerType[P ~*[2]int](p *int) P { return P(unsafe.Pointer(p)) } // want `ToLargerPointerType: fails ambient-read$`

func FromPointerType[P ~*float64](p P) uint64 { return *(*uint64)(unsafe.Pointer(p)) } // want `FromPointerType: proven$`

func FromLargerPointerType[P ~*float32 | ~*float64](p P) uint64 { return *(*uint64)(unsafe.Pointer(p)) } // want `FromLargerPointerType: fails ambient-read$`

func ThroughRaw[R raw](f float64) uint64 { return *(*uint64)(R(unsafe.Pointer(&f))) } // want `ThroughRaw: proven$`

func UnseenRaw[R raw](r R) int { return *(*int)(r) } // want `UnseenRaw: fails ambient-read`

func UnseenRawOrPointer[R ~unsafe.Pointer | ~*int](r R) int { return *(*int)(unsafe.Pointer(r)) } // want `UnseenRawOrPointer: fails ambient-read`
