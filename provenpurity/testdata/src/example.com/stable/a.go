package stable

var AWriter writer

func initA() { held["a"] = 1 } // want `(?s)initA: .*`
