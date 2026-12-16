package stable

var GWriter writer

func initG() { held["g"] = 1 } // want `(?s)initG: .*`
