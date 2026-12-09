package shortest

import "sort"

// left and right call each other, passing one parameter of their own to
// both of the other's. Each reaches the change sort.Ints makes through the
// other's second parameter by a short chain, and through its first, which
// sorts first, by a chain around the cycle. A failure that kept the first
// chain it met would grow one call longer each round and never settle.

func left(a, b []int, n int) { // want `left: argument-changing\(a\): sort\.Ints changes what its x is bound to via example\.com/shortest\.right > sort\.Ints; argument-changing\(b\): sort\.Ints changes what its x is bound to via sort\.Ints`
	if n == 0 {
		sort.Ints(b)
		return
	}
	right(a, a, n-1)
}

func right(x, y []int, n int) { // want `right: argument-changing\(x\): sort\.Ints changes what its x is bound to via example\.com/shortest\.left > sort\.Ints; argument-changing\(y\): sort\.Ints changes what its x is bound to via sort\.Ints`
	if n == 0 {
		sort.Ints(y)
		return
	}
	left(x, x, n-1)
}
