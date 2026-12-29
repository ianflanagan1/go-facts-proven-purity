// Package later builds function values while it loads that change its
// variables when they run.
package later

var count = 1

var bump = func() { count++ }

func Bump() { bump() } // want `Bump: fails mutable-ambient-read, ambient-write.*`

func ReadCount() int { return count } // want `ReadCount: fails mutable-ambient-read.*`

var table = map[string]int{"a": 1}

var hooks []func()

func init() { // want `init: no verdict`
	hooks = append(hooks, func() { table["a"] = 2 })
}

func RunHook() { hooks[0]() } // want `RunHook: fails mutable-ambient-read, ambient-write.*`

func ReadTable() int { return table["a"] } // want `ReadTable: fails mutable-ambient-read.*`

type keeper struct{ Kept *int }

var pointee = 1

var keep = func(k *keeper) { k.Kept = &pointee }

func Keep(k *keeper) { keep(k) } // want `Keep: fails .*ambient-write.*`

func ReadPointee() int { return pointee } // want `ReadPointee: fails mutable-ambient-read.*`

// A function literal that initialization calls where it writes it runs
// then, and never again.

var filled map[string]int

var ready = func() bool {
	filled = map[string]int{"a": 1}
	return true
}()

func init() { // want `init: no verdict`
	func() { filled["b"] = 2 }()
}

func ReadFilled() int { return filled["a"] } // want `ReadFilled: proven`

func Ready() bool { return ready } // want `Ready: proven`

// One that changes nothing leaves what it reads as it was.

var limits = []int{1, 2}

var first = func() int { return limits[0] }

func First() int { return first() } // want `First: fails mutable-ambient-read, ambient-write.*`

func ReadLimits() int { return limits[0] } // want `ReadLimits: proven`
