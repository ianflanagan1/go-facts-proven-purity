// Package starts states that a string or a slice that code makes from where a
// slice's storage starts is proven only where the call takes its start
// straight from the slice and no more from there than the slice holds. Such a
// string shares the slice's bytes, and is judged as one that a reread gives.
// A pointer to the start that the code has alone can be to anything.
package starts

import "unsafe"

// A string of as many bytes as the slice holds, from where they start, has the
// slice's own bytes.

func View(b []byte) string { return unsafe.String(unsafe.SliceData(b), len(b)) } // want `View: proven; a string can share b$`

type octets []byte

type text string

func Named(b octets) text { return text(unsafe.String(unsafe.SliceData(b), len(b))) } // want `Named: proven; a string can share b$`

func Parenthesized(b []byte) string { return unsafe.String((unsafe.SliceData((b))), (len(b))) } // want `Parenthesized: proven; a string can share b$`

func ViewOf[B ~[]byte](b B) string { return unsafe.String(unsafe.SliceData(b), len(b)) } // want `ViewOf: proven; a string can share b$`

type buffer struct {
	B []byte
	N int
}

func (b *buffer) Text() string { return unsafe.String(unsafe.SliceData(b.B), len(b.B)) } // want `Text: proven; a string can share this$`

func Element(bs [][]byte, i int) string { return unsafe.String(unsafe.SliceData(bs[i]), len(bs[i])) } // want `Element: proven; a string can share bs$`

func Part(b []byte, i int) string { return unsafe.String(unsafe.SliceData(b[i:]), len(b[i:])) } // want `Part: proven; a string can share b$`

func Passes(b []byte) string { return View(b) } // want `Passes: proven; a string can share b$`

func Empty() string { // want `Empty: proven$`
	var b []byte
	return unsafe.String(unsafe.SliceData(b), len(b))
}

// What the function built, and only it can change, is fixed once nothing
// changes it any more.

func Build(n int) string { // want `Build: proven$`
	b := make([]byte, n)
	for i := range b {
		b[i] = 'a'
	}
	return unsafe.String(unsafe.SliceData(b), len(b))
}

func ChangedAfter() int { // want `ChangedAfter: fails mutable-ambient-read`
	b := []byte("a")
	m := map[string]int{unsafe.String(unsafe.SliceData(b), len(b)): 1}
	b[0] = 'b'
	return m["b"]
}

func ChangedParameterAfter(b []byte) int { // want `ChangedParameterAfter: fails mutable-ambient-read, .*argument-changing\(b\)`
	m := map[string]int{unsafe.String(unsafe.SliceData(b), len(b)): 1}
	b[0] = 'b'
	return m["b"]
}

func GivesBoth() ([]byte, string) { // want `GivesBoth: fails mutable-ambient-read`
	b := []byte("a")
	return b, unsafe.String(unsafe.SliceData(b), len(b))
}

func AsValue() func([]byte) string { return View } // want `AsValue: fails mutable-ambient-read`

var table = []byte("abc")

func OfVariable() string { return unsafe.String(unsafe.SliceData(table), len(table)) } // want `OfVariable: fails mutable-ambient-read`

var key = unsafe.String(unsafe.SliceData(table), len(table))

func Key() string { return key } // want `Key: fails mutable-ambient-read`

// A string of a string's own bytes shares no slice's.

func Twice(s string) string { return unsafe.String(unsafe.StringData(s), len(s)) } // want `Twice: proven$`

// A slice of as many elements as the slice holds, from where they start, is
// the slice.

func Same(b []int) []int { return unsafe.Slice(unsafe.SliceData(b), len(b)) } // want `Same: proven$`

func SetThrough(b []int) { unsafe.Slice(unsafe.SliceData(b), len(b))[0] = 1 } // want `SetThrough: fails argument-changing\(b\)$`

func SetInCopy(b []int) []int { // want `SetInCopy: proven$`
	c := append([]int(nil), b...)
	unsafe.Slice(unsafe.SliceData(c), len(c))[0] = 1
	return c
}

// A count that isn't the length of the same slice can take what lies past it,
// and whether so long a count panics turns on the address that the start is.

func Longer(b []byte, n int) string { return unsafe.String(unsafe.SliceData(b), n) } // want `Longer: fails mutable-ambient-read, identity-reading\(b\)$`

func OfOther(b []byte, c []byte) string { return unsafe.String(unsafe.SliceData(b), len(c)) } // want `OfOther: fails mutable-ambient-read, identity-reading\(b\)$`

