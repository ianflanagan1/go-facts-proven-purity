package stable

var CWriter writer

func initC() { held["c"] = 1 } // want `(?s)initC: .*`
