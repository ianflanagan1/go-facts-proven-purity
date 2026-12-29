package codes

import (
	"fmt"
	"io"
)

func Apply(f func(int) int, x int) int { return f(x) } // want `Apply: proven; runs code through f`

func Map(xs []int, f func(int) int) []int { // want `Map: proven; runs code through f`
	out := make([]int, 0, len(xs))
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

var hook = func() {}

func CallHook() { hook() } // want `CallHook: fails mutable-ambient-read, ambient-write, within-run-platform-variance`

var double = func(x int) int { return 2 * x }

func ApplyGlobal() int { return Apply(double, 1) } // want `ApplyGlobal: fails mutable-ambient-read, ambient-write, within-run-platform-variance`

func ApplyLocal() int { return Apply(func(x int) int { return x + 1 }, 1) } // want `ApplyLocal: proven`

func Write(w io.Writer, b []byte) { w.Write(b) } // want `Write: proven; runs code through w`

func Str(s fmt.Stringer) string { return s.String() } // want `Str: proven; runs code through s`

type Loud struct{}

func (Loud) String() string { // want `String: fails mutable-ambient-read, ambient-write`
	fmt.Println("loud")
	return ""
}

func MakeLoud() fmt.Stringer { return Loud{} } // want `MakeLoud: fails mutable-ambient-read, ambient-write`

type Quiet struct{}

func (Quiet) String() string { return "quiet" } // want `String: proven`

func UseQuiet() string { // want `UseQuiet: proven`
	var s fmt.Stringer = Quiet{}
	return s.String()
}
