// Package stable gives one failure several causes, in files whose order in
// a run's positions varies, of which the same one stands in every run.
package stable

type writer interface{ Write(b []byte) }

var held = map[string]int{}

func Read() int { return held["a"] } // want `^Read: mutable-ambient-read: package-variable-read of example.com/stable.held reads global-state, since code changes what it holds at a.go:5$`

func Write() { // want `(?s)^Write: .*interface-method-call of \(example\.com/stable\.writer\)\.Write runs code through its x, from what example.com/stable.AWriter holds.*`
	w := HWriter
	w = GWriter
	w = FWriter
	w = EWriter
	w = DWriter
	w = CWriter
	w = BWriter
	w = AWriter
	w.Write(nil)
}
