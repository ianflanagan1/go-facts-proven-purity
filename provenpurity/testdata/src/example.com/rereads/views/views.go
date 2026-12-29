// Package views states that a string that shares the bytes of a slice, as a
// slice's storage reread as a string gives, is proven only where the check
// shows that nothing changes those bytes once the string is made. Where a
// caller passed the slice, the verdict names the parameter, and the caller
// answers for what it does with the bytes afterwards.
package views

import "unsafe"

// A string made from a slice that the caller passed shares the caller's bytes.

func View(b []byte) string { return *(*string)(unsafe.Pointer(&b)) } // want `View: proven; a string can share b$`

type octets []byte

type text string

func Named(b octets) text { return *(*text)(unsafe.Pointer(&b)) } // want `Named: proven; a string can share b$`

func Length(b []byte) int { return len(*(*string)(unsafe.Pointer(&b))) } // want `Length: proven; a string can share b$`

func FirstByte(b []byte) byte { return (*(*string)(unsafe.Pointer(&b)))[0] } // want `FirstByte: proven; a string can share b$`

func Variable(b []byte) string { // want `Variable: proven; a string can share b$`
	p := unsafe.Pointer(&b)
	return *(*string)(p)
}

func Bools(b []bool) string { return *(*string)(unsafe.Pointer(&b)) } // want `Bools: proven; a string can share b$`

func Signed(b []int8) string { return *(*string)(unsafe.Pointer(&b)) } // want `Signed: proven; a string can share b$`

type buffer struct {
	B []byte
	N int
}

func (b *buffer) Text() string { return *(*string)(unsafe.Pointer(&b.B)) } // want `Text: proven; a string can share this$`

func (b *buffer) Set(c byte) { b.B[0] = c } // want `Set: fails argument-changing\(this\)$`

func Field(p *buffer) string { return (*struct{ S string })(unsafe.Pointer(p)).S } // want `Field: proven; a string can share p$`

func ViewOf[B ~[]byte](b B) string { return *(*string)(unsafe.Pointer(&b)) } // want `ViewOf: proven; a string can share b$`

func Either[T ~string | ~[]byte](x T) string { return *(*string)(unsafe.Pointer(&x)) } // want `Either: proven; a string can share x$`

func AsEither[T ~string | ~[]byte](b []byte) T { return *(*T)(unsafe.Pointer(&b)) } // want `AsEither: proven; a string can share b$`

// A caller that passes its own parameter on has its caller answer.

func Passes(b []byte) string { return View(b) } // want `Passes: proven; a string can share b$`

func PassesField(p *buffer) string { return p.Text() } // want `PassesField: proven; a string can share p$`

func PassesEach(bs [][]byte) map[string]int { // want `PassesEach: proven; a string can share bs$`
	counts := map[string]int{}
	for _, b := range bs {
		counts[View(b)]++
	}
	return counts
}

func PassesInLiteral(b []byte) string { return func() string { return View(b) }() } // want `PassesInLiteral: proven; a string can share b$`

func PassesPart(b []byte, c []byte) string { return View(b[1:]) + string(c) } // want `PassesPart: proven; a string can share b$`

// A string of what is no slice's bytes shares nothing.

func Twice(s string) string { return *(*string)(unsafe.Pointer(&s)) } // want `Twice: proven$`

func OfString(s string) string { return Either(s) } // want `OfString: proven$`

// What the function built, and only it can change, is fixed once nothing
// changes it any more.

func Build(n int) string { // want `Build: proven$`
	b := make([]byte, n)
	for i := range b {
		b[i] = 'a'
	}
	return *(*string)(unsafe.Pointer(&b))
}

func BuildByCall(s string) string { // want `BuildByCall: proven$`
	b := append([]byte(s), '!')
	(&buffer{B: b, N: 0}).Set('a')
	return View(b)
}

func BuildInArgument(s string) string { return View(append([]byte(s), '!')) } // want `BuildInArgument: proven$`

func BuildInArray(c byte) string { // want `BuildInArray: proven$`
	var a [4]byte
	i := len(a)
	for c > 0 {
		i--
		a[i] = '0' + c%10
		c /= 10
	}
	b := a[i:]
	return View(b)
}

func BuildInField(s string) string { // want `BuildInField: proven$`
	p := &buffer{}
	p.B = append(p.B, s...)
	return p.Text()
}

