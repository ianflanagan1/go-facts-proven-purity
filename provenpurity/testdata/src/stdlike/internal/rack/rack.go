// Package rack takes gears and lets them out.
package rack

import "stdlike/internal/gear"

var last *gear.Gear

// Show gives g in an interface value.
func Show(g *gear.Gear) any { return g }

// Keep keeps g where Last gives it to any code.
func Keep(g *gear.Gear) { last = g }

// Last gives the gear kept.
func Last() any { return last }