func Room(b []byte) string { return unsafe.String(unsafe.SliceData(b), cap(b)) } // want `Room: fails mutable-ambient-read, identity-reading\(b\)$`

func OneMore(b []byte) string { return unsafe.String(unsafe.SliceData(b), len(b)+1) } // want `OneMore: fails mutable-ambient-read, identity-reading\(b\)$`

func OfField(p *buffer, q *buffer) string { return unsafe.String(unsafe.SliceData(p.B), len(q.B)) } // want `OfField: fails mutable-ambient-read, identity-reading\(p\)$`

func OfElement(bs [][]byte, i int, j int) string { return unsafe.String(unsafe.SliceData(bs[i]), len(bs[j])) } // want `OfElement: fails mutable-ambient-read, identity-reading\(bs\)$`

func next(b *[]byte) []byte { // want `next: fails argument-changing\(b\)$`
	*b = (*b)[1:]
	return *b
}

func OfCall(b []byte) string { return unsafe.String(unsafe.SliceData(next(&b)), len(next(&b))) } // want `OfCall: fails mutable-ambient-read, identity-reading\(b\)$`

func length(b []byte) int { return len(b) } // want `length: proven$`

func ByOwnLength(b []byte) string { return unsafe.String(unsafe.SliceData(b), length(b)) } // want `ByOwnLength: fails mutable-ambient-read, identity-reading\(b\)$`

func len8(b []byte) int { // want `len8: proven$`
	len := func([]byte) int { return 8 }
	return len(b)
}

func Shadowed(b []byte) string { // want `Shadowed: fails mutable-ambient-read`
	len := func([]byte) int { return 8 }
	return unsafe.String(unsafe.SliceData(b), len(b))
}

func LongerSlice(b []int, n int) []int { return unsafe.Slice(unsafe.SliceData(b), n) } // want `LongerSlice: fails mutable-ambient-read, identity-reading\(b\)$`

func SetPast(b []int, n int) { unsafe.Slice(unsafe.SliceData(b), n)[n-1] = 1 } // want `SetPast: fails mutable-ambient-read, ambient-write, argument-changing\(b\), identity-reading\(b\)$`

// A start that the code has first isn't the slice's any more for sure.

func Kept(b []byte) string { // want `Kept: fails mutable-ambient-read, identity-reading\(b\)$`
	p := unsafe.SliceData(b)
	return unsafe.String(p, len(b))
}

func Converted(b []byte) string { // want `Converted: fails mutable-ambient-read`
	return unsafe.String((*byte)(unsafe.Pointer(unsafe.SliceData(b))), len(b))
}

func FirstElement(b []byte) string { return unsafe.String(&b[0], len(b)) } // want `FirstElement: fails mutable-ambient-read, identity-reading\(b\)$`

func OfPointer(p *byte, n int) string { return unsafe.String(p, n) } // want `OfPointer: fails mutable-ambient-read, identity-reading\(p\)$`

func SliceOfPointer(p *int, n int) []int { return unsafe.Slice(p, n) } // want `SliceOfPointer: fails mutable-ambient-read, identity-reading\(p\)$`

func SetByPointer(p *int, n int) { unsafe.Slice(p, n)[n-1] = 1 } // want `SetByPointer: fails mutable-ambient-read, ambient-write, argument-changing\(p\), identity-reading\(p\)$`

// The start of a slice with room for no element is where the runtime chose.

func Start(b []byte) *byte { return unsafe.SliceData(b) } // want `Start: fails mutable-ambient-read$`

func First(b []byte) byte { return *unsafe.SliceData(b) } // want `First: fails mutable-ambient-read$`

func SetFirst(b []byte) { *unsafe.SliceData(b) = 1 } // want `SetFirst: fails mutable-ambient-read, ambient-write, argument-changing\(b\)$`

// No code may change a string's bytes, which the check can't tell of a
// pointer to them, or of a slice of them.

func StringStart(s string) *byte { return unsafe.StringData(s) } // want `StringStart: fails mutable-ambient-read`

func Bytes(s string) []byte { return unsafe.Slice(unsafe.StringData(s), len(s)) } // want `Bytes: fails mutable-ambient-read`

func SetByte(s string) { unsafe.Slice(unsafe.StringData(s), len(s))[0] = 'a' } // want `SetByte: fails mutable-ambient-read, ambient-write`
