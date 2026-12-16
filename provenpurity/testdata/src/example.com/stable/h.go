package stable

var HWriter writer

func initH() { held["h"] = 1 } // want `(?s)initH: .*`
