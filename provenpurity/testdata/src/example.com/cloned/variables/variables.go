// Package variables states that returning a copy of what a package-level
// variable holds lets nothing out only where its elements refer to nothing.
package variables

import (
	"maps"
	"slices"
)

type T struct{ N int }

var limits = map[string]int{"a": 1}

func Limit(k string) int { return limits[k] } // want `Limit: proven$`

func Limits() map[string]int { return maps.Clone(limits) } // want `Limits: proven$`

var names = []string{"a"}

func Name() string { return names[0] } // want `Name: proven$`

func Names() []string { return slices.Clone(names) } // want `Names: proven$`

var parts = map[string]*T{"a": {N: 1}}

func Part(k string) int { return parts[k].N } // want `Part: fails mutable-ambient-read$`

func Parts() map[string]*T { return maps.Clone(parts) } // want `Parts: fails mutable-ambient-read$`
