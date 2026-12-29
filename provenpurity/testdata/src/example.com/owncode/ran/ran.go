// Package ran runs the methods of values that the code builds on what else it
// passes: what the method of each value's own type does to that is the
// function's doing, whatever the value is, however it is built, and by
// whatever way it reaches the call.
package ran

type T struct{ n int }

type Setter interface{ Set(t *T) }

func apply(s Setter, t *T) { s.Set(t) } // want `apply: proven; runs code through s`

func applyAll(ss []Setter, t *T) { // want `applyAll: proven; runs code through ss`
	for _, s := range ss {
		s.Set(t)
	}
}

// Plain holds no reference.
type Plain struct{ k int }

func (p Plain) Set(t *T) { t.n = p.k } // want `Set: fails argument-changing\(t\)`

// Holder holds one.
type Holder struct{ p *T }

func (h Holder) Set(t *T) { t.n = 1 } // want `Set: fails argument-changing\(t\)`

// Name is a basic type, so its constants build values.
type Name string

func (n Name) Set(t *T) { t.n = len(n) } // want `Set: fails argument-changing\(t\)`

// Calm changes nothing.
type Calm struct{ p *T }

func (c Calm) Set(t *T) {} // want `Set: proven`

const named Name = "x"

// Each of these changes t.

func PlainLit(t *T)            { apply(Plain{1}, t) } // want `PlainLit: fails argument-changing\(t\)`
func PlainVar(t *T)            { p := Plain{1}; apply(p, t) } // want `PlainVar: fails argument-changing\(t\)`
func PlainZero(t *T)           { var p Plain; apply(p, t) } // want `PlainZero: fails argument-changing\(t\)`
func PlainPtr(t *T)            { apply(&Plain{1}, t) } // want `PlainPtr: fails argument-changing\(t\)`
func PlainNew(t *T)            { apply(new(Plain), t) } // want `PlainNew: fails argument-changing\(t\)`
func PlainIface(t *T)          { var s Setter = Plain{1}; apply(s, t) } // want `PlainIface: fails argument-changing\(t\)`
func PlainDirect(t *T)         { var s Setter = Plain{1}; s.Set(t) } // want `PlainDirect: fails argument-changing\(t\)`
func PlainConv(t *T)           { apply(Setter(Plain{1}), t) } // want `PlainConv: fails argument-changing\(t\)`
func PlainSlice(t *T)          { applyAll([]Setter{Plain{1}}, t) } // want `PlainSlice: fails argument-changing\(t\), identity-reading\(t\)`
func PlainAppend(t *T)         { applyAll(append([]Setter(nil), Plain{1}), t) } // want `PlainAppend: fails argument-changing\(t\), identity-reading\(t\)`
func PlainMake(t *T)           { s := make([]Setter, 1); s[0] = Plain{1}; applyAll(s, t) } // want `PlainMake: fails argument-changing\(t\), identity-reading\(t\)`
func HolderLit(t *T)           { apply(Holder{nil}, t) } // want `HolderLit: fails argument-changing\(t\)`
func HolderDirect(t *T)        { var s Setter = Holder{nil}; s.Set(t) } // want `HolderDirect: fails argument-changing\(t\), identity-reading\(t\)`
func HolderSlice(t *T)         { applyAll([]Setter{Holder{nil}}, t) } // want `HolderSlice: fails argument-changing\(t\), identity-reading\(t\)`
func HolderZero(t *T)          { var h Holder; apply(h, t) } // want `HolderZero: fails argument-changing\(t\)`
func HolderElem(t *T)          { var hs [1]Holder; apply(hs[0], t) } // want `HolderElem: fails argument-changing\(t\)`
func NameConst(t *T)           { apply(named, t) } // want `NameConst: fails argument-changing\(t\)`
func NameLit(t *T)             { apply(Name("x"), t) } // want `NameLit: fails argument-changing\(t\)`
func NameConv(t *T, b []byte)  { apply(Name(b), t) } // want `NameConv: fails argument-changing\(t\)`
func NameSlice(t *T)           { applyAll([]Setter{named}, t) } // want `NameSlice: fails argument-changing\(t\), identity-reading\(t\)`
func NameDirect(t *T)          { var s Setter = named; s.Set(t) } // want `NameDirect: fails argument-changing\(t\)`
func mkPlain() Plain           { return Plain{1} } // want `mkPlain: proven`
func mkSetter() Setter         { return Plain{1} } // want `mkSetter: proven`
func PlainCall(t *T)           { apply(mkPlain(), t) } // want `PlainCall: fails argument-changing\(t\)`
func SetterCall(t *T)          { apply(mkSetter(), t) } // want `SetterCall: fails argument-changing\(t\), identity-reading\(t\)`
func PlainParam(t *T, p Plain) { apply(p, t) } // want `PlainParam: fails argument-changing\(t\)`
func PlainField(t *T)          { x := struct{ p Plain }{}; apply(x.p, t) } // want `PlainField: fails argument-changing\(t\)`
func PlainMapElem(t *T)        { m := map[int]Plain{}; apply(m[0], t) } // want `PlainMapElem: fails argument-changing\(t\)`

