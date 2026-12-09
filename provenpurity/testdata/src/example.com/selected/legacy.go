// +build !provenpurityomit

package selected

func legacy() int { return 1 } // want `legacy: proven`
