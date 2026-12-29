package calls

import (
	"fmt"
	"time"
)

type T struct{ X int }

func helper(p *T) { p.X = 2 } // want `helper: fails argument-changing\(p\)`

func Caller(p *T) { helper(p) } // want `Caller: fails argument-changing\(p\)`

func CallerLocal() int { // want `CallerLocal: proven`
	t := &T{X: 0}
	helper(t)
	return t.X
}

func Fact(n int) int { // want `Fact: proven`
	if n <= 1 {
		return 1
	}
	return n * Fact(n-1)
}

func Even(n int) bool { // want `Even: fails mutable-ambient-read`
	if n == 0 {
		return true
	}
	return Odd(n - 1)
}

func Odd(n int) bool { // want `Odd: fails mutable-ambient-read`
	if n == 0 {
		return time.Now().IsZero()
	}
	return Even(n - 1)
}

func IsEven(n int) bool { // want `IsEven: proven`
	if n == 0 {
		return true
	}
	return IsOdd(n - 1)
}

func IsOdd(n int) bool { // want `IsOdd: proven`
	if n == 0 {
		return false
	}
	return IsEven(n - 1)
}

func SetFirst(a, b *T, n int) { // want `SetFirst: fails argument-changing\(a\), argument-changing\(b\)`
	a.X = 1
	if n > 0 {
		passSwapped(a, b, n-1)
	}
}

func passSwapped(c, d *T, n int) { // want `passSwapped: fails argument-changing\(c\), argument-changing\(d\)`
	SetFirst(d, c, n)
}

func Later() func() int64 { // want `Later: fails mutable-ambient-read`
	return func() int64 { return time.Now().Unix() }
}

func Taken() func() time.Time { return time.Now } // want `Taken: fails mutable-ambient-read`

func First[T any](xs []T) T { return xs[0] } // want `First: proven`

// A call whose one argument is a call of a function with several results
// passes a result to each parameter. The check doesn't tell which, so it
// takes each parameter as given any of them.

func numbered(p *T) (int, *T) { return 2, p } // want `numbered: proven`

func setTo(n int, p *T) { p.X = n } // want `setTo: fails argument-changing\(p\)`

func GivenAll(p *T) { setTo(numbered(p)) } // want `GivenAll: fails argument-changing\(p\)`

func (t *T) set(n int) { t.X = n } // want `set: fails argument-changing\(this\)`

func (t *T) setOther(n int, p *T) { p.X = n } // want `setOther: fails argument-changing\(p\)`

func three(p *T) (*T, int, *T) { return &T{X: 0}, 2, p } // want `three: proven`

func GivenReceiverToo(p *T) { (*T).setOther(three(p)) } // want `GivenReceiverToo: fails argument-changing\(p\)`

func setEach(n int, ps ...*T) { // want `setEach: fails argument-changing\(ps\)`
	for _, p := range ps {
		p.X = n
	}
}

func GivenVariadic(p *T) { setEach(numbered(p)) } // want `GivenVariadic: fails argument-changing\(p\)`

func GivenText(n int) string { return fmt.Sprintf(formatAndNumber(n)) } // want `GivenText: proven`

func formatAndNumber(n int) (string, int) { return "%d", n } // want `formatAndNumber: proven`

func GivenPointer(p *int) string { return fmt.Sprintf(formatAndPointer(p)) } // want `GivenPointer: fails mutable-ambient-read, argument-changing\(p\), identity-reading\(p\)`

func formatAndPointer(p *int) (string, *int) { return "%p", p } // want `formatAndPointer: proven`

type Clocked struct{ N int }

func (Clocked) String() string { return time.Now().String() } // want `String: fails mutable-ambient-read`

func numberedClocked(c Clocked) (int, Clocked) { return 1, c } // want `numberedClocked: proven`

func show(n int, s fmt.Stringer) string { return s.String() } // want `show: proven; runs code through s`

func GivenMethod(c Clocked) string { return show(numberedClocked(c)) } // want `GivenMethod: fails mutable-ambient-read`

func GivenLiteral(p *T) { // want `GivenLiteral: fails argument-changing\(p\)`
	func(n int, q *T) { q.X = n }(numbered(p))
}

func GivenVariable(p *T) { // want `GivenVariable: fails argument-changing\(p\)`
	set := func(n int, q *T) { q.X = n }
	set(numbered(p))
}

func GivenCopy(xs, ys []*T) int { return copy(slicesOf(xs, ys)) } // want `GivenCopy: fails argument-changing\(xs\), argument-changing\(ys\)`

func slicesOf(xs, ys []*T) ([]*T, []*T) { return xs, ys } // want `slicesOf: proven`
