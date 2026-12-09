package params

import "io"

type T struct{ X int }

type Counter struct{ n int }

func IsEOF(err error) bool { return err == io.EOF } // want `IsEOF: fails identity-reading\(err\)`

func IsNil(p *T) bool { return p == nil } // want `IsNil: proven`

func Same(a, b *T) bool { return a == b } // want `Same: fails identity-reading\(a\), identity-reading\(b\)`

func Set(p *T) { p.X = 1 } // want `Set: fails argument-changing\(p\)`

func Bump(t T) T { // want `Bump: proven`
	t.X++
	return t
}

func Put(m map[string]int) { m["a"] = 1 } // want `Put: fails argument-changing\(m\)`

func Through(ps []*T) { // want `Through: fails argument-changing\(ps\)`
	p := ps[0]
	p.X = 2
}

func (c *Counter) Inc() { c.n++ } // want `Inc: fails argument-changing\(this\)`

func (c Counter) Get() int { return c.n } // want `Get: proven`

func Fill(dst []int) { // want `Fill: fails argument-changing\(dst\)`
	for i := range dst {
		dst[i] = i
	}
}
