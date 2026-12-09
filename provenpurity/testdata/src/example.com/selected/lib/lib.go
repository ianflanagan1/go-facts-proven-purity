package lib

const Doubled = WordSize * 2

type Plain struct{ N int }

func Free() int { return 1 } // want `Free: proven`