func BuildForCall(n int) int { // want `BuildForCall: proven$`
	b := make([]byte, n)
	return Length(b)
}

func Forgotten(s string) string { // want `Forgotten: proven$`
	b := []byte(s)
	t := View(b)
	b = nil
	return t
}

func ChangedBeforeOnly(b []byte) string { // want `ChangedBeforeOnly: fails argument-changing\(b\); a string can share b$`
	b[0] = 'a'
	return View(b)
}

// A call that changes the bytes and makes the string says nothing of which it
// does first.

func ChangedByTheCall() string { return ChangedBeforeOnly([]byte("a")) } // want `ChangedByTheCall: fails mutable-ambient-read`

func EachItsOwn(ss []string) []string { // want `EachItsOwn: proven$`
	var views []string
	for _, s := range ss {
		views = append(views, BuildInArgument(s))
	}
	return views
}

// Once a string shares bytes, a change to them changes the string, which a
// map that holds it can then find or not, by a seed that the runtime chose.

func ChangedAfter() int { // want `ChangedAfter: fails mutable-ambient-read`
	b := []byte("a")
	m := map[string]int{View(b): 1}
	b[0] = 'b'
	return m["b"]
}

func ChangedAfterReread() int { // want `ChangedAfterReread: fails mutable-ambient-read`
	b := []byte("a")
	m := map[string]int{*(*string)(unsafe.Pointer(&b)): 1}
	b[0] = 'b'
	return m["b"]
}

func ChangedArrayAfter() int { // want `ChangedArrayAfter: fails mutable-ambient-read`
	a := [1]byte{'a'}
	b := a[:]
	m := map[string]int{View(b): 1}
	a[0] = 'b'
	return m["b"]
}

func ChangedWholeArrayAfter() int { // want `ChangedWholeArrayAfter: fails mutable-ambient-read`
	a := [1]byte{'a'}
	b := a[:]
	m := map[string]int{View(b): 1}
	a = [1]byte{'b'}
	return m["b"]
}

func IncrementedAfter() int { // want `IncrementedAfter: fails mutable-ambient-read`
	a := struct{ A [1]byte }{[1]byte{'a'}}
	b := a.A[:]
	m := map[string]int{View(b): 1}
	a.A[0]++
	return m["b"]
}

func RangedAfter() int { // want `RangedAfter: fails mutable-ambient-read`
	a := [1]byte{'a'}
	b := a[:]
	m := map[string]int{View(b): 1}
	for _, a[0] = range []byte("b") {
	}
	return m["b"]
}

func set(b []byte, c byte) { b[0] = c } // want `set: fails argument-changing\(b\)$`

func ChangedByCallAfter() int { // want `ChangedByCallAfter: fails mutable-ambient-read`
	b := []byte("a")
	m := map[string]int{View(b): 1}
	set(b, 'b')
	return m["b"]
}

func CopiedOverAfter() int { // want `CopiedOverAfter: fails mutable-ambient-read`
	b := []byte("a")
	m := map[string]int{View(b): 1}
	copy(b, "b")
	return m["b"]
}

func ChangedUnderOtherName() int { // want `ChangedUnderOtherName: fails mutable-ambient-read`
	b := []byte("a")
	c := b
	m := map[string]int{View(b): 1}
	c[0] = 'b'
	return m["b"]
}

func ChangedByMethodAfter() int { // want `ChangedByMethodAfter: fails mutable-ambient-read`
	b := &buffer{B: []byte("a"), N: 0}
	m := map[string]int{b.Text(): 1}
	b.Set('b')
	return m["b"]
}

func ChangedInLoop(ss []string) int { // want `ChangedInLoop: fails mutable-ambient-read`
	m := map[string]int{}
	b := make([]byte, 1)
	for _, s := range ss {
		copy(b, s)
		m[View(b)]++
	}
	return m["b"]
}

func RangedArrays(as [][1]byte) int { // want `RangedArrays: fails mutable-ambient-read`
	m := map[string]int{}
	for _, a := range as {
		b := a[:]
		m[View(b)]++
	}
	return m["b"]
}

func CountedArray() int { // want `CountedArray: fails mutable-ambient-read`
	m := map[string]int{}
	for a := [1]byte{'a'}; a[0] < 'c'; a[0]++ {
		b := a[:]
		m[View(b)]++
	}
	return m["b"]
}

