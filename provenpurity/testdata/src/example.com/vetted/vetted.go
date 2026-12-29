package vetted

import (
	"strings"
	"time"
)

var _ = strings.Repeat // want `Repeat: proven`

var _ = time.Now // want `Now: fails mutable-ambient-read`
