//go:build !provenpurityomit

package initialized

func base() int { return 2 } // want `base: fails ambient-read`
