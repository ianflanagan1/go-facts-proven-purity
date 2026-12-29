package project

import "example.com/dependency"

func CallsTheDependencys() string { return dependency.Separator() } // want `CallsTheDependencys: proven`

func CallsItsOwn() string { return separator() } // want `CallsItsOwn: fails mutable-ambient-read`
