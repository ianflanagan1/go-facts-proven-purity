// Package built states that a function building a value is charged with
// what its type's methods do on that value, as their receiver, and not with
// what they do through their other parameters: whoever calls one passes
// those, at a call judged where it is made.
package built

import "example.com/owncode/built/sink"

func Builds() int { // want `Builds: proven`
	var s sink.Sink
	return s.N
}

func BuildsFrom(b []byte) int { // want `BuildsFrom: proven`
	var s sink.Sink
	s.Write(b)
	return s.N
}

func BuildsParam(n int) sink.Sink { // want `BuildsParam: proven`
	return sink.Sink{N: n}
}

func Copies(s sink.Sink, dst *int) { // want `Copies: fails argument-changing\(dst\)`
	s.Into(dst)
}
