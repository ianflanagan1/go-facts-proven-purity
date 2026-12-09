//go:build !provenpurityomit

package project

func separator() string { return "/" } // want `separator: proven`
