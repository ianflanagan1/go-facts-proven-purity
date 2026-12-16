// Package hidden calls some of its unexported methods through an interface
// or a type parameter on what it is passed.
package hidden

// Wheel's methods each change it.
type Wheel struct{ Turns int }

func (w *Wheel) turn() { w.Turns++ }

type turner interface{ turn() }

// Turn calls an unexported method through an interface.
func Turn(x any) {
	if t, ok := x.(turner); ok {
		t.turn()
	}
}

type Axle struct{ Turns int }

func (a *Axle) spin() { a.Turns++ }

// Spin calls an unexported method through a type parameter.
func Spin[T interface{ spin() }](x T) { x.spin() }

// SpinAny passes what it is given on to Spin.
func SpinAny(x any) {
	if a, ok := x.(interface{ spin() }); ok {
		Spin(a)
	}
}

type Crank struct{ Turns int }

func (c *Crank) wind() { c.Turns++ }

type winder interface{ wind() }

// Wind takes an unexported method of an interface as a value.
func Wind(x any) {
	if w, ok := x.(winder); ok {
		run(winder.wind, w)
	}
}

func run(f func(winder), w winder) { f(w) }

// Idle has an unexported method that only a call that names it runs, though
// an interface declares one of its name.
type Idle struct{ Turns int }

func (i *Idle) rest() { i.Turns++ }

type rester interface{ rest() }

func IsRester(x any) bool {
	_, ok := x.(rester)
	return ok
}
