package stable

var FWriter writer

func initF() { held["f"] = 1 } // want `(?s)initF: .*`
