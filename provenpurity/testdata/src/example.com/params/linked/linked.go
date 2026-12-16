// Package linked passes a function several values, or one that holds
// several, and then changes one of them: a call links only what the callee
// can store in what it can change.
package linked

type T struct{ N int }

func (t *T) Inc() { t.N++ } // want `Inc: fails argument-changing\(this\)`

type box struct{ T *T }

func readBoth(b *box, t *T) int { return b.T.N + t.N } // want `readBoth: proven`

// BesideRead changes only what it built: readBoth stores t nowhere.
func BesideRead(t *T) int { // want `BesideRead: proven`
	b := &box{T: &T{N: 0}}
	n := readBoth(b, t)
	b.T.Inc()
	return n
}

func store(b *box, t *T) { b.T = t } // want `store: fails argument-changing\(b\)`

func storeLater(b *box, t *T) { storeLast(b, t) } // want `storeLater: fails argument-changing\(b\)`

func storeLast(b *box, t *T) { store(b, t) } // want `storeLast: fails argument-changing\(b\)`

func BesideStore(t *T) { // want `BesideStore: fails argument-changing\(t\)`
	b := &box{T: &T{N: 0}}
	store(b, t)
	b.T.Inc()
}

// BesideStoreLater calls a function judged after it, whose verdict grows.
func BesideStoreLater(t *T) { // want `BesideStoreLater: fails argument-changing\(t\)`
	b := &box{T: &T{N: 0}}
	storeLater(b, t)
	b.T.Inc()
}

// storeBy stores t wherever the code it is passed gives.
func storeBy(f func() *box, t *T) { f().T = t } // want `storeBy: fails argument-changing\(f\), argument-changing\(t\); runs code through f`

func BesideStoreBy(t *T) { // want `BesideStoreBy: fails argument-changing\(t\)`
	b := &box{T: &T{N: 0}}
	storeBy(func() *box { return b }, t)
	b.T.Inc()
}

func runWith(b *box, t *T, f func(*box, *T)) { f(b, t) } // want `runWith: proven; runs code through f`

func BesideRun(t *T) { // want `BesideRun: fails argument-changing\(t\).*`
	b := &box{T: &T{N: 0}}
	runWith(b, t, store)
	b.T.Inc()
}

// What the caller supplies can store what it holds, or is passed, in what
// the function built.

type filler interface{ Fill(b *box) }

func BesideFill(f filler) { // want `BesideFill: fails argument-changing\(f\).*`
	b := &box{T: &T{N: 0}}
	f.Fill(b)
	b.T.Inc()
}

func BesideLink(f func(*box, *T), t *T) { // want `BesideLink: fails argument-changing\(f\), argument-changing\(t\).*`
	b := &box{T: &T{N: 0}}
	f(b, t)
	b.T.Inc()
}

func Give(f func(*box)) { // want `Give: fails argument-changing\(f\).*`
	b := &box{T: &T{N: 0}}
	f(b)
	b.T.Inc()
}

// It can't store anything in what was there before the call, since code
// outside the call could tell.

func convert[V any](values map[string]any, as func(any) (V, bool)) (V, bool) { // want `convert: proven; runs code through as`
	converted, ok := as(values["key"])
	return converted, ok
}

func asNumber(value any) (int, bool) { // want `asNumber: proven`
	n, ok := value.(int)
	return n, ok
}

func Convert(values map[string]any) (int, bool) { return convert(values, asNumber) } // want `Convert: proven`

func find(values map[string]any) (any, bool) { // want `find: proven`
	value, ok := values["key"]
	return value, ok
}

func Find(values map[string]any, as func(any) (int, bool)) (int, bool) { // want `Find: proven; runs code through as`
	value, _ := find(values)
	converted, ok := as(value)
	return converted, ok
}

// A struct among several results holds what any storage that holds it does.

func pair() (box, bool) { return box{T: &T{N: 0}}, true } // want `pair: proven`

func FillsAResult(t *T) { // want `FillsAResult: fails argument-changing\(t\)`
	b, _ := pair()
	held := []box{b}
	held[0].T = t
	held[0].T.Inc()
}