func generic[S Setter](s S, t *T) { s.Set(t) } // want `generic: proven; runs code through s`

func PlainGeneric(t *T)     { generic(Plain{1}, t) } // want `PlainGeneric: fails argument-changing\(t\)`
func ZeroOf[S Setter](t *T) { var s S; s.Set(t) } // want `ZeroOf: proven`
func PlainZeroOf(t *T)      { ZeroOf[Plain](t) } // want `PlainZeroOf: fails argument-changing\(t\)`

// These change nothing.

func CalmLit(t *T)    { apply(Calm{nil}, t) } // want `CalmLit: proven`
func CalmHeld(t *T)   { apply(Calm{t}, t) } // want `CalmHeld: proven`
func CalmSlice(t *T)  { applyAll([]Setter{Calm{t}}, t) } // want `CalmSlice: proven`
func CalmDirect(t *T) { var s Setter = Calm{t}; s.Set(t) } // want `CalmDirect: proven`

type cell struct{ s Setter }

func fillCell(c *cell)     { c.s = Plain{1} } // want `fillCell: fails argument-changing\(c\)`
func fillSetter(p *Setter) { *p = Plain{1} } // want `fillSetter: fails argument-changing\(p\)`

// Each changes t.

func RanFilled(t *T)      { c := &cell{}; fillCell(c); c.s.Set(t) } // want `RanFilled: fails argument-changing\(t\), identity-reading\(t\)`
func RanFilledVar(t *T)   { var s Setter; fillSetter(&s); s.Set(t) } // want `RanFilledVar: fails argument-changing\(t\), identity-reading\(t\)`
func RanFilledField(t *T) { var c cell; fillCell(&c); apply(c.s, t) } // want `RanFilledField: fails argument-changing\(t\), identity-reading\(t\)`
func RanCell(t *T)        { c := cell{Plain{1}}; c.s.Set(t) } // want `RanCell: fails argument-changing\(t\), identity-reading\(t\)`
func RanCellPtr(t *T)     { c := &cell{Plain{1}}; apply(c.s, t) } // want `RanCellPtr: fails argument-changing\(t\), identity-reading\(t\)`
func RanStore(t *T)       { var c cell; c.s = Plain{1}; apply(c.s, t) } // want `RanStore: fails argument-changing\(t\)`
func RanMap(t *T)         { m := map[string]Setter{"a": Plain{1}}; m["a"].Set(t) } // want `RanMap: fails argument-changing\(t\), identity-reading\(t\)`
func RanChan(t *T)        { c := make(chan Setter, 1); c <- Plain{1}; (<-c).Set(t) } // want `RanChan: fails mutable-ambient-read, ambient-write, argument-changing\(t\), identity-reading\(t\)`
func RanRange(t *T) { // want `RanRange: fails argument-changing\(t\), identity-reading\(t\)`
	for _, s := range []Setter{Plain{1}} {
		s.Set(t)
	}
}
func RanRangeConv(t *T) { // want `RanRangeConv: fails argument-changing\(t\), identity-reading\(t\)`
	var s Setter
	for _, s = range []Plain{{1}} {
		s.Set(t)
	}
}
func RanClosure(t *T)    { f := func() Setter { return Plain{1} }; f().Set(t) } // want `RanClosure: fails argument-changing\(t\), identity-reading\(t\)`
func RanClosureArg(t *T) { f := func(s Setter) { s.Set(t) }; f(Plain{1}) } // want `RanClosureArg: fails argument-changing\(t\), identity-reading\(t\)`
func RanAny(t *T)        { var a any = Plain{1}; a.(Setter).Set(t) } // want `RanAny: fails argument-changing\(t\)`
func RanSwitch(t *T) { // want `RanSwitch: fails argument-changing\(t\)`
	var a any = Plain{1}
	switch s := a.(type) {
	case Setter:
		s.Set(t)
	}
}
func run(f func(*T), t *T) { f(t) } // want `run: proven; runs code through f`
func RanMethodValue(t *T)  { run(Plain{1}.Set, t) } // want `RanMethodValue: fails argument-changing\(t\)`
func RanIfaceValue(t *T)   { var s Setter = Plain{1}; run(s.Set, t) } // want `RanIfaceValue: fails argument-changing\(t\)`
func RanIfaceValue2(t *T)  { var s Setter = Plain{1}; f := s.Set; f(t) } // want `RanIfaceValue2: fails argument-changing\(t\)`
func RanMethodExpr(t *T)   { f := Setter.Set; f(Plain{1}, t) } // want `RanMethodExpr: fails argument-changing\(t\)`
func mkFunc() func(*T)     { return Plain{1}.Set } // want `mkFunc: proven`
func RanMkFunc(t *T)       { mkFunc()(t) } // want `RanMkFunc: fails argument-changing\(t\), identity-reading\(t\)`
func RanMkFuncPass(t *T)   { run(mkFunc(), t) } // want `RanMkFuncPass: fails argument-changing\(t\), identity-reading\(t\)`
func mkCell() *cell        { return &cell{Plain{1}} } // want `mkCell: proven`
func RanMkCell(t *T)       { mkCell().s.Set(t) } // want `RanMkCell: fails argument-changing\(t\), identity-reading\(t\)`
func RanNilPtr(t *T)       { var p *Nil; var s Setter = p; s.Set(t) } // want `RanNilPtr: fails argument-changing\(t\)`
func RanNilPtrPass(t *T)   { var p *Nil; apply(p, t) } // want `RanNilPtrPass: fails argument-changing\(t\)`

