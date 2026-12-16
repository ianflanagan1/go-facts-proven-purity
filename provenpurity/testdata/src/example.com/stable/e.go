package stable

var EWriter writer

func initE() { held["e"] = 1 } // want `(?s)initE: .*`
