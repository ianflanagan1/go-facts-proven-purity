// Package causes fails for code that a value of a type runs or a method of
// an interface supplies, whose causes name the type or the method in full:
// a function of another package that fails through one gives the same cause.
package causes

import "unsafe"

type Doer interface{ Do() }

type Embedding struct{ Doer }

var held Doer

var holding Embedding

var kept any

func CallHeld() { held.Do() } // want `CallHeld: .*ambient-write: interface-method-call of \(example\.com/named/causes\.Doer\)\.Do runs code through its x, from .*`

func CallEmbedded() { holding.Do() } // want `CallEmbedded: .*ambient-write: a call of \(example\.com/named/causes\.Doer\)\.Do runs code through an interface value that a struct embeds, from .*`

func CallTyped[T Doer]() { kept.(T).Do() } // want `CallTyped: .*ambient-write: a call of \(example\.com/named/causes\.Doer\)\.Do runs code through a value of a type parameter, from .*`

func run(do func(Doer), d Doer) { do(d) } // want `run: $`

func RunMethod() { run(Doer.Do, held) } // want `RunMethod: .*ambient-write: a call of \(example\.com/named/causes\.Doer\)\.Do runs code through an interface value, from .*`

func Build() any { return Embedding{Doer: held} } // want `Build: .*ambient-write: a value of example\.com/named/causes\.Embedding runs code through \(example\.com/named/causes\.Doer\)\.Do, of an interface that it embeds, from .*`

func newEmbedding() Embedding { return Embedding{Doer: nil} } // want `newEmbedding: $`

func Fill() { // want `Fill: .*ambient-write: a value of example\.com/named/causes\.Embedding runs code through \(example\.com/named/causes\.Doer\)\.Do, of an interface that it embeds, from .*`
	e := newEmbedding()
	e.Doer = held
}

type laidOut struct{ N int }

func Reread(p unsafe.Pointer) int { return (*laidOut)(p).N } // want `Reread: mutable-ambient-read: a conversion of an unsafe\.Pointer to \*example\.com/named/causes\.laidOut, where .*`

var letOut = []int{1}

func LetOut() []int { return letOut } // want `LetOut: .*`

var sharing = letOut

func ReadSharing() int { return sharing[0] } // want `ReadSharing: .* since it can hold the same value as example\.com/named/causes\.letOut, and .*`

var Exported = []int{1}

var sharingExported = Exported

func ReadSharingExported() int { return sharingExported[0] } // want `ReadSharingExported: .* since it can hold the same value as example\.com/named/causes\.Exported, which code outside its package can change$`
