package provenpurity

// keySet holds each of its keys once, with nothing beside it: what a check
// has seen, reached or recorded.
type keySet[K comparable] map[K]struct{}

// has reports whether the set holds k.
func (set keySet[K]) has(k K) bool {
	_, ok := set[k]
	return ok
}

// add puts k in the set.
func (set keySet[K]) add(k K) {
	set[k] = struct{}{}
}

// addAll adds every key of from, and reports whether set grew.
func (set keySet[K]) addAll(from keySet[K]) bool {
	grew := false
	for k := range from {
		if !set.has(k) {
			set.add(k)
			grew = true
		}
	}
	return grew
}
