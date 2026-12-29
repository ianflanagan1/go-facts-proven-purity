// Package dirty has global initialization code that reads the clock.
package dirty

import "time"

var start = time.Now().Unix()

func F() int { return 1 } // want `F: proven`

func Start() int64 { return start } // want `Start: fails mutable-ambient-read`
