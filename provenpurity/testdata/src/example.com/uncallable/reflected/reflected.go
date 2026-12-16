// Package reflected has code run on a reflect.Value, whose unexported
// methods, and those of the internal/abi.Type it holds, only reflect's own
// code can call.
package reflected

import "reflect"

type goer interface{ Go() }

func runs(x any) { // want `runs: through nothing`
	if g, ok := x.(goer); ok {
		g.Go()
	}
}

func Value(v reflect.Value) { runs(v) } // want `Value: through `
