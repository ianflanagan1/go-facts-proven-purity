package initialized

var start = base()

func Any() int { return 1 } // want `Any: fails ambient-read`
