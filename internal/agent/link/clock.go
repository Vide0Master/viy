package link

import "time"

var started = time.Now()

// now is the wall clock as it was at process start plus monotonic time since,
// so NTP corrections cannot move samples away from the offset taken at hello.
// A new stream's offset absorbs whatever difference to real time remains.
func now() time.Time {
	return started.Add(time.Since(started))
}