type Nil struct{ n int }

func (n *Nil) Set(t *T) { t.n = 3 } // want `Set: fails argument-changing\(t\)`

type Emb struct{ Setter }

func RanEmb(t *T)                 { e := Emb{Plain{1}}; e.Set(t) } // want `RanEmb: fails argument-changing\(t\), identity-reading\(t\)`
func RanEmbPass(t *T)             { apply(Emb{Plain{1}}, t) } // want `RanEmbPass: fails argument-changing\(t\), identity-reading\(t\)`
func RanAnon(t *T)                { apply(struct{ Plain }{Plain{1}}, t) } // want `RanAnon: fails argument-changing\(t\)`
func RanTwo(t *T)                 { s, _ := two(); s.Set(t) } // want `RanTwo: fails argument-changing\(t\), identity-reading\(t\)`
func two() (Setter, int)          { return Plain{1}, 1 } // want `two: proven`
func twoPlain() (Plain, int)      { return Plain{1}, 1 } // want `twoPlain: proven`
func RanTwoPlain(t *T)            { var s Setter; s, _ = twoPlain(); s.Set(t) } // want `RanTwoPlain: fails argument-changing\(t\)`
func RanGenFunc(t *T)             { f := ZeroOf[Plain]; f(t) } // want `RanGenFunc: fails argument-changing\(t\), identity-reading\(t\)`
func RanAppend(t *T)              { var ss []Setter; ss = append(ss, Plain{1}); ss[0].Set(t) } // want `RanAppend: fails argument-changing\(t\), identity-reading\(t\)`
func RanParamStore(c *cell, t *T) { c.s = Plain{1}; c.s.Set(t) } // want `RanParamStore: fails argument-changing\(c\), argument-changing\(t\); runs code through c`
func RanViaParamStore(t *T)       { var c cell; RanParamStore(&c, t) } // want `RanViaParamStore: fails argument-changing\(t\), identity-reading\(t\)`
func storeThen(c *cell, t *T)     { fillCell(c); c.s.Set(t) } // want `storeThen: fails argument-changing\(c\), argument-changing\(t\); runs code through c`
func RanStoreThen(t *T)           { var c cell; storeThen(&c, t) } // want `RanStoreThen: fails argument-changing\(t\), identity-reading\(t\)`

type Gen[S Setter] struct{}

