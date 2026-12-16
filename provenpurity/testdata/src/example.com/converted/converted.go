// Package converted puts values of a type whose methods read the time zone
// in interfaces, and makes, passes and returns others that it doesn't. Code
// that doesn't name a method's type can run the method only on a value in an
// interface, so the function that puts the value in one answers for it.
package converted

import (
	"errors"
	"slices"
	"time"

	"example.com/converted/lib"
)

type localer interface{ Local() time.Time }

// CallLocal runs its caller's code.
func CallLocal(v any) time.Time { return v.(localer).Local() } // want `CallLocal: proven; runs code through v`

// A value handed over as its own type brings no code with it, however the
// code makes the value.

func Literal() (time.Time, error) { return time.Time{}, errors.New("none") } // want `Literal: proven`

func Declared() time.Time { // want `Declared: proven`
	var t time.Time
	return t
}

func Unreturned() int { // want `Unreturned: proven`
	t := time.Time{}
	_ = t
	return 1
}

func Instantiated(v any) (time.Time, bool) { return lib.Into[time.Time](v) } // want `Instantiated: proven`

func Parameter(t time.Time) time.Time { return t } // want `Parameter: proven`

func Asserted(v any) (time.Time, bool) { // want `Asserted: proven`
	t, ok := v.(time.Time)
	return t, ok
}

func Named() (t time.Time) { return } // want `Named: proven`

func Missing(m map[string]time.Time) time.Time { return m["x"] } // want `Missing: proven`

func Allocated() *time.Time { return new(time.Time) } // want `Allocated: proven`

func Listed() []time.Time { return make([]time.Time, 1) } // want `Listed: proven`

func Held() lib.Holder[time.Time] { return lib.Holder[time.Time]{V: time.Time{}} } // want `Held: proven`

func HeldValue() time.Time { return Held().Get() } // want `HeldValue: proven`

func ThroughFunc() int { // want `ThroughFunc: proven`
	f := taken
	return f(time.Time{}, nil)
}

func taken(time.Time, error) int { return 0 } // want `taken: proven`

func Spread() int { return taken(Literal()) } // want `Spread: proven`

func Ranged(ts []time.Time) int { // want `Ranged: proven`
	var i int
	for i = range ts {
	}
	return i
}

func Deferred() { defer Named() } // want `Deferred: proven`

var epoch time.Time

var started = time.Time{}

func Epoch() int64 { return epoch.Unix() } // want `Epoch: proven`

func Started() int64 { return started.Unix() } // want `Started: proven`

type data struct{ values map[string]any }

func (d data) dateTime(k string) (time.Time, error) { // want `dateTime: proven`
	t, ok := d.values[k].(time.Time)
	if !ok {
		return time.Time{}, errors.New("no " + k)
	}
	return t, nil
}

func (d data) table() (data, error) { return data{values: d.values}, nil } // want `table: proven`

func (d data) text(k string) (string, error) { return k, nil } // want `text: proven`

func Host(d data) (string, error) { // want `Host: proven`
	t, err := d.table()
	if err != nil {
		return "", err
	}
	return t.text("host")
}

// A comparison and a lookup run no method of what they put in an interface.

func Looked(m map[any]int) int { return m[Named()] } // want `Looked: fails identity-reading\(m\)`

// Code that names the method fails by naming it.

func Year(t time.Time) int { return t.Year() } // want `Year: fails ambient-read`

func NamedLocal() time.Time { return Named().Local() } // want `NamedLocal: fails ambient-read`

// Code that puts a value in an interface fails, wherever the value came from.

func ConvertedArgument() time.Time { return CallLocal(Named()) } // want `ConvertedArgument: fails ambient-read`

func ConvertedLiteral() time.Time { return CallLocal(time.Time{}) } // want `ConvertedLiteral: fails ambient-read`

func ConvertedMissing() time.Time { return CallLocal(Missing(nil)) } // want `ConvertedMissing: fails ambient-read`

func ConvertedParameter(t time.Time) any { return t } // want `ConvertedParameter: fails ambient-read`

