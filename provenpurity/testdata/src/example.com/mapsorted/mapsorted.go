// Package mapsorted states that sorting what a map's iterator gives keeps the
// map's order from the result only where elements that tie can't be told apart.
package mapsorted

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"time"
)

type T struct{ N int }

type ID string

// Equal strings can't be told apart, nor can equal integers, so their sorted
// order is the same whatever order the map gave them in.

func Keys(m map[string]int) []string { return slices.Sorted(maps.Keys(m)) } // want `Keys: proven$`

func IntKeys(m map[int]any) []int { return slices.Sorted(maps.Keys(m)) } // want `IntKeys: proven$`

func NamedKeys(m map[ID]*T) []ID { return slices.Sorted(maps.Keys(m)) } // want `NamedKeys: proven$`

func Parenthesized(m map[string]int) []string { return slices.Sorted((maps.Keys(m))) } // want `Parenthesized: proven$`

func Instantiated(m map[string]int) []string { // want `Instantiated: proven$`
	return slices.Sorted[string](maps.Keys[map[string]int](m))
}

func Values(m map[string]string) []string { return slices.Sorted(maps.Values(m)) } // want `Values: proven$`

func KeysOf[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) } // want `KeysOf: proven$`

func KeysOfEither[K ~string | ~int, V any](m map[K]V) []K { return slices.Sorted(maps.Keys(m)) } // want `KeysOfEither: proven$`

type key interface{ ~string | ~int }

type nestedKey interface{ key }

func KeysOfNested[K nestedKey, V any](m map[K]V) []K { return slices.Sorted(maps.Keys(m)) } // want `KeysOfNested: proven$`

func InLoop(m map[string]int) int { // want `InLoop: proven$`
	n := 0
	for _, k := range slices.Sorted(maps.Keys(m)) {
		n = n*31 + m[k]
	}
	return n
}

func Changed(m map[string]*T) []string { // want `Changed: proven$`
	keys := slices.Sorted(maps.Keys(m))
	keys[0] = "x"
	return keys
}

// The code a parameter supplies gets only what it is passed, not the map the
// keys came from.

func Calls(m map[string]*T, each func(string)) { // want `Calls: proven; runs code through each$`
	for _, k := range slices.Sorted(maps.Keys(m)) {
		each(k)
	}
}

// 0 and -0 are equal and print apart, and so can two NaNs, so the order the
// map gave them in shows.

func FloatKeys(m map[float64]int) []float64 { return slices.Sorted(maps.Keys(m)) } // want `FloatKeys: fails mutable-ambient-read.*$`

func FloatValues(m map[string]float64) []float64 { return slices.Sorted(maps.Values(m)) } // want `FloatValues: fails mutable-ambient-read.*$`

type Celsius float64

func NamedFloats(m map[string]Celsius) []Celsius { return slices.Sorted(maps.Values(m)) } // want `NamedFloats: fails mutable-ambient-read.*$`

func OrderedKeys[K cmp.Ordered, V any](m map[K]V) []K { return slices.Sorted(maps.Keys(m)) } // want `OrderedKeys: fails mutable-ambient-read.*$`

func KeysOrFloats[K ~string | ~float64, V any](m map[K]V) []K { return slices.Sorted(maps.Keys(m)) } // want `KeysOrFloats: fails mutable-ambient-read.*$`

type nestedKeyOrFloat interface{ key | ~float64 }

func KeysOfNestedOrFloats[K nestedKeyOrFloat, V any](m map[K]V) []K { // want `KeysOfNestedOrFloats: fails mutable-ambient-read.*$`
	return slices.Sorted(maps.Keys(m))
}

func cmpKeys[K cmp.Ordered]() func(K, K) int { return cmp.Compare[K] } // want `cmpKeys: proven$`

// A comparison the code gives can find elements equal that aren't alike,
// whether or not the sort keeps ties in the order it got them.

func byLength(a string, b string) int { return cmp.Compare(len(a), len(b)) } // want `byLength: proven$`

func Ties(m map[string]int) []string { return slices.SortedFunc(maps.Keys(m), byLength) } // want `Ties: fails mutable-ambient-read.*$`

func StableTies(m map[string]int) []string { return slices.SortedStableFunc(maps.Keys(m), byLength) } // want `StableTies: fails mutable-ambient-read.*$`

func StructTies(m map[T]int) []T { // want `StructTies: fails mutable-ambient-read.*$`
	return slices.SortedFunc(maps.Keys(m), func(a T, b T) int { return cmp.Compare(a.N, b.N) })
}

// Only the sort that is given the iterator keeps its order from the rest of
// the code.

func Collected(m map[string]int) []string { return slices.Collect(maps.Keys(m)) } // want `Collected: fails mutable-ambient-read.*$`

func BothWays(m map[string]int) []string { // want `BothWays: fails mutable-ambient-read.*$`
	return append(slices.Sorted(maps.Keys(m)), slices.Collect(maps.Keys(m))...)
}

func Kept(m map[string]int) ([]string, string) { // want `Kept: fails mutable-ambient-read.*$`
	keys := maps.Keys(m)
	for k := range keys {
		return slices.Sorted(keys), k
	}
	return nil, ""
}

func ThroughValue(m map[string]int) []string { // want `ThroughValue: fails mutable-ambient-read.*$`
	sorted := slices.Sorted[string]
	return sorted(maps.Keys(m))
}

// What gives the map is judged as it is anywhere else.

func count(m map[string]int, n *int) map[string]int { // want `count: fails argument-changing\(n\)$`
	*n++
	return m
}

func Counted(m map[string]int, n *int) []string { return slices.Sorted(maps.Keys(count(m, n))) } // want `Counted: fails argument-changing\(n\)$`

func clocked() map[string]int { return map[string]int{time.Now().String(): 1} } // want `clocked: fails mutable-ambient-read.*$`

func Clocked() []string { return slices.Sorted(maps.Keys(clocked())) } // want `Clocked: fails mutable-ambient-read.*$`

// A sorted element still carries the methods of its type.

type Host string

func (h Host) String() string { return string(h) + time.Now().String() } // want `String: fails mutable-ambient-read.*$`

func Printed(m map[Host]int) string { return fmt.Sprint(slices.Sorted(maps.Keys(m))[0]) } // want `Printed: fails mutable-ambient-read.*$`