func ChangedByGoto() int { // want `ChangedByGoto: fails mutable-ambient-read`
	m := map[string]int{}
	b := make([]byte, 1)
again:
	b[0]++
	m[View(b)]++
	if b[0] < 9 {
		goto again
	}
	return m["b"]
}

func ChangedByLiteral() int { // want `ChangedByLiteral: fails mutable-ambient-read`
	b := []byte("a")
	change := func() { b[0] = 'b' }
	m := map[string]int{View(b): 1}
	change()
	return m["b"]
}

func ChangedEachCall() int { // want `ChangedEachCall: fails mutable-ambient-read`
	b := []byte("a")
	m := map[string]int{}
	count := func() {
		b[0]++
		m[View(b)]++
	}
	count()
	count()
	return m["b"]
}

func ChangedDeferred() (m map[string]int) { // want `ChangedDeferred: fails mutable-ambient-read`
	b := []byte("a")
	defer set(b, 'b')
	return map[string]int{View(b): 1}
}

func ChangedInSameStatement() string { // want `ChangedInSameStatement: fails mutable-ambient-read`
	b := []byte("a")
	var s string
	b[0], s = 'b', View(b)
	return s
}

func ChangedParameterAfter(b []byte) int { // want `ChangedParameterAfter: fails mutable-ambient-read, .*argument-changing\(b\)`
	m := map[string]int{View(b): 1}
	b[0] = 'b'
	return m["b"]
}

func viewAndSet(b []byte, c []byte) string { // want `viewAndSet: fails argument-changing\(c\); a string can share b$`
	s := View(b)
	c[0] = 'b'
	return s
}

func PassedTwice() string { // want `PassedTwice: fails mutable-ambient-read`
	b := []byte("a")
	return viewAndSet(b, b)
}

func PassedApart() string { return viewAndSet([]byte("a"), []byte("a")) } // want `PassedApart: proven$`

// Code that has the bytes besides the string can change them later.

type pair struct {
	B []byte
	S string
}

func GivesBoth() ([]byte, string) { // want `GivesBoth: fails mutable-ambient-read`
	b := []byte("a")
	return b, View(b)
}

func GivesPair() pair { // want `GivesPair: fails mutable-ambient-read`
	b := []byte("a")
	return pair{b, View(b)}
}

func GivesNamed() (b []byte, s string) { // want `GivesNamed: fails mutable-ambient-read`
	b = []byte("a")
	s = View(b)
	return
}

func GivesLiteral() (func() []byte, string) { // want `GivesLiteral: fails mutable-ambient-read`
	b := []byte("a")
	return func() []byte { return b }, View(b)
}

func StoresBoth(p *pair) { // want `StoresBoth: fails mutable-ambient-read, .*argument-changing\(p\)`
	b := []byte("a")
	p.B = b
	p.S = View(b)
}

func Sends(c chan<- []byte) string { // want `Sends: fails mutable-ambient-read`
	b := []byte("a")
	c <- b
	return View(b)
}

func HandsOver(f func(string, []byte)) { // want `HandsOver: fails mutable-ambient-read, .*; runs code through f$`
	b := []byte("a")
	f(View(b), b)
}

type sink interface{ Put([]byte) }

func HandsToMethod(s sink) string { // want `HandsToMethod: fails mutable-ambient-read, .*; runs code through s$`
	b := []byte("a")
	s.Put(b)
	return View(b)
}

func HandsString(f func(string)) { // want `HandsString: proven; runs code through f$`
	b := []byte("a")
	f(View(b))
}

// Whoever passed the bytes knows where the call put them.

func GivesPassed(b []byte) ([]byte, string) { return b, View(b) } // want `GivesPassed: proven; a string can share b$`

func ChangesGiven() int { // want `ChangesGiven: fails mutable-ambient-read`
	b, s := GivesPassed([]byte("a"))
	m := map[string]int{s: 1}
	b[0] = 'b'
	return m["b"]
}

func StoresPassed(p *pair, b []byte) { // want `StoresPassed: fails argument-changing\(p\); a string can share b$`
	p.B = b
	p.S = View(b)
}

func ChangesStored() int { // want `ChangesStored: fails mutable-ambient-read`
	p := &pair{B: nil, S: ""}
	StoresPassed(p, []byte("a"))
	m := map[string]int{p.S: 1}
	p.B[0] = 'b'
	return m["b"]
}

// Code that a caller supplies can change what it gave or passed later.

func Given(f func() []byte) string { return View(f()) } // want `Given: fails mutable-ambient-read`

