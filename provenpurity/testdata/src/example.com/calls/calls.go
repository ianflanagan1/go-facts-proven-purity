package calls

import "time"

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

func Even(n int) bool { // want `Even: fails ambient-read`
	if n == 0 {
		return true
	}
	return Odd(n - 1)
}

func Odd(n int) bool { // want `Odd: fails ambient-read`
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

func Later() func() int64 { // want `Later: fails ambient-read`
	return func() int64 { return time.Now().Unix() }
}

func Taken() func() time.Time { return time.Now } // want `Taken: fails ambient-read`

func First[T any](xs []T) T { return xs[0] } // want `First: proven`
