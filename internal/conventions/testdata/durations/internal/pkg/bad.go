package pkg

import (
	"time"
	clock "time"
)

const pingEvery = 15 * time.Second

var grace = clock.Minute

func wait() time.Duration { return time.Duration(3) * time.Millisecond }

var _ = []time.Duration{pingEvery, grace, wait(), time.Duration(0)}

var _ = time.Now
