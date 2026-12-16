// Package gear stands for an internal package of the standard library,
// whose types only the standard library can name. Its import path, as that
// of every package beside it, has no dot, so the check takes it for one.
package gear

// Gear has an exported method that changes it.
type Gear struct{ Teeth int }

func (g *Gear) Grow() { g.Teeth++ }

// Count takes a gear and keeps nothing of it.
func Count(g *Gear) int { return g.Teeth }

// Pump has an exported method that changes its argument and not the pump.
type Pump struct{ Level int }

func (p *Pump) Fill(at any) {
	if level, ok := at.(*int); ok {
		*level = p.Level
	}
}
