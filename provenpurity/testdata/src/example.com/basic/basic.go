package basic

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

func Add(a, b int) int { return a + b } // want `Add: proven`

func Repeat(s string) string { return strings.Repeat(s, 3) } // want `Repeat: proven`

func Stamp() int64 { return time.Now().Unix() } // want `Stamp: fails mutable-ambient-read`

func Hello() { fmt.Println("hello") } // want `Hello: fails mutable-ambient-read, ambient-write`

func SortInPlace(xs []int) { sort.Ints(xs) } // want `SortInPlace: fails argument-changing\(xs\)`

func SortCopy(xs []int) []int { // want `SortCopy: proven`
	c := append([]int(nil), xs...)
	sort.Ints(c)
	return c
}

func Fused(x, y, z float64) float64 { return x*y + z } // want `Fused: fails within-run-platform-variance`

func Half(x float64) float64 { return x / 2 } // want `Half: proven`

func Keys(m map[string]int) []string { // want `Keys: fails mutable-ambient-read`
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func Count(xs []string) map[string]int { // want `Count: proven`
	m := map[string]int{}
	for _, x := range xs {
		m[x]++
	}
	return m
}

func Send(c chan int) { c <- 1 } // want `Send: fails mutable-ambient-read, ambient-write, argument-changing\(c\)`
