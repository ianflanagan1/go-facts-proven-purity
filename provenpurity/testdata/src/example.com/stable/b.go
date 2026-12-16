package stable

var BWriter writer

func initB() { held["b"] = 1 } // want `(?s)initB: .*`
