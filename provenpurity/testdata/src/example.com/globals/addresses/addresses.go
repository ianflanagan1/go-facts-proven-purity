// Package addresses changes package-level variables through their addresses.
package addresses

var direct = 1

func Pointer() { // want `Pointer: fails mutable-ambient-read, ambient-write`
	p := &direct
	*p = 2
}

func ReadPointer() int { return direct } // want `ReadPointer: fails mutable-ambient-read`

type config struct {
	Port  int
	Ports [2]int
}

var settings = config{Port: 1, Ports: [2]int{1, 2}}

func Field() { // want `Field: fails mutable-ambient-read, ambient-write`
	p := &settings.Ports[0]
	*p = 2
}

func ReadField() int { return settings.Port } // want `ReadField: fails mutable-ambient-read`

var array = [3]int{1, 2, 3}

func Slice() { // want `Slice: fails mutable-ambient-read, ambient-write`
	s := array[1:]
	s[0] = 9
}

func ReadSlice() int { return array[0] } // want `ReadSlice: fails mutable-ambient-read`

type counter struct{ n int }

func (c *counter) inc() { c.n++ } // want `inc: fails argument-changing\(this\)`

func (c *counter) get() int { return c.n } // want `get: proven`

var called counter

func Method() { called.inc() } // want `Method: fails mutable-ambient-read, ambient-write`

func ReadMethod() int { return called.get() } // want `ReadMethod: fails mutable-ambient-read`

var bound counter

func MethodValue() { // want `MethodValue: fails mutable-ambient-read, ambient-write`
	inc := bound.inc
	inc()
}

func ReadMethodValue() int { return bound.n } // want `ReadMethodValue: fails mutable-ambient-read`

var pointed = &config{Port: 1, Ports: [2]int{1, 2}}

func PointedField() { // want `PointedField: fails mutable-ambient-read, ambient-write`
	p := &pointed.Port
	*p = 2
}

func ReadPointedField() int { return pointed.Port } // want `ReadPointedField: fails mutable-ambient-read`

var elements = []int{1, 2}

func Element() { // want `Element: fails mutable-ambient-read, ambient-write`
	p := &elements[0]
	*p = 2
}

func ReadElement() int { return elements[0] } // want `ReadElement: fails mutable-ambient-read`

// Taking an address, or calling a method on one, changes nothing itself.

var kept = counter{n: 1}

func ReadThroughPointer() int { // want `ReadThroughPointer: proven`
	p := &kept
	return p.n
}

func ReadThroughMethod() int { return kept.get() } // want `ReadThroughMethod: proven`

// The address of a local variable, or of a parameter, is of a copy.

func Local() int { // want `Local: proven`
	c := kept
	c.inc()
	p := &c
	p.n = 5
	return c.n
}

func Parameter(c counter, xs [2]int) int { // want `Parameter: proven`
	c.inc()
	s := xs[:]
	s[0] = 1
	return c.n + xs[0]
}
