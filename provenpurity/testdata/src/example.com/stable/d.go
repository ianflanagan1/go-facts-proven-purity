package stable

var DWriter writer

func initD() { held["d"] = 1 } // want `(?s)initD: .*`
