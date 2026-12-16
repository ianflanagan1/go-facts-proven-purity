// Package cased converts the gear it holds in code of a generic type.
package cased

import "stdlike/internal/gear"

type box[T any] struct{ held T }

func (b box[T]) show() any { return b.held }

type Box struct{ in box[*gear.Gear] }

func (b Box) Inner() any { return b.in.show() }
