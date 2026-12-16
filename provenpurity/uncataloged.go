package provenpurity

import "slices"

// Uncataloged names functions of the standard library with no entry in the
// operation-catalog, by how the code reaches each: by its full name, as
// types.Func.FullName gives it, in order and once. One reached both ways is
// in both lists.
type Uncataloged struct {
	// Named lists those that the code, or that of a dependency it reaches,
	// calls or takes as a value, such as net/netip.ParseAddr.
	Named []string
	// Held lists the methods that no code names on the way to the failure,
	// such as (*text/tabwriter.Writer).Flush: a value whose type has the
	// method is built, or is passed to code that can run any method of it.
	Held []string
}

func noUncataloged() Uncataloged {
	return Uncataloged{Named: nil, Held: nil}
}

// None reports whether u names no function.
func (u Uncataloged) None() bool {
	return len(u.Named) == 0 && len(u.Held) == 0
}

// with names the functions that u or other names.
func (u Uncataloged) with(other Uncataloged) Uncataloged {
	return Uncataloged{Named: union(u.Named, other.Named), Held: union(u.Held, other.Held)}
}

func (u Uncataloged) equal(other Uncataloged) bool {
	return slices.Equal(u.Named, other.Named) && slices.Equal(u.Held, other.Held)
}
