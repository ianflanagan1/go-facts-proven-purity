package chains

import (
	"sort"
	"time"
)

func inner() int64 { return time.Now().Unix() } // want `inner: mutable-ambient-read: time\.Now reads monotonic-clock via time\.Now; mutable-ambient-read: time\.Now reads wall-clock via time\.Now`

func middle() int64 { return inner() } // want `middle: mutable-ambient-read: time\.Now reads monotonic-clock via example\.com/chains\.inner > time\.Now`

func Outer() int64 { return middle() } // want `Outer: mutable-ambient-read: time\.Now reads monotonic-clock via example\.com/chains\.middle > example\.com/chains\.inner > time\.Now`

func sortAll(xs []int) { sort.Ints(xs) } // want `sortAll: argument-changing\(xs\): sort\.Ints changes what its x is bound to via sort\.Ints`

func Sorts(xs []int) { sortAll(xs) } // want `Sorts: argument-changing\(xs\): sort\.Ints changes what its x is bound to via example\.com/chains\.sortAll > sort\.Ints`

var global func()

func Unsettled() { global() } // want `Unsettled: mutable-ambient-read: package-variable-read of example\.com/chains\.global reads global-state, since what it holds is let out at chains\.go:20, to code that can change it; mutable-ambient-read: func-value-call runs code through its f, from what example\.com/chains\.global holds, which the check can't trace; ambient-write: func-value-call runs code through its f, from what example\.com/chains\.global holds, which the check can't trace; within-run-platform-variance: func-value-call runs code through its f, from what example\.com/chains\.global holds, which the check can't trace`
