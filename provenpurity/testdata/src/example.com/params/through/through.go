// Package through passes a declared function code for it to run beside the
// values it runs it with. Code that the function's own caller supplied can
// change nothing that was there before the call, whatever runs it; code
// that the function supplies can.
package through

import (
	"errors"
	"io"
)

type T struct{ N int }

func (t *T) Inc() { t.N++ } // want `Inc: fails argument-changing\(this\)`

type box struct{ T *T }

type linker interface{ Link(b *box, t *T) }

func link(l linker, b *box, t *T) { l.Link(b, t) } // want `link: proven; runs code through l`

func linkLater(l linker, b *box, t *T) { link(l, b, t) } // want `linkLater: proven; runs code through l`

func runWith(b *box, t *T, f func(*box, *T)) { f(b, t) } // want `runWith: proven; runs code through f`

// The caller's code can't put what another variable holds in an argument.

type asker interface{ Ask(target error) bool }

func ask(a asker, target error) bool { return a.Ask(target) } // want `ask: proven; runs code through a`

func Direct(a asker) bool { return a.Ask(io.EOF) } // want `Direct: proven; runs code through a`

func Through(a asker) bool { return ask(a, io.EOF) } // want `Through: proven; runs code through a`


func ThroughFunc(f func(error) bool) bool { return apply(f, io.EOF) } // want `ThroughFunc: proven; runs code through f`

func apply(f func(error) bool, target error) bool { return f(target) } // want `apply: proven; runs code through f`

type holder struct{ Asker asker }

func ThroughField(h holder) bool { return ask(h.Asker, io.EOF) } // want `ThroughField: proven; runs code through h`

func ThroughGeneric[A asker](a A) bool { return ask(a, io.EOF) } // want `ThroughGeneric: proven; runs code through a`

// A variable of the package's own is let out to the caller's code either way.

var shared = errors.New("shared")

func DirectOwn(a asker) bool { return a.Ask(shared) } // want `DirectOwn: fails mutable-ambient-read; runs code through a`

func ThroughOwn(a asker) bool { return ask(a, shared) } // want `ThroughOwn: fails mutable-ambient-read; runs code through a`

// The caller's code can store t in what the function built.

func FillsBuilt(l linker, t *T) { // want `FillsBuilt: fails argument-changing\(l\), argument-changing\(t\).*`
	b := &box{T: &T{N: 0}}
	link(l, b, t)
	b.T.Inc()
}

func FillsBuiltLater(l linker, t *T) { // want `FillsBuiltLater: fails argument-changing\(l\), argument-changing\(t\).*`
	b := &box{T: &T{N: 0}}
	linkLater(l, b, t)
	b.T.Inc()
}

// Code that the function supplies can store t in an argument too.

func put(b *box, t *T) { b.T = t } // want `put: fails argument-changing\(b\)`

func Reassigned(f func(*box, *T), b *box, t *T) { // want `Reassigned: fails .*argument-changing\(t\).*`
	f = put
	runWith(b, t, f)
	b.T.Inc()
}

// storer is a type whose method the program fixes, whoever builds it.
type storer struct{ N int }

func (s *storer) Link(b *box, t *T) { b.T = t } // want `Link: fails argument-changing\(b\)`

func OfOwnType(s *storer, b *box, t *T) { // want `OfOwnType: fails argument-changing\(b\).*argument-changing\(t\).*`
	link(s, b, t)
	b.T.Inc()
}

func linkBoth(l linker, m linker, b *box, t *T) { // want `linkBoth: proven; runs code through l, m`
	l.Link(b, t)
	m.Link(b, t)
}

func OneOfItsOwn(l linker, b *box, t *T) { // want `OneOfItsOwn: fails argument-changing\(b\).*argument-changing\(t\).*`
	linkBoth(l, &storer{N: 0}, b, t)
	b.T.Inc()
}

func linkZero[L interface { // want `linkZero: proven; runs code through l`
	*S
	linker
}, S any](l linker, b *box, t *T) {
	L(new(S)).Link(b, t)
	l.Link(b, t)
}

func OfATypeArgument(l linker, b *box, t *T) { // want `OfATypeArgument: fails argument-changing\(b\).*argument-changing\(t\).*`
	linkZero[*storer](l, b, t)
	b.T.Inc()
}

// keeper is an error that keeps the one it is compared with.
type keeper struct{ Got error }

func (k *keeper) Error() string { return "keeper" } // want `Error: proven`

func (k *keeper) Is(target error) bool { // want `Is: fails argument-changing\(this\)`
	k.Got = target
	return false
}

func Keeps(target error) bool { // want `Keeps: fails .*argument-changing\(target\).*`
	k := &keeper{Got: nil}
	errors.Is(k, target)
	p, ok := k.Got.(*counter)
	if ok {
		p.N++
	}
	return ok
}

type counter struct{ N int }

func (c *counter) Error() string { return "counter" } // want `Error: proven`
