package filedrop

import "time"

func SetNow(clock func() time.Time) (restore func()) {
	previous := now
	now = clock
	return func() { now = previous }
}
