// Package mapkeys states that an operation that finds a key in a map
// compares it by == with the keys the map holds, so that it reads the
// identity of those as it does of the key it is given.
package mapkeys

import "reflect"

type T struct{ N int }

type pair struct{ A, B *T }

// The key of one operand and the key the map holds are compared.

func Read(p *T, q *T) bool { // want `Read: fails identity-reading\(p\), identity-reading\(q\)$`
	m := map[*T]bool{p: true}
	return m[q]
}

func ReadWithOk(p *T, q *T) bool { // want `ReadWithOk: fails identity-reading\(p\), identity-reading\(q\)$`
	m := map[*T]int{p: 1}
	_, ok := m[q]
	return ok
}

func Write(p *T, q *T) int { // want `Write: fails identity-reading\(p\), identity-reading\(q\)$`
	m := map[*T]bool{p: true}
	m[q] = true
	return len(m)
}

func Increment(p *T, q *T) int { // want `Increment: fails identity-reading\(p\), identity-reading\(q\)$`
	m := map[*T]int{p: 1}
	m[q]++
	return len(m)
}

func Delete(p *T, q *T) int { // want `Delete: fails identity-reading\(p\), identity-reading\(q\)$`
	m := map[*T]bool{p: true}
	delete(m, q)
	return len(m)
}

func ReadAny(p any, q any) bool { // want `ReadAny: fails identity-reading\(p\), identity-reading\(q\)$`
	m := map[any]bool{p: true}
	return m[q]
}

func WriteAny(p any, q any) int { // want `WriteAny: fails identity-reading\(p\), identity-reading\(q\)$`
	m := map[any]bool{p: true}
	m[q] = true
	return len(m)
}

func DeleteAny(p any, q any) int { // want `DeleteAny: fails identity-reading\(p\), identity-reading\(q\)$`
	m := map[any]bool{p: true}
	delete(m, q)
	return len(m)
}

func Lookup(m map[*T]bool, q *T) bool { return m[q] } // want `Lookup: fails identity-reading\(m\), identity-reading\(q\)$`

func LookupOf[M ~map[K]bool, K comparable](m M, q K) bool { return m[q] } // want `LookupOf: fails identity-reading\(m\), identity-reading\(q\)$`

func MapIndex(m reflect.Value, q reflect.Value) reflect.Value { return m.MapIndex(q) } // want `MapIndex: fails identity-reading\(m\), identity-reading\(q\)$`

func SetMapIndex(m reflect.Value, q reflect.Value, v reflect.Value) { m.SetMapIndex(q, v) } // want `SetMapIndex: fails argument-changing\(m\).*, identity-reading\(m\), identity-reading\(q\).*$`

// The keys of a map are found however they got there. Filled fails as
// changing p too, because the check takes fill to change what the map it fills
// reaches once p is in it.

func Stored(p *T) bool { // want `Stored: fails identity-reading\(p\)$`
	m := map[*T]bool{}
	m[p] = true
	return m[&T{N: 1}]
}

func InStruct(p *T, q *T) bool { // want `InStruct: fails identity-reading\(p\), identity-reading\(q\)$`
	m := map[pair]bool{{A: p, B: nil}: true}
	return m[pair{A: q, B: nil}]
}

func fill(m map[*T]bool, p *T) { m[p] = true } // want `fill: fails argument-changing\(m\), identity-reading\(m\), identity-reading\(p\)$`

func Filled(p *T, q *T) bool { // want `Filled: fails argument-changing\(p\), identity-reading\(p\), identity-reading\(q\)$`
	m := map[*T]bool{}
	fill(m, p)
	return m[q]
}

func set(p *T) map[*T]bool { return map[*T]bool{p: true} } // want `set: proven$`

func Returned(p *T, q *T) bool { return set(p)[q] } // want `Returned: fails identity-reading\(p\), identity-reading\(q\)$`

func LooksUp(p *T, q *T) bool { // want `LooksUp: fails identity-reading\(p\), identity-reading\(q\)$`
	return Lookup(map[*T]bool{p: true}, q)
}

func InField(p *T, q *T) bool { // want `InField: fails identity-reading\(p\), identity-reading\(q\)$`
	h := struct{ M map[*T]bool }{M: map[*T]bool{p: true}}
	return h.M[q]
}

// A map literal compares its keys with each other, so one key with none.

func Literal(p *T, q *T) int { return len(map[*T]bool{p: true, q: true}) } // want `Literal: fails identity-reading\(p\), identity-reading\(q\)$`

func LiteralOfAny(p any, q any) int { return len(map[any]bool{p: true, q: true}) } // want `LiteralOfAny: fails identity-reading\(p\), identity-reading\(q\)$`

func LiteralOfStructs(p *T, q *T) int { // want `LiteralOfStructs: fails identity-reading\(p\), identity-reading\(q\)$`
	return len(map[pair]bool{{A: p, B: nil}: true, {A: q, B: nil}: true})
}

// An element of another literal can leave out its type, and where that is a
// pointer, the element is the address of what it writes.

func LiteralInSlice(p *T, q *T) int { // want `LiteralInSlice: fails identity-reading\(p\), identity-reading\(q\)$`
	return len([]map[*T]bool{{p: true, q: true}})
}

func LiteralByAddress(p *T, q *T) int { // want `LiteralByAddress: fails identity-reading\(p\), identity-reading\(q\)$`
	return len([]*map[*T]bool{{p: true, q: true}})
}

func LiteralOfOneKey(p any) int { return len(map[any]bool{p: true}) } // want `LiteralOfOneKey: proven$`

func LiteralElements(p *T, q *T) map[string]*T { return map[string]*T{"p": p, "q": q} } // want `LiteralElements: proven$`

// A key that holds no identity is equal only to a key of its type with the
// same data, whatever else the map holds.

func ByString(m map[string]bool, q string) bool { return m[q] } // want `ByString: proven$`

func ByStringInAny(m map[any]bool, q string) bool { return m[q] } // want `ByStringInAny: proven$`

func ElementByString(p *T, q string) *T { // want `ElementByString: proven$`
	m := map[string]*T{"p": p}
	return m[q]
}

func WriteByString(p *T, q string) int { // want `WriteByString: proven$`
	m := map[string]*T{"p": p}
	m[q] = p
	return len(m)
}

func DeleteByString(p *T, q string) int { // want `DeleteByString: proven$`
	m := map[string]*T{"p": p}
	delete(m, q)
	return len(m)
}
