package initialized

var start = base()

func Start() int { return start } // want `Start: fails ambient-read`

func Any() int { return 1 } // want `Any: proven`
