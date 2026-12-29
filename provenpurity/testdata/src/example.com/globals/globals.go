package globals

var counter int

func Inc() { counter++ } // want `Inc: fails mutable-ambient-read, ambient-write`

func Read() int { return counter } // want `Read: fails mutable-ambient-read`

var table = []int{1, 2, 3}

func Lookup(i int) int { return table[i] } // want `Lookup: proven`

var Limit = 3

func GetLimit() int { return Limit } // want `GetLimit: fails mutable-ambient-read`

var cache = map[string]int{}

func Remember(k string, v int) { cache[k] = v } // want `Remember: fails mutable-ambient-read, ambient-write`

func Recall(k string) int { return cache[k] } // want `Recall: fails mutable-ambient-read`