func (Gen[S]) Run(t *T) { var s S; s.Set(t) } // want `Run: proven`
func RanGenRun(t *T)    { Gen[Plain]{}.Run(t) } // want `RanGenRun: fails argument-changing\(t\)`

// Deep calls through what it holds.
type Deep struct{ a any }

func (d Deep) Set(t *T) { d.a.(Setter).Set(t) } // want `Set: proven; runs code through this`
func RanDeep(t *T)      { apply(Deep{Plain{1}}, t) } // want `RanDeep: fails argument-changing\(t\), identity-reading\(t\)`
func RanDeeper(t *T)    { apply(Deep{Deep{Plain{1}}}, t) } // want `RanDeeper: fails argument-changing\(t\), identity-reading\(t\)`

// Keep holds t.
type Keep struct{ t *T }

func (k *Keep) Set(t *T) { k.t = t } // want `Set: fails argument-changing\(this\)`
func RanKeep(t *T)       { k := &Keep{}; apply(k, t); k.t.n = 1 } // want `RanKeep: fails argument-changing\(t\)`

// A value whose methods change nothing is told from one whose do.

type Still struct{}

func (Still) Set(t *T)         {} // want `Set: proven`
func KeptPlain(t *T)           { apply(Still{}, t) } // want `KeptPlain: proven`
func KeptMap(t *T)             { m := map[string]Setter{"a": Calm{t}}; m["a"].Set(t) } // want `KeptMap: proven`
func KeptParam(t *T, s Setter) { apply(s, t) } // want `KeptParam: proven; runs code through s`
func KeptDeep(t *T)            { apply(Deep{Calm{t}}, t) } // want `KeptDeep: proven`
func KeptMethodValue(t *T)     { run(Calm{t}.Set, t) } // want `KeptMethodValue: proven`

type holder struct{ t *T }

type Taker interface{ Take(b *holder, t *T) }

type Storer struct{}

func (Storer) Take(b *holder, t *T) { b.t = t } // want `Take: fails argument-changing\(b\)`

func give(k Taker, b *holder, t *T) { k.Take(b, t) } // want `give: proven; runs code through k`

func RanLate(t *T) { // want `RanLate: fails argument-changing\(t\)`
	b := &holder{t: &T{}}
	var k Taker
	k = Storer{}
	k2 := k
	k3 := k2
	give(k3, b, t)
	b.t.n = 1
}

func RanLateOrder(t *T) { // want `RanLateOrder: fails argument-changing\(t\)`
	b := &holder{t: &T{}}
	var k3 Taker
	for i := 0; i < 3; i++ {
		if k3 != nil {
			give(k3, b, t)
			b.t.n = 1
		}
		k3 = Storer{}
	}
}

func giveFunc(f func(*holder, *T), b *holder, t *T) { f(b, t) } // want `giveFunc: proven; runs code through f`

func RanLateFunc(t *T) { // want `RanLateFunc: fails argument-changing\(t\)`
	b := &holder{t: &T{}}
	var k Taker = Storer{}
	f := k.Take
	g := f
	giveFunc(g, b, t)
	b.t.n = 1
}

type Maker interface{ Make(c *cell) }

type PlainMaker struct{}

func (PlainMaker) Make(c *cell) { c.s = Plain{1} } // want `Make: fails argument-changing\(c\)`

func makeBy(m Maker, c *cell) { m.Make(c) } // want `makeBy: proven; runs code through m`

func RanMade(t *T) { // want `RanMade: fails argument-changing\(t\), identity-reading\(t\)`
	c := &cell{}
	makeBy(PlainMaker{}, c)
	c.s.Set(t)
}

func RanMadeDirect(t *T) { // want `RanMadeDirect: fails argument-changing\(t\), identity-reading\(t\)`
	c := &cell{}
	var m Maker = PlainMaker{}
	m.Make(c)
	c.s.Set(t)
}

func RanMadeLit(t *T) { // want `RanMadeLit: fails argument-changing\(t\), identity-reading\(t\)`
	c := &cell{}
	f := func(c *cell) { c.s = Plain{1} }
	f(c)
	c.s.Set(t)
}

func KeptReader(t *T) { // want `KeptReader: proven`
	b := &holder{t: &T{}}
	give(Reader{}, b, t)
	b.t.n = 1
}

type Reader struct{}

func (Reader) Take(b *holder, t *T) {} // want `Take: proven`
