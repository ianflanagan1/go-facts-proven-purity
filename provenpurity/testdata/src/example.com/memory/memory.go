// Package memory states that code which makes a pointer from a number, or
// moves one past what it points to, reaches memory that nothing passes it:
// the runtime chooses what lies there, so the code reads the runtime's
// choice, and where it assigns what the pointer points to, it can change
// anything.
package memory

import "unsafe"

type T struct{ N int }

// A pointer made from a number is to whatever the runtime put at that
// address, whether the code reads what is there or only gives the pointer.

func FromNumber(u uintptr) int { return *(*int)(unsafe.Pointer(u)) } // want `FromNumber: fails mutable-ambient-read$`

func FieldFromNumber(u uintptr) int { return (*T)(unsafe.Pointer(u)).N } // want `FieldFromNumber: fails mutable-ambient-read$`

func Pointer(u uintptr) unsafe.Pointer { return unsafe.Pointer(u) } // want `Pointer: fails mutable-ambient-read$`

func TypedPointer(u uintptr) *int { return (*int)(unsafe.Pointer(u)) } // want `TypedPointer: fails mutable-ambient-read$`

// What the call gives doesn't show the type of what it points to either.

func ThroughPointer(u uintptr) int { return *(*int)(Pointer(u)) } // want `ThroughPointer: fails mutable-ambient-read, ambient-write, within-run-platform-variance$`

type address uintptr

type pointer unsafe.Pointer

func Named(a address) pointer { return pointer(a) } // want `Named: fails mutable-ambient-read$`

func Parenthesized(u uintptr) unsafe.Pointer { return (unsafe.Pointer)((u)) } // want `Parenthesized: fails mutable-ambient-read$`

func InLiteral() func(uintptr) int { // want `InLiteral: fails mutable-ambient-read$`
	return func(u uintptr) int { return *(*int)(unsafe.Pointer(u)) }
}

func Taken() func(uintptr) int { return FromNumber } // want `Taken: fails mutable-ambient-read$`

// Assigning what it points to can change what anything holds.

func Write(u uintptr) { *(*int)(unsafe.Pointer(u)) = 1 } // want `Write: fails mutable-ambient-read, ambient-write$`

func WriteField(u uintptr) { (*T)(unsafe.Pointer(u)).N = 1 } // want `WriteField: fails mutable-ambient-read, ambient-write$`

func WriteThroughVariable(u uintptr) { // want `WriteThroughVariable: fails mutable-ambient-read, ambient-write$`
	p := (*T)(unsafe.Pointer(u))
	p.N = 1
}

func WriteElement(u uintptr) { (*[2]int)(unsafe.Pointer(u))[0] = 1 } // want `WriteElement: fails mutable-ambient-read, ambient-write$`

// A func value that lies there is code the check can't tell.

func Run(u uintptr) { (*(*func())(unsafe.Pointer(u)))() } // want `Run: fails mutable-ambient-read, ambient-write, within-run-platform-variance$`

// Arithmetic on an address reads the address, then makes a pointer from a
// number.

func Next(p *int) int { // want `Next: fails mutable-ambient-read, identity-reading\(p\)$`
	return *(*int)(unsafe.Pointer(uintptr(unsafe.Pointer(p)) + unsafe.Sizeof(*p)))
}

func WriteNext(p *int) { // want `WriteNext: fails mutable-ambient-read, ambient-write, identity-reading\(p\)$`
	*(*int)(unsafe.Pointer(uintptr(unsafe.Pointer(p)) + unsafe.Sizeof(*p))) = 1
}

// A package-level variable filled so holds what the runtime chose.

var origin = unsafe.Pointer(uintptr(8))

func Origin() bool { return origin == nil } // want `Origin: fails mutable-ambient-read$`

// The functions of package unsafe that take a length or an offset can reach
// past what the pointer they are given points to, too.

func Add(p *int, n int) int { return *(*int)(unsafe.Add(unsafe.Pointer(p), n)) } // want `Add: fails mutable-ambient-read`

func WriteAdd(p *int, n int) { *(*int)(unsafe.Add(unsafe.Pointer(p), n)) = 1 } // want `WriteAdd: fails mutable-ambient-read, ambient-write`

func Slice(p *int, n int) []int { return unsafe.Slice(p, n) } // want `Slice: fails mutable-ambient-read`

func String(p *byte, n int) string { return unsafe.String(p, n) } // want `String: fails mutable-ambient-read`

// Converting a pointer, or nil, makes none from a number: what the result
// points to is what the pointer did.

func Nil() unsafe.Pointer { return unsafe.Pointer(nil) } // want `Nil: proven$`

func SamePointer(p *T) unsafe.Pointer { return unsafe.Pointer(p) } // want `SamePointer: proven$`

func ReadSame(p *T) int { return (*T)(unsafe.Pointer(p)).N } // want `ReadSame: proven$`

func WriteSame(p *T) { (*T)(unsafe.Pointer(p)).N = 1 } // want `WriteSame: fails argument-changing\(p\)$`

func Number(a address) uintptr { return uintptr(a) } // want `Number: proven$`
