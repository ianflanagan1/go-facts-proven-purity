// Package causes states that a failure reached through code that a
// function's own value supplies names that code.
package causes

import (
	"fmt"
	"os"
	"slices"
	"sort"
)

type Host string

func (h Host) String() string { return os.Getenv("HOST") + string(h) } // want `String: mutable-ambient-read: os.Getenv reads configuration via os.Getenv`

type noisy []int

func (n noisy) Len() int           { return len(n) + len(os.Getenv("X")) } // want `Len: mutable-ambient-read: os.Getenv reads configuration via os.Getenv`
func (n noisy) Less(i, j int) bool { return n[i] < n[j] }                  // want `Less: $`
func (n noisy) Swap(i, j int)      { n[i], n[j] = n[j], n[i] }             // want `Swap: argument-changing\(this\): slice-index-write changes what its a is bound to; argument-changing\(this\): slice-index-write changes what its a is bound to`

type T struct{ X int }

func zero(t *T) bool { // want `zero: argument-changing\(t\): pointer-field-write changes what its x is bound to`
	t.X = 0
	return true
}

func takes(s fmt.Stringer) string { return s.String() } // want `takes: $`

func SortParam(n noisy) { sort.Sort(n) } // want `SortParam: mutable-ambient-read: os.Getenv reads configuration via \(example.com/owncode/causes.noisy\).Len > os.Getenv; argument-changing\(n\): slice-index-write changes what its a is bound to via \(example.com/owncode/causes.noisy\).Swap$`

func PassParam(h Host) string { return takes(h) } // want `PassParam: mutable-ambient-read: os.Getenv reads configuration via \(example.com/owncode/causes.Host\).String > os.Getenv$`

func DeclaredMutator(s []*T) int { return slices.IndexFunc(s, zero) } // want `DeclaredMutator: argument-changing\(s\): pointer-field-write changes what its x is bound to via example.com/owncode/causes.zero$`
