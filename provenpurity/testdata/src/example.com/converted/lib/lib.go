// Package lib holds generic functions and types for another package to
// instantiate, so that what they do with a type argument is a fact of theirs.
package lib

// Into gives v as a value of T, and T's values go into no interface.
func Into[T any](v any) (T, bool) { // want `Into: proven`
	t, ok := v.(T)
	return t, ok
}

// Box puts a value of T in an interface.
func Box[T any](v T) any { return v } // want `Box: proven`

// BoxTwice puts one in an interface through another generic function.
func BoxTwice[T any](v T) any { return Box(v) } // want `BoxTwice: proven`

// BoxSecond puts only its second argument in one.
func BoxSecond[A any, B any](a A, b B) (A, any) { return a, b } // want `BoxSecond: proven`

// Holder holds a value of T.
type Holder[T any] struct{ V T }

// Get gives the value as its own type.
func (h Holder[T]) Get() T { return h.V } // want `Get: proven`

// Any gives it in an interface. The receiver names the type parameter
// otherwise than the type does.
func (h Holder[E]) Any() any { return h.V } // want `Any: proven`