func ConvertedVariable() any { // want `ConvertedVariable: fails ambient-read`
	var v any = Named()
	return v
}

func ConvertedAssignment() any { // want `ConvertedAssignment: fails ambient-read`
	var v any
	v = Named()
	return v
}

func ConvertedByName() any { return any(Named()) } // want `ConvertedByName: fails ambient-read`

func ConvertedResults() (any, error) { return Literal() } // want `ConvertedResults: fails ambient-read`

func ConvertedElement() []any { return []any{Named()} } // want `ConvertedElement: fails ambient-read`

func ConvertedKey() map[any]int { return map[any]int{Named(): 1} } // want `ConvertedKey: fails ambient-read`

func ConvertedField() struct{ V any } { return struct{ V any }{V: Named()} } // want `ConvertedField: fails ambient-read`

func ConvertedAppended(vs []any) []any { return append(vs, Named()) } // want `ConvertedAppended: fails ambient-read`

func ConvertedSent(c chan any) { c <- Named() } // want `ConvertedSent: fails ambient-read`

func ConvertedStored(m map[any]int) { m[Named()] = 1 } // want `ConvertedStored: fails ambient-read`

func ConvertedRanged(ts []time.Time) any { // want `ConvertedRanged: fails ambient-read`
	var v any
	for _, v = range ts {
	}
	return v
}

func ConvertedInside() func() any { // want `ConvertedInside: fails ambient-read`
	return func() any { return Named() }
}

func ConvertedSpread(f func(...any)) { f(Named()) } // want `ConvertedSpread: fails ambient-read`

func ConvertedPointer(t *time.Time) any { return t } // want `ConvertedPointer: fails ambient-read`

func ConvertedHolder(t time.Time) any { return struct{ At []time.Time }{At: []time.Time{t}} } // want `ConvertedHolder: fails ambient-read`

func ConvertedInstance() any { return Held() } // want `ConvertedInstance: fails ambient-read`

var boxed any = Named()

func Boxed() any { return boxed } // want `Boxed: fails ambient-read`

// What a generic function puts in an interface, whoever gives its type
// argument answers for.

func GenericBox() any { return lib.Box(Named()) } // want `GenericBox: fails ambient-read`

func GenericBoxTwice() any { return lib.BoxTwice(Named()) } // want `GenericBoxTwice: fails ambient-read`

func GenericBoxTaken() func(time.Time) any { return lib.Box[time.Time] } // want `GenericBoxTaken: fails ambient-read`

func GenericFirst() (time.Time, any) { return lib.BoxSecond(Named(), 1) } // want `GenericFirst: proven`

func GenericSecond() (int, any) { return lib.BoxSecond(1, Named()) } // want `GenericSecond: fails ambient-read`

func GenericMethod() any { return Held().Any() } // want `GenericMethod: fails ambient-read`

func GenericMethodBound() func() any { return Held().Any } // want `GenericMethodBound: fails ambient-read`

func GenericMethodTaken() func(lib.Holder[time.Time]) any { return lib.Holder[time.Time].Any } // want `GenericMethodTaken: fails ambient-read`

func called[T localer](v T) time.Time { return v.Local() } // want `called: proven; runs code through v`

func GenericCalled() time.Time { return called(Named()) } // want `GenericCalled: fails ambient-read`

func GenericCalledTaken() func(time.Time) time.Time { return called[time.Time] } // want `GenericCalledTaken: fails ambient-read`

type unixer interface{ Unix() int64 }

func seconds[T unixer]() int64 { // want `seconds: proven`
	var v T
	return v.Unix()
}

// A generic function that calls only a method its constraint names runs no
// other of its type argument's.
func GenericSeconds() int64 { return seconds[time.Time]() } // want `GenericSeconds: proven`

// An entry of the catalog doesn't say what an operation does with a value of
// a type parameter, so it is taken to put it in an interface.
func Cloned(ts []time.Time) []time.Time { return slices.Clone(ts) } // want `Cloned: fails ambient-read`
