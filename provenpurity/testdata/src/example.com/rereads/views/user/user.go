// Package user states that a caller in another package answers for the bytes
// that a string shares, as one in the same package does.
package user

import "example.com/rereads/views"

func Passes(b []byte) string { return views.View(b) } // want `Passes: proven; a string can share b$`

func Builds() string { return views.View([]byte("a")) } // want `Builds: proven$`

func ChangedAfter() int { // want `ChangedAfter: fails mutable-ambient-read`
	b := []byte("a")
	m := map[string]int{views.View(b): 1}
	b[0] = 'b'
	return m["b"]
}

func AsValue() func([]byte) string { return views.View } // want `AsValue: fails mutable-ambient-read`
