// Package bound gives methods bound to what a parameter holds, which
// whoever is given one can call.
package bound

import "strings"

type T struct {
	N    int
	Next *T
}

func (t *T) Inc() { t.N++ } // want `Inc: fails argument-changing\(this\)`

func (t *T) Get() int { return t.N } // want `Get: proven`

func (t *T) Is(u *T) bool { return t == u } // want `Is: fails identity-reading\(this\), identity-reading\(u\)`

func (t *T) Put(u *T) { u.N = 1 } // want `Put: fails argument-changing\(u\)`

func Inc(t *T) func() { return t.Inc } // want `Inc: fails argument-changing\(t\)`

func CallInc(t *T) { Inc(t)() } // want `CallInc: fails argument-changing\(t\)`

func IncNext(t *T) func() { return t.Next.Inc } // want `IncNext: fails argument-changing\(t\)`

type hooks struct{ Run func() }

func Hooks(t *T) hooks { return hooks{Run: t.Inc} } // want `Hooks: fails argument-changing\(t\)`

func CallHooks(t *T) { Hooks(t).Run() } // want `CallHooks: fails argument-changing\(t\)`

func Is(t *T) func(*T) bool { return t.Is } // want `Is: fails identity-reading\(t\)`

func Writes(b *strings.Builder) func(string) (int, error) { // want `Writes: fails argument-changing\(b\).*`
	return b.WriteString
}

// A method that changes nothing of what it is bound to fails nothing, and
// neither does one bound to a value the function builds.

func Get(t *T) func() int { return t.Get } // want `Get: proven`

func CallGet(t *T) int { return Get(t)() } // want `CallGet: proven`

func Put(t *T) func(*T) { return t.Put } // want `Put: proven`

func Own() func() { // want `Own: proven`
	t := &T{N: 0, Next: nil}
	return t.Inc
}

// A method of an interface value or of a value of a type parameter is code
// the caller supplies.

type incer interface{ Inc() }

func Dynamic(i incer) func() { return i.Inc } // want `Dynamic: proven; runs code through i`

func CallDynamic(t *T) { Dynamic(t)() } // want `CallDynamic: fails argument-changing\(t\).*`

func Generic[X incer](x X) func() { return x.Inc } // want `Generic: proven; runs code through x`

func CallGeneric(t *T) { Generic(t)() } // want `CallGeneric: fails argument-changing\(t\).*`