type source interface{ Next() []byte }

func GivenByMethod(s source) string { return View(s.Next()) } // want `GivenByMethod: fails mutable-ambient-read`

func Ranged(chunks func(func([]byte) bool)) map[string]int { // want `Ranged: fails mutable-ambient-read`
	m := map[string]int{}
	for b := range chunks {
		m[View(b)]++
	}
	return m
}

func Walked(walk func(func([]byte))) map[string]int { // want `Walked: fails mutable-ambient-read`
	m := map[string]int{}
	walk(func(b []byte) { m[View(b)]++ })
	return m
}

func counter() func() []byte { // want `counter: proven$`
	b := []byte("a")
	return func() []byte {
		b[0]++
		return b
	}
}

func ChangedByGiver() int { // want `ChangedByGiver: fails mutable-ambient-read`
	next := counter()
	m := map[string]int{View(next()): 1}
	next()
	return m["b"]
}

// Where code takes such a function as a value, or puts a value with such a
// method in an interface, nothing says whose bytes a string shares.

func AsValue() func([]byte) string { return View } // want `AsValue: fails mutable-ambient-read`

func InLiteral() func([]byte) string { return func(b []byte) string { return View(b) } } // want `InLiteral: fails mutable-ambient-read`

func Bound(b *buffer) func() string { return b.Text } // want `Bound: fails mutable-ambient-read`

type viewed struct{ B []byte }

func (v viewed) Text() string { return View(v.B) } // want `Text: proven; a string can share this$`

func Makes(b []byte) viewed { return viewed{b} } // want `Makes: proven$`

func InInterface(b []byte) any { return viewed{b} } // want `InInterface: fails mutable-ambient-read`

func CallsMade(b []byte) string { return Makes(b).Text() } // want `CallsMade: proven; a string can share b$`

// Initialization fills a package-level variable before any function runs, and
// nothing says what changes its bytes in between.

var table = []byte("abc")

func OfVariable() string { return View(table) } // want `OfVariable: fails mutable-ambient-read`

var key = View([]byte("a"))

func Key() string { return key } // want `Key: fails mutable-ambient-read`

var built = Build(3)

func Built() string { return built } // want `Built: proven$`

// Only a string that the code loads at once, and can't write, shares bytes
// that are a slice's.

func Pointer(b []byte) *string { return (*string)(unsafe.Pointer(&b)) } // want `Pointer: fails mutable-ambient-read`

func ThroughPointer(b []byte) string { // want `ThroughPointer: fails mutable-ambient-read`
	s := (*string)(unsafe.Pointer(&b))
	return *s
}

func OfAddress(b []byte) *string { return &*(*string)(unsafe.Pointer(&b)) } // want `OfAddress: fails mutable-ambient-read`

func Overwrites(b []byte) []byte { // want `Overwrites: fails mutable-ambient-read`
	*(*string)(unsafe.Pointer(&b)) = "a"
	return b
}

func OverwritesField(p *buffer) { (*struct{ S string })(unsafe.Pointer(p)).S = "a" } // want `OverwritesField: fails mutable-ambient-read`

func Appends(b []byte) []byte { // want `Appends: fails mutable-ambient-read`
	*(*string)(unsafe.Pointer(&b)) += "a"
	return b
}

func InPlace(p *[]byte) string { return **(**string)(unsafe.Pointer(&p)) } // want `InPlace: fails mutable-ambient-read`

func InSlice(bs [][]byte) []string { return *(*[]string)(unsafe.Pointer(&bs)) } // want `InSlice: fails mutable-ambient-read`

func InArray(bs [2][]byte) [2]string { return *(*[2]string)(unsafe.Pointer(&bs)) } // want `InArray: fails mutable-ambient-read`

// A string can't be reread as a slice, which is larger, nor can one be made of
// elements that aren't bytes.

func Back(s string) []byte { return *(*[]byte)(unsafe.Pointer(&s)) } // want `Back: fails mutable-ambient-read`

func Wide(b []uint16) string { return *(*string)(unsafe.Pointer(&b)) } // want `Wide: fails mutable-ambient-read`

func Nothing(b []struct{}) string { return *(*string)(unsafe.Pointer(&b)) } // want `Nothing: fails mutable-ambient-read`

func Blank(b []struct{ _ byte }) string { return *(*string)(unsafe.Pointer(&b)) } // want `Blank: fails mutable-ambient-read`
